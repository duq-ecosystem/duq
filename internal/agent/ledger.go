package agent

import (
	"context"
	"errors"
	"log/slog"

	"github.com/duq-ecosystem/duq/internal/journal"
)

// ledger is the journal and its fold: it alone appends to the journal and reads it into the state.
type ledger struct {
	log     *slog.Logger
	journal journal.Journal
	// wake tells the runner that the journal has new inputs. It holds at most one signal: the runner reads everything
	// new on each.
	wake chan struct{}
	// state is owned by the runner.
	state state
}

// put appends the input.received of the origin with the data to the journal and wakes the runner. An origin the
// journal holds is a repeat: it changes nothing and wakes nobody.
func (l *ledger) put(ctx context.Context, origin string, data inputData) error {
	e, err := event(0, inputReceived, data)
	if err != nil {
		return err
	}
	e.Origin = origin
	err = l.journal.Append(ctx, e)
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

// append appends one event of the turn and reads the journal.
func (l *ledger) append(ctx context.Context, seq int64, eventType string, data any) error {
	e, err := event(seq, eventType, data)
	if err != nil {
		return err
	}
	return l.appendAll(ctx, e)
}

// appendAll appends the events and reads the journal.
func (l *ledger) appendAll(ctx context.Context, events ...journal.Event) error {
	if err := l.journal.Append(ctx, events...); err != nil {
		return err
	}
	return l.refresh(ctx)
}

// refresh folds the events appended since the last read into the state.
func (l *ledger) refresh(ctx context.Context) error {
	events, err := l.journal.Read(ctx, l.state.last)
	if err != nil {
		return err
	}
	return l.state.fold(events)
}
