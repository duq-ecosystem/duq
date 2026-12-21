package agent

import (
	"context"
	_ "embed"
	"errors"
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

// systemText is the system text of Duq with the place of the silence marker.
//
//go:embed system.md
var systemText string

// system returns the system text of Duq, given to the model in every call.
func system() string {
	return fmt.Sprintf(systemText, silence)
}

// summary returns the block of the conversation's summary given to the model before the messages; empty for none.
func summary(text string) string {
	if text == "" {
		return ""
	}
	return "<conversation_summary>\n" + text + "\n</conversation_summary>"
}

// compaction is the instruction that has the model summarise the conversation before it.
//
//go:embed compaction.md
var compaction string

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
}

// advance runs and delivers the open turns in order. It stops when none is left or when ctx ends; an answer that could
// not be sent is an error.
func (tr *turns) advance(ctx context.Context) error {
	for len(tr.ledger.state.open) > 0 && ctx.Err() == nil {
		t := tr.ledger.state.open[0]
		if t.finished {
			if err := tr.deliver(ctx, t); err != nil {
				return err
			}
			continue
		}
		if err := tr.step(ctx, t); err != nil {
			return err
		}
	}
	return nil
}

// step starts the turn, compacts the context when it has reached the limit, and gives the model the context. While it
// runs, a channel with drafts shows the turn's draft, whose id is the turn's seq; a draft that fails fails the turn. A
// call cut short by the end of ctx leaves nothing in the journal: the next start of the core runs the turn again.
func (tr *turns) step(ctx context.Context, t *turn) error {
	if t.kind.before != nil {
		proceed, err := t.kind.before(ctx, t)
		if err != nil || !proceed || ctx.Err() != nil {
			return err
		}
	}
	if err := tr.ledger.start(ctx, t); err != nil {
		return err
	}
	return tr.runEngineStep(ctx, t)
}

func (tr *turns) runEngineStep(ctx context.Context, t *turn) error {
	call, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var live *drafter
	if drafts, ok := tr.channels[t.input.Channel].(channel.Drafts); ok {
		live = startDrafter(call, cancel, drafts, t.input.Address, t.seq)
	}
	defer live.close()
	if tr.ledger.state.size >= tr.limits.Tokens {
		compacted, err := tr.compact(ctx, call, t)
		if err != nil || !compacted {
			return err
		}
	}
	var rec turnRecorder
	var count int
	nextID := func() string {
		count++
		return fmt.Sprintf("%d-%d", t.seq, count)
	}
	reply, err := tr.engine.Step(call, engine.Request{
		System:   system(),
		Summary:  summary(tr.ledger.state.summary),
		Messages: tr.ledger.state.messages(t.seq),
		Session:  tr.ledger.state.session,
		Watch:    live.watcher(),
		Tools:    tr.tools(&rec, nextID),
	})
	live.close()
	if err == nil {
		err = noText(reply.Message)
	}
	err = failure(call, err)
	switch {
	case ctx.Err() != nil:
		return nil
	case err != nil:
		return tr.ledger.append(ctx, t.seq, turnFinished, finishedData{Error: err.Error()})
	}
	replied, err := event(t.seq, modelReplied, repliedData{Message: reply.Message, Usage: reply.Usage, Session: reply.Session})
	if err != nil {
		return err
	}
	reqs, err := tr.approvals.requestEvents(t.seq, rec.pending)
	if err != nil {
		return err
	}
	finished, err := event(t.seq, turnFinished, finishedData{})
	if err != nil {
		return err
	}
	return tr.ledger.appendAll(ctx, slices.Concat([]journal.Event{replied}, reqs, []journal.Event{finished})...)
}

// noText is engine.ErrNoText for a reply without tool parts whose text is nothing but white space, for every engine.
func noText(m dialog.Message) error {
	if !m.HasToolParts() && strings.TrimSpace(m.Text()) == "" {
		return engine.ErrNoText
	}
	return nil
}

// compact has the model summarise the turns of the context that started before the turn t but the latest
// Limits.KeepTurns of them, or all of them when that leaves none, in the turn's call, and appends the summary. It
// reports whether the turn goes on: a compaction that fails, or whose turn's draft failed, finishes the turn, and one
// cut short by the end of ctx leaves nothing.
func (tr *turns) compact(ctx, call context.Context, t *turn) (bool, error) {
	through, err := tr.ledger.state.cut(t.seq, tr.limits.KeepTurns)
	if err != nil {
		return false, err
	}
	instruction := dialog.TextMessage(dialog.User, compaction)
	reply, err := tr.engine.Step(call, engine.Request{
		System:   system(),
		Summary:  summary(tr.ledger.state.summary),
		Messages: append(tr.ledger.state.messages(through), instruction),
	})
	if err == nil {
		err = noText(reply.Message)
	}
	if ctx.Err() != nil {
		return false, nil //nolint:nilerr // the context ended: the core is stopping.
	}
	var draftErr draftError
	if failed := failure(call, err); errors.As(failed, &draftErr) {
		return false, tr.ledger.append(ctx, t.seq, turnFinished, finishedData{Error: failed.Error()})
	}
	if err != nil {
		return false, tr.ledger.append(ctx, t.seq, turnFinished, finishedData{Error: "context compaction failed: " + err.Error()})
	}
	if err := tr.ledger.append(ctx, t.seq, contextCompacted, compactedData{Summary: reply.Message.Text(), Through: through, Usage: reply.Usage}); err != nil {
		return false, err
	}
	tr.ledger.log.Info("context compacted", "request_id", t.origin)
	return true, nil
}

// deliver sends the outcome of the finished turn through the channel of its input and appends its answer.delivered;
// an answer that is the silence marker is not sent, and the turn gets answer.withheld instead. An outcome that could
// not be sent is an error and leaves the turn without answer.delivered, so that the next start of the core sends it
// again from the journal; a send cut short by the end of ctx leaves the turn the same way.
func (tr *turns) deliver(ctx context.Context, t *turn) error {
	if !t.answered {
		if err := tr.deliverAnswer(ctx, t); err != nil || ctx.Err() != nil {
			return err
		}
	}
	return tr.approvals.show(ctx, t)
}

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
		if ctx.Err() != nil {
			return nil //nolint:nilerr // the context ended: the core is stopping.
		}
		return fmt.Errorf("deliver the answer of %s: %w", t.origin, err)
	}
	if err := tr.ledger.append(ctx, t.seq, answerDelivered, struct{}{}); err != nil {
		return err
	}
	tr.ledger.log.Info("answer delivered", "request_id", t.origin)
	return nil
}
