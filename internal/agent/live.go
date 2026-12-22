package agent

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
)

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
	if text, sent := shown(answer); sent && !held(answer) {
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
	latest  atomic.Pointer[dialog.Message]
	// changed holds at most one signal: there is a report the last draft did not show.
	changed chan struct{}
	stop    context.CancelFunc
	done    chan struct{}
}

// startDrafter starts showing the draft id at the address through drafts, beginning with the empty draft of a turn
// that has written nothing yet, until it is closed or ctx ends. A draft has no outcome: the turn does not depend on it.
func startDrafter(ctx context.Context, drafts channel.Drafts, address string, id int64) *drafter {
	shown, stop := context.WithCancel(ctx)
	d := &drafter{drafts: drafts, address: address, id: id, changed: make(chan struct{}, 1), stop: stop, done: make(chan struct{})}
	d.latest.Store(&dialog.Message{})
	go d.run(shown)
	return d
}

// run shows the latest message, then again on every signal, until shown ends.
func (d *drafter) run(shown context.Context) {
	defer close(d.done)
	for shown.Err() == nil {
		d.drafts.Draft(shown, d.address, d.id, draftOf(*d.latest.Load()))
		select {
		case <-shown.Done():
		case <-d.changed:
		}
	}
}

// watch takes the model's message as it stands and signals the drafter; it never blocks.
func (d *drafter) watch(m dialog.Message) {
	d.latest.Store(&m)
	select {
	case d.changed <- struct{}{}:
	default:
	}
}

// close stops the drafter and waits until it has stopped: a draft call on its way is cut short, and none starts after.
func (d *drafter) close() {
	d.stop()
	<-d.done
}
