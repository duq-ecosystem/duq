package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// turns runs the turns on the engine one at a time in journal order, compacts their context, and delivers their
// answers.
type turns struct {
	engine engine.Engine
	// tools returns the tools of one turn, whose calls with consequences rec records as pending approvals, each named
	// by nextID.
	tools     func(rec approval.Recorder, nextID func() string) tools.Provider
	limits    Limits
	channels  map[string]channel.Channel
	ledger    *ledger
	approvals *approvals
	// before is what precedes the step of a turn, by the kind of its input; it may finish the turn.
	before map[kind]func(ctx context.Context, t *turn) error
}

// advance runs and delivers the open turns in order until none is left; an answer that could not be sent is an
// error.
func (tr *turns) advance(ctx context.Context) error {
	for t := tr.ledger.next(); t != nil; t = tr.ledger.next() {
		next := tr.step
		if t.finished {
			next = tr.deliver
		}
		if err := next(ctx, t); err != nil {
			return err
		}
	}
	return nil
}

// step runs what precedes the step of the turn by its kind, then, unless that finished the turn, starts the turn and
// has the model answer it.
func (tr *turns) step(ctx context.Context, t *turn) error {
	if err := tr.before[t.input.Kind](ctx, t); err != nil || t.finished {
		return err
	}
	if err := tr.ledger.start(ctx, t); err != nil {
		return err
	}
	return tr.runEngineStep(ctx, t)
}

// runEngineStep has the model answer the turn t in one call and appends the events of its answer; a call that fails
// fails the turn. While the call runs, a channel with drafts shows the turn's draft, whose id is the turn's seq; a
// draft that fails fails the turn. A call cut short by the end of ctx leaves nothing in the journal: the next start
// of the core runs the turn again.
func (tr *turns) runEngineStep(ctx context.Context, t *turn) error {
	call, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var live *drafter
	if drafts, ok := tr.channels[t.input.Channel].(channel.Drafts); ok {
		live = startDrafter(call, cancel, drafts, t.input.Address, t.seq)
	}
	events, err := tr.answer(call, t, live.watcher())
	live.close()
	if err = failure(call, err); err != nil {
		return tr.ledger.fail(ctx, t.seq, err)
	}
	return tr.ledger.appendAll(ctx, events...)
}

// answer compacts the context when it has reached the limit, has the model answer the turn t in the call, and
// returns the events of the answer.
func (tr *turns) answer(call context.Context, t *turn, watch func(dialog.Message)) ([]journal.Event, error) {
	if tr.ledger.full(tr.limits.Tokens) {
		if err := tr.compact(call, t); err != nil {
			return nil, err
		}
	}
	var rec turnRecorder
	req := tr.ledger.request(t.seq)
	req.Watch, req.Tools = watch, tr.tools(&rec, tr.approvals.ids(t.seq))
	reply, err := tr.engine.Step(call, req)
	if err == nil {
		err = noText(reply.Message)
	}
	if err != nil {
		return nil, err
	}
	return tr.answerEvents(t.seq, reply, rec.pending)
}

// noText is engine.ErrNoText for a reply without tool parts whose text is nothing but white space, for every engine.
func noText(m dialog.Message) error {
	if !m.HasToolParts() && strings.TrimSpace(m.Text()) == "" {
		return engine.ErrNoText
	}
	return nil
}

// answerEvents returns the events of the answer of the turn seq: the model's reply, the approvals it requested, and
// the turn's end.
func (tr *turns) answerEvents(seq int64, reply engine.Reply, pending []approval.Pending) ([]journal.Event, error) {
	replied, err := event(seq, modelReplied, repliedData{Message: reply.Message, Usage: reply.Usage, Session: reply.Session})
	if err != nil {
		return nil, err
	}
	requests, err := tr.approvals.requestEvents(seq, pending)
	if err != nil {
		return nil, err
	}
	finished, err := event(seq, turnFinished, finishedData{})
	if err != nil {
		return nil, err
	}
	return slices.Concat([]journal.Event{replied}, requests, []journal.Event{finished}), nil
}

// compact has the model summarise the context before the turn t in the call, keeping its latest Limits.KeepTurns
// turns, and appends the summary.
func (tr *turns) compact(call context.Context, t *turn) error {
	req, through, err := tr.ledger.summarising(t.seq, tr.limits.KeepTurns)
	if err != nil {
		return err
	}
	reply, err := tr.engine.Step(call, req)
	if err == nil {
		err = noText(reply.Message)
	}
	if err != nil {
		return fmt.Errorf("context compaction failed: %w", err)
	}
	if err := tr.ledger.append(call, t.seq, contextCompacted, compactedData{Summary: reply.Message.Text(), Through: through, Usage: reply.Usage}); err != nil {
		return err
	}
	tr.ledger.log.Info("context compacted", "request_id", t.origin)
	return nil
}

// deliver sends the outcome of the finished turn through the channel of its input, unless it was sent, and shows
// the cards of its approvals.
func (tr *turns) deliver(ctx context.Context, t *turn) error {
	if !t.answered {
		if err := tr.deliverAnswer(ctx, t); err != nil {
			return err
		}
	}
	return tr.approvals.show(ctx, t)
}

// deliverAnswer sends the outcome of the finished turn t and appends its answer.delivered; an answer that is the
// silence marker is not sent, and the turn gets answer.withheld instead. An outcome that could not be sent is an
// error and leaves the turn without answer.delivered, so that the next start of the core sends it again from the
// journal.
func (tr *turns) deliverAnswer(ctx context.Context, t *turn) error {
	ch, ok := tr.channels[t.input.Channel]
	if !ok {
		return fmt.Errorf("turn %s names the channel %q, which the core does not run", t.origin, t.input.Channel)
	}
	text, sent := t.text()
	if !sent {
		if err := tr.ledger.append(ctx, t.seq, answerWithheld, struct{}{}); err != nil {
			return err
		}
		tr.ledger.log.Info("answer withheld", "request_id", t.origin)
		return nil
	}
	if err := ch.Send(ctx, t.input.Address, text); err != nil {
		return fmt.Errorf("deliver the answer of %s: %w", t.origin, err)
	}
	if err := tr.ledger.append(ctx, t.seq, answerDelivered, struct{}{}); err != nil {
		return err
	}
	tr.ledger.log.Info("answer delivered", "request_id", t.origin)
	return nil
}
