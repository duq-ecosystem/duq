package agent

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// turns runs the turns on the engine one at a time in journal order, compacts their context, and delivers their
// answers.
type turns struct {
	log    *slog.Logger
	engine engine.Engine
	// tools returns the tools of one turn, whose calls with consequences rec records as pending approvals, each named
	// by nextID.
	tools     func(rec approval.Recorder, nextID func() string) tools.Provider
	limits    Limits
	channels  map[string]channel.Channel
	ledger    *ledger
	approvals *approvals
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

// step closes the approvals a message leaves unanswered or readies the turn t of a press, then, unless that finished
// the turn, starts the turn, compacts its context when it has reached the limit and appends the summary, has the model
// answer it in one call, and appends the events of its answer; a call that fails fails the turn, and a summary the
// journal refuses is returned. While the calls run, a channel with drafts shows the turn's draft, whose id is the
// turn's seq; a draft that fails fails the turn. A call cut short by the end of ctx leaves nothing in the journal: the
// next start of the core runs the turn again.
func (tr *turns) step(ctx context.Context, t *turn) error {
	var err error
	switch t.input.Kind {
	case kindMessage:
		err = tr.approvals.closeUnanswered(ctx, t)
	case kindApproval:
		err = tr.approvals.prepare(ctx, t)
	case kindVersion, kindNotice:
	}
	if err != nil || t.finished {
		return err
	}
	if err := tr.ledger.start(ctx, t); err != nil {
		return err
	}
	call, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var watch func(dialog.Message)
	stopDrafts := func() {}
	if drafts, ok := tr.channels[t.input.Channel].(channel.Drafts); ok {
		live := startDrafter(call, cancel, drafts, t.input.Address, t.seq)
		watch, stopDrafts = live.watch, live.close
	}
	records, err := tr.compact(call, t)
	if len(records) > 0 {
		if err := tr.ledger.append(ctx, t.seq, records...); err != nil {
			stopDrafts()
			return err
		}
	}
	if err == nil {
		records, err = tr.answer(call, t, watch)
	}
	stopDrafts()
	if err = failure(call, err); err != nil {
		return tr.ledger.fail(ctx, t.seq, err)
	}
	return tr.ledger.append(ctx, t.seq, records...)
}

// answer has the model answer the turn t in the call, and returns the events of the answer: the model's reply, the
// approvals it requested, and the turn's end.
func (tr *turns) answer(call context.Context, t *turn, watch func(dialog.Message)) ([]record, error) {
	var rec turnRecorder
	req := tr.ledger.request(t.seq)
	req.Watch, req.Tools = watch, tr.tools(&rec, ids(t.seq))
	reply, err := tr.call(call, req)
	if err != nil {
		return nil, err
	}
	records := []record{{modelReplied, repliedData{Message: reply.Message, Usage: reply.Usage, Session: reply.Session}}}
	records = append(records, tr.approvals.requestEvents(rec.pending)...)
	return append(records, record{turnFinished, finishedData{}}), nil
}

// call has the engine take the request; a reply without tool parts whose text is nothing but white space is
// engine.ErrNoText, for every engine.
func (tr *turns) call(ctx context.Context, req engine.Request) (engine.Reply, error) {
	reply, err := tr.engine.Step(ctx, req)
	if err == nil && !reply.Message.HasToolParts() && strings.TrimSpace(reply.Message.Text()) == "" {
		err = engine.ErrNoText
	}
	return reply, err
}

// compact returns, when the context has reached the limit, the context.compacted of the summary the model makes in
// the call of the context before the turn t, keeping its latest Limits.KeepTurns turns; none below the limit.
func (tr *turns) compact(call context.Context, t *turn) ([]record, error) {
	if !tr.ledger.full(tr.limits.Tokens) {
		return nil, nil
	}
	req, through, err := tr.ledger.summarising(t.seq, tr.limits.KeepTurns)
	if err != nil {
		return nil, err
	}
	reply, err := tr.call(call, req)
	if err != nil {
		return nil, fmt.Errorf("context compaction failed: %w", err)
	}
	tr.log.Info("context compacted", "request_id", t.origin)
	return []record{{contextCompacted, compactedData{Summary: reply.Message.Text(), Through: through, Usage: reply.Usage}}}, nil
}

// deliver sends the outcome of the finished turn t through the channel of its input, unless it was sent, and shows
// the cards of its approvals.
func (tr *turns) deliver(ctx context.Context, t *turn) error {
	if !t.answered {
		if err := tr.deliverAnswer(ctx, t); err != nil {
			return err
		}
	}
	return tr.approvals.show(ctx, t)
}

// deliverAnswer sends the outcome of the finished turn t message by message, from the one after the last its
// answer.part records, appends an answer.part after each message that has a later one and its answer.delivered after
// the last; an answer that is the silence marker is not sent, and the turn gets answer.withheld instead. A message that
// could not be sent while ctx lives closes the turn with answer.undelivered and its reason; a send cut short by the end
// of ctx, or an answer.part the journal refused, is returned and leaves the turn to the next start.
func (tr *turns) deliverAnswer(ctx context.Context, t *turn) error {
	ch, ok := tr.channels[t.input.Channel]
	if !ok {
		return fmt.Errorf("turn %s names the channel %q, which the core does not run", t.origin, t.input.Channel)
	}
	outcome, logged := answerWithheld, "answer withheld"
	if text, sent := t.text(); sent {
		for part := t.parts; ; part++ {
			more, err := ch.Send(ctx, t.input.Address, text, part)
			if err != nil && ctx.Err() != nil {
				return err
			}
			if err != nil {
				tr.log.Error("answer not delivered", "request_id", t.origin, "error", err)
				return tr.ledger.append(ctx, t.seq, record{answerUndelivered, undeliveredData{Error: err.Error()}})
			}
			if !more {
				break
			}
			if err := tr.ledger.append(ctx, t.seq, record{answerPart, noData{}}); err != nil {
				return err
			}
		}
		outcome, logged = answerDelivered, "answer delivered"
	}
	if err := tr.ledger.append(ctx, t.seq, record{outcome, noData{}}); err != nil {
		return err
	}
	tr.log.Info(logged, "request_id", t.origin)
	return nil
}
