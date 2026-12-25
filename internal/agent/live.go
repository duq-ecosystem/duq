package agent

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
)

// draftOf returns the draft of the model's message as it stands: the model's thinking, and what the owner sees of the
// answer written so far, asked of the one rule the sent answer is asked of.
func draftOf(m dialog.Message) channel.Draft {
	var thinking strings.Builder
	for _, p := range m.Parts {
		if p.Type == dialog.Reasoning {
			thinking.WriteString(p.Content)
		}
	}
	text, _ := visible(m.Text(), true)
	return channel.Draft{Thinking: thinking.String(), Text: text}
}

// compactionDraftOf returns the compacting draft of the summarising call's message as it stands: its reasoning and
// summary text so far, and no answer text.
func compactionDraftOf(m dialog.Message) channel.Draft {
	var reasoning strings.Builder
	for _, p := range m.Parts {
		if p.Type == dialog.Reasoning {
			reasoning.WriteString(p.Content)
		}
	}
	thought := strings.TrimSpace(reasoning.String())
	summary := strings.TrimSpace(m.Text())
	progress := summary
	if thought != "" && summary != "" {
		progress = thought + "\n" + summary
	} else if thought != "" {
		progress = thought
	}
	return channel.Draft{Compacting: true, Thinking: progress}
}

// drafter shows the draft of one turn while its model calls run. It is driven only by events: the start of the turn,
// the start of each compaction, and each report of the engine. One draft call is on its way at a time, and the next
// one shows the latest report.
type drafter struct {
	drafts  channel.Drafts
	address string
	id      int64
	latest  atomic.Pointer[channel.Draft]
	// changed holds at most one signal: there is a report the last draft did not show.
	changed chan struct{}
	stop    context.CancelFunc
	done    chan struct{}
}

// startDrafter starts showing the draft id at the address through drafts, beginning with initial, until it is closed
// or ctx ends. A draft has no outcome: the turn does not depend on it.
func startDrafter(ctx context.Context, drafts channel.Drafts, address string, id int64, initial channel.Draft) *drafter {
	shown, stop := context.WithCancel(ctx)
	d := &drafter{drafts: drafts, address: address, id: id, changed: make(chan struct{}, 1), stop: stop, done: make(chan struct{})}
	d.latest.Store(&initial)
	go d.run(shown)
	return d
}

// run shows the latest draft, then again on every signal that changed it, until shown ends.
func (d *drafter) run(shown context.Context) {
	defer close(d.done)
	var sent *channel.Draft
	for shown.Err() == nil {
		if next := d.latest.Load(); next != sent {
			sent = next
			d.drafts.Draft(shown, d.address, d.id, *next)
		}
		select {
		case <-shown.Done():
		case <-d.changed:
		}
	}
}

func (d *drafter) show(draft channel.Draft) {
	d.latest.Store(&draft)
	select {
	case d.changed <- struct{}{}:
	default:
	}
}

// beginCompaction shows the initial compacting draft before a summarising call reports; it is a no-op on a nil drafter.
func (d *drafter) beginCompaction() {
	if d != nil {
		d.show(channel.Draft{Compacting: true})
	}
}

// endCompaction clears the compacting flag once summarising calls finish; it is a no-op on a nil drafter.
func (d *drafter) endCompaction() {
	if d != nil {
		d.show(channel.Draft{})
	}
}

// watchCompaction takes the summarising call's message as it stands and signals the drafter; it never blocks.
func (d *drafter) watchCompaction(m dialog.Message) {
	d.show(compactionDraftOf(m))
}

// compactionWatcher returns the watcher of a summarising call, or nil when no drafter runs.
func (d *drafter) compactionWatcher() func(dialog.Message) {
	if d == nil {
		return nil
	}
	return d.watchCompaction
}

// watch takes the answer call's message as it stands and signals the drafter; it never blocks.
func (d *drafter) watch(m dialog.Message) {
	d.show(draftOf(m))
}

// watcher returns the watcher of an answer call, or nil when no drafter runs.
func (d *drafter) watcher() func(dialog.Message) {
	if d == nil {
		return nil
	}
	return d.watch
}

// close stops the drafter and waits until it has stopped: a draft call on its way is cut short, and none starts after.
func (d *drafter) close() {
	if d == nil {
		return
	}
	d.stop()
	<-d.done
}
