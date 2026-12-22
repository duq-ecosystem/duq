package agent

import (
	"context"
	"errors"
	"log/slog"
	"slices"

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
	r := inputReceived.of(data)
	raw, err := r.data()
	if err != nil {
		return err
	}
	err = l.journal.Append(ctx, journal.Event{Origin: origin, Type: r.eventType, Data: raw})
	if errors.Is(err, journal.ErrDuplicate) {
		return nil
	}
	if err != nil {
		return err
	}
	l.log.Info("input received", "request_id", origin)
	select {
	case l.wake <- struct{}{}:
	default:
	}
	return nil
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
