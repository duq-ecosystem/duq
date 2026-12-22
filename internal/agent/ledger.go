package agent

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/journal"
)

// ledger is the journal and its fold: it alone appends to the journal and reads it into its state, which the parts
// see through its methods.
type ledger struct {
	log     *slog.Logger
	journal journal.Journal
	// wake tells the runner that the journal has new inputs. It holds at most one signal: the runner reads everything
	// new on each.
	wake chan struct{}
	// mu guards calls. It is held over the append of a command.received and the keeping of its words, so that the
	// runner finds the words of every command this core received.
	mu sync.Mutex
	// calls holds the words of the commands received and not yet run, by origin: they are kept nowhere else.
	calls map[string][]string
	state
}

// load reads the journal at the start of the core. A turn that was running when the core stopped is run again in a
// new engine session: the runtime's session may hold its message unanswered.
func (l *ledger) load(ctx context.Context) error {
	if err := l.refresh(ctx); err != nil {
		return err
	}
	if slices.ContainsFunc(l.open, func(t *turn) bool { return t.started && !t.finished }) {
		l.session = ""
	}
	return nil
}

// put appends the input.received of the origin with the data to the journal and wakes the runner. An origin the
// journal holds is a repeat: it changes nothing and wakes nobody.
func (l *ledger) put(ctx context.Context, origin string, data inputData) error {
	_, err := l.receive(ctx, origin, inputReceived.of(data))
	return err
}

// call appends the command.received of the origin with the data to the journal, keeps the words of the call until
// the runner takes them, and wakes the runner. An origin the journal holds is a repeat: it changes nothing.
func (l *ledger) call(ctx context.Context, origin string, data commandData, words []string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	added, err := l.receive(ctx, origin, commandReceived.of(data))
	if added {
		l.calls[origin] = words
	}
	return err
}

// words gives, once, the words of the call of the command received with the origin, and whether this core holds
// them: it holds none of a command a core before it received.
func (l *ledger) words(origin string) (words []string, held bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	words, held = l.calls[origin]
	delete(l.calls, origin)
	return words, held
}

// end appends the command.ended of the command received with the origin.
func (l *ledger) end(ctx context.Context, origin string) error {
	return l.append(ctx, 0, commandEnded.of(endedData{ID: origin}))
}

// receive appends the record with the origin to the journal, wakes the runner, and reports whether the journal took
// it: an origin the journal holds is a repeat, which changes nothing and wakes nobody.
func (l *ledger) receive(ctx context.Context, origin string, r record) (added bool, err error) {
	raw, err := r.data()
	if err != nil {
		return false, err
	}
	err = l.journal.Append(ctx, journal.Event{Origin: origin, Type: r.eventType, Data: raw})
	if errors.Is(err, journal.ErrDuplicate) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	l.log.Info("input received", "request_id", origin)
	select {
	case l.wake <- struct{}{}:
	default:
	}
	return true, nil
}

// fail appends the turn.finished of the turn seq that failed with err. A step the core's stop cut short has ended
// ctx, in which the journal appends nothing: the next start runs the turn again.
func (l *ledger) fail(ctx context.Context, seq int64, err error) error {
	return l.append(ctx, seq, turnFinished.of(finishedData{Error: err.Error()}))
}

// start appends the turn.started of the turn t when it is not started, followed by the events of the turn, in one
// append.
func (l *ledger) start(ctx context.Context, t *turn, records ...record) error {
	if !t.started {
		records = append([]record{turnStarted.of(noData{})}, records...)
	}
	return l.append(ctx, t.seq, records...)
}

// append appends the records as events of the turn seq, or of no turn when seq is zero, in one append and reads the
// journal.
func (l *ledger) append(ctx context.Context, seq int64, records ...record) error {
	events := make([]journal.Event, 0, len(records))
	for _, r := range records {
		raw, err := r.data()
		if err != nil {
			return err
		}
		events = append(events, journal.Event{Turn: seq, Type: r.eventType, Data: raw})
	}
	if err := l.journal.Append(ctx, events...); err != nil {
		return err
	}
	return l.refresh(ctx)
}

// refresh folds the events appended since the last read into the state.
func (l *ledger) refresh(ctx context.Context) error {
	events, err := l.journal.Read(ctx, l.last)
	if err != nil {
		return err
	}
	return l.fold(events)
}
