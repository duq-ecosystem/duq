package agent

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
)

// draftError is the failure of a turn whose draft could not be shown.
type draftError struct{ err error }

func (e draftError) Error() string { return "the live answer could not be shown: " + e.err.Error() }

func (e draftError) Unwrap() error { return e.err }

// failure returns the failure of a turn's model call that ended with err: the failed draft's when a draft of the call
// failed, whatever the call returned, else err.
func failure(call context.Context, err error) error {
	var d draftError
	if errors.As(context.Cause(call), &d) {
		return d
	}
	return err
}

// draftOf returns the draft of the model's message as it stands: the model's thinking, and the text the owner would be
// sent if the answer ended there, unless that may still be the silence marker or is empty.
func draftOf(m dialog.Message) channel.Draft {
	var d channel.Draft
	var thinking strings.Builder
	for _, p := range m.Parts {
		if p.Type == dialog.Reasoning {
			thinking.WriteString(p.Content)
		}
	}
	d.Thinking = thinking.String()
	answer := m.Text()
	if text, sent := shown(answer); sent && !held(answer) && strings.TrimSpace(text) != "" {
		d.Text = text
	}
	return d
}

// drafter shows the draft of one turn while its model call runs. It is driven only by events: the start of the turn
// and each report of the engine. One draft call is on its way at a time, and the next one shows the latest report.
type drafter struct {
	drafts  channel.Drafts
	address string
	id      int64
	mu      sync.Mutex
	latest  dialog.Message
	// changed holds at most one signal: there is a report the last draft did not show.
	changed chan struct{}
	stop    chan struct{}
	done    chan struct{}
	once    sync.Once
}

// startDrafter starts showing the draft id at the address through drafts, beginning with the empty draft of a turn
// that has written nothing yet. A draft that fails ends the drafter and cancels call with the failure as the cause.
func startDrafter(call context.Context, cancel context.CancelCauseFunc, drafts channel.Drafts, address string, id int64) *drafter {
	d := &drafter{
		drafts: drafts, address: address, id: id,
		changed: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}),
	}
	d.changed <- struct{}{}
	go func() {
		defer close(d.done)
		if err := d.run(call); err != nil {
			cancel(draftError{err})
		}
	}()
	return d
}

// run shows the latest message on every signal until the stop or a failed draft, whose error it returns. A draft the
// channel's limits hold is not a failure: the next signal tries again.
func (d *drafter) run(call context.Context) error {
	for {
		select {
		case <-d.stop:
			return nil
		case <-d.changed:
		}
		select {
		case <-d.stop:
			return nil
		default:
		}
		d.mu.Lock()
		m := d.latest
		d.mu.Unlock()
		err := d.drafts.Draft(call, d.address, d.id, draftOf(m))
		switch {
		case call.Err() != nil:
			return nil //nolint:nilerr // the call ended: the drafter stops without a failure.
		case err != nil && !errors.Is(err, channel.ErrDraftLater):
			return err
		}
	}
}

// watch takes the model's message as it stands and signals the drafter; it never blocks.
func (d *drafter) watch(m dialog.Message) {
	d.mu.Lock()
	d.latest = m
	d.mu.Unlock()
	select {
	case d.changed <- struct{}{}:
	default:
	}
}

// watcher returns the engine's watcher of the drafter; nil for none.
func (d *drafter) watcher() func(dialog.Message) {
	if d == nil {
		return nil
	}
	return d.watch
}

// close stops the drafter and waits until it has stopped: a draft call on its way completes, and none starts after.
func (d *drafter) close() {
	if d == nil {
		return
	}
	d.once.Do(func() { close(d.stop) })
	<-d.done
}
