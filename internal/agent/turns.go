package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// turns runs the turns on the engine and the commands of the core, one at a time in journal order, compacts the
// context of the turns, and delivers their answers.
type turns struct {
	log    *slog.Logger
	engine engine.Engine
	// tools returns the tools of one turn, whose calls with consequences record is given as pending approvals.
	tools     func(record func(approval.Pending)) tools.Provider
	limits    Limits
	channels  map[string]channel.Channel
	ledger    *ledger
	approvals *approvals
	commands  *commands
}

// advance runs the open turns and the commands of the core in the order of the journal, one at a time: it runs and
// delivers a turn and runs a command, until none is left, or until the answer of a turn did not arrive: that turn
// stays open, and the next advance, at the next input or the next start, sends it before anything later.
func (tr *turns) advance(ctx context.Context) error {
	for {
		c, t := tr.ledger.command(), tr.ledger.next()
		switch {
		case c != nil:
			if err := tr.commands.run(ctx, c); err != nil {
				return err
			}
		case t == nil:
			return nil
		case !t.finished:
			if err := tr.step(ctx, t); err != nil {
				return err
			}
		default:
			if arrived, err := tr.deliver(ctx, t); err != nil || !arrived {
				return err
			}
		}
	}
}

// step closes the approvals a message leaves unanswered or readies the turn t of a press, then, unless that finished
// the turn, starts the turn, compacts its context when it has reached the limit and appends the summary, has the model
// answer it in one call, and appends the events of its answer; a call that fails fails the turn, and a summary the
// journal refuses is returned. While the calls run, a channel with drafts shows the turn's draft, whose id is the
// turn's seq. A call cut short by the end of ctx leaves nothing in the journal: the next start of the core runs the
// turn again.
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
	var watch func(dialog.Message)
	stopDrafts := func() {}
	if drafts, ok := tr.channels[t.input.Channel].(channel.Drafts); ok {
		live := startDrafter(ctx, drafts, t.input.Address, t.seq)
		watch, stopDrafts = live.watch, live.close
	}
	records, err := tr.compact(ctx, t)
	if len(records) > 0 {
		if err := tr.ledger.append(ctx, t.seq, records...); err != nil {
			stopDrafts()
			return err
		}
	}
	if err == nil {
		records, err = tr.answer(ctx, t, watch)
	}
	stopDrafts()
	if err != nil {
		return tr.ledger.fail(ctx, t.seq, err)
	}
	return tr.ledger.append(ctx, t.seq, records...)
}

// answer has the model answer the turn t in the call, and returns the events of the answer: the model's reply, the
// approvals it requested, and the turn's end.
func (tr *turns) answer(call context.Context, t *turn, watch func(dialog.Message)) ([]record, error) {
	var pending []approval.Pending
	req := tr.ledger.request(t.seq)
	req.Watch, req.Tools = watch, tr.tools(func(p approval.Pending) { pending = append(pending, p) })
	reply, err := tr.call(call, req)
	if err != nil {
		return nil, err
	}
	records := []record{modelReplied.of(repliedData{Message: reply.Message, Usage: reply.Usage, Session: reply.Session})}
	records = append(records, tr.approvals.requestEvents(t.seq, pending)...)
	return append(records, turnFinished.of(finishedData{})), nil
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
	return []record{contextCompacted.of(compactedData{Summary: reply.Message.Text(), Through: through, Usage: reply.Usage})}, nil
}

// deliver sends the outcome of the finished turn t through the channel of its input, unless it was sent, and shows
// the cards of its approvals; it reports whether the outcome arrived or was closed, so that the turn is behind.
func (tr *turns) deliver(ctx context.Context, t *turn) (arrived bool, err error) {
	if !t.answered {
		if arrived, err := tr.deliverAnswer(ctx, t); err != nil || !arrived {
			return false, err
		}
	}
	return true, tr.approvals.show(ctx, t)
}

// deliverAnswer sends the outcome of the finished turn t message by message, from the one after the last its
// answer.part records, appends an answer.part after each message that has a later one and its answer.delivered after
// the last; an answer that is the silence marker is not sent, and the turn gets answer.withheld instead. It is the
// one place that reads the outcome of a send: a message the channel refused for good closes the turn with
// answer.undelivered and its reason; a message that did not arrive, the core's stop included, appends nothing and
// is reported, and leaves the turn open; an answer.part the journal refused is returned.
func (tr *turns) deliverAnswer(ctx context.Context, t *turn) (arrived bool, err error) {
	ch, ok := tr.channels[t.input.Channel]
	if !ok {
		return false, fmt.Errorf("turn %s names the channel %q, which the core does not run", t.origin, t.input.Channel)
	}
	outcome, logged := answerWithheld, "answer withheld"
	if text, sent := t.text(); sent {
		for part := t.parts; ; part++ {
			more, err := ch.Send(ctx, t.input.Address, text, part)
			switch {
			case errors.Is(err, channel.ErrRefused):
				tr.log.Error("answer not delivered", "request_id", t.origin, "error", err)
				return true, tr.ledger.append(ctx, t.seq, answerUndelivered.of(undeliveredData{Error: err.Error()}))
			case err != nil:
				tr.log.Warn("answer did not arrive", "request_id", t.origin, "error", err)
				return false, nil
			}
			if !more {
				break
			}
			if err := tr.ledger.append(ctx, t.seq, answerPart.of(noData{})); err != nil {
				return false, err
			}
		}
		outcome, logged = answerDelivered, "answer delivered"
	}
	if err := tr.ledger.append(ctx, t.seq, outcome.of(noData{})); err != nil {
		return false, err
	}
	tr.log.Info(logged, "request_id", t.origin)
	return true, nil
}
