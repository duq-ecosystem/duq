package agent

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// approvals leads the approvals of the tools on the channels: it shows their cards, closes them when they are decided
// or left unanswered, and runs an approved call.
type approvals struct {
	log *slog.Logger
	// cards are the approval cards of the default channel, where every card is shown.
	cards channel.Approvals
	// channels are the channels the core runs by name: a card is closed through the one it was shown in.
	channels map[string]channel.Channel
	// execute runs an approved call: the gate's ExecuteApproved.
	execute         func(context.Context, approval.Pending) (tools.Result, error)
	executeExternal func(context.Context, approval.Pending) (tools.Result, error)
	place           place
	ledger          *ledger
}

// closeUnanswered closes every approval still undecided in the same session as unanswered by the turn t.
func (r *approvals) closeUnanswered(ctx context.Context, t *turn) error {
	session := t.sessionKey()
	for _, ap := range r.ledger.pending() {
		if normalizeSession(ap.session) != session {
			continue
		}
		if err := r.decide(ctx, t.seq, ap, unanswered); err != nil {
			return err
		}
	}
	return nil
}

// prepare readies the turn t of a press for its step: it decides, once, the approval the press answers as the press
// says, ends the turn without a step, in one append, when that approval is no longer open, and runs the approved call
// once, its tool.started appended before and its outcome after; a call started before a stop is not run again. A call
// that fails has its error as an error outcome; one the core's stop cut short has ended ctx, in which the journal
// appends no outcome, and the next start finds the call interrupted.
func (r *approvals) prepare(ctx context.Context, t *turn) error {
	if t.decided == nil {
		ap := r.ledger.approval(t.input.ApprovalID)
		if ap == nil {
			return r.ledger.start(ctx, t, turnFinished.of(finishedData{}))
		}
		status := rejected
		if t.input.Approved {
			status = approved
		}
		if err := r.decide(ctx, t.seq, ap, status); err != nil {
			return err
		}
	}
	d := t.decided
	if t.status != approved || t.called || t.executed != nil {
		return nil
	}
	return r.runApproved(ctx, t, d)
}

func (r *approvals) runApproved(ctx context.Context, t *turn, d *openApproval) error {
	if err := r.ledger.append(ctx, t.seq, toolStarted.of(toolStartedData{ID: d.ID})); err != nil {
		return err
	}
	exec := r.execute
	if d.External && r.executeExternal != nil {
		exec = r.executeExternal
	}
	res, err := runCall(ctx, r.log, d.Tool, func() (tools.Result, error) {
		return exec(ctx, approval.Pending{Tool: d.Tool, Description: d.Description, Arguments: d.Arguments})
	})
	if err != nil {
		return err
	}
	executed := toolExecutedData{ID: d.ID, Content: res.JournalContent(), IsError: res.IsError}
	return r.ledger.append(ctx, t.seq, toolExecuted.of(executed))
}

// decide clears the buttons of the card of the approval ap and appends its approval.decided as status to the turn
// seq. Buttons that cannot be removed are logged and noted as fault.noted in the same append: the decision is a fact
// of the journal, and a press on a decided approval runs nothing. A removal the core's stop cut short is not: it has
// ended ctx, in which the journal appends no decision, and the next start decides again.
func (r *approvals) decide(ctx context.Context, seq int64, ap *openApproval, status decision) error {
	var records []record
	if err := r.closeCard(ctx, ap); err != nil && ctx.Err() == nil {
		r.log.Error("approval card not closed", "approval_id", ap.ID, "error", err)
		records = append(records, faultNoted.of(faultNotedData{
			Action: "the removal of the buttons of the card of " + ap.Tool,
			Error:  err.Error(),
		}))
	}
	records = append(records, approvalDecided.of(approvalDecidedData{ID: ap.ID, Status: status}))
	return r.ledger.append(ctx, seq, records...)
}

// closeCard clears the buttons of the card of the approval ap through the channel the card was shown in, which a
// switch may have left other than the default one. A channel the core does not run, or one without approvals, is an
// error that names it.
func (r *approvals) closeCard(ctx context.Context, ap *openApproval) error {
	shown, ok := r.channels[ap.Channel].(channel.Approvals)
	if !ok {
		return fmt.Errorf("the core runs no channel %q with approvals", ap.Channel)
	}
	return shown.ResolveApproval(ctx, ap.Address, ap.messageID)
}

// requestEvents returns the approval.requested of the pending calls of the turn t, named by the turn and their
// order, <seq>-1, <seq>-2 and so on, and addressed to the owner in the default channel.
func (r *approvals) requestEvents(t *turn, pending []approval.Pending) []record {
	external := t.isGroupChat() && t.input.Kind == kindTrigger
	records := make([]record, 0, len(pending))
	for i, p := range pending {
		records = append(records, approvalRequested.of(approvalRequestedData{
			ID: fmt.Sprintf("%d-%d", t.seq, i+1), Tool: p.Tool, Description: p.Description, Arguments: p.Arguments,
			Channel: r.place.channel, Address: r.place.address, External: external,
		}))
	}
	return records
}

// show sends the card of every approval of the turn t not shown yet, one at a time, and appends its approval.shown; the
// last card carries said, the answer of t the owner gets with it, and its approval.shown is appended with the
// answer.delivered of t. No said is an answer that is not sent with a card;
// a card that cannot be sent closes its approval as unshown. It is the one place that reads the outcome of the send
// of a card, by the rule of an answer's message: the outcome is logged once the journal holds it, and a send the
// core's stop cut short ends in a context in which the journal appends nothing, so the card is sent by the next
// start.
func (r *approvals) show(ctx context.Context, t *turn, said string) error {
	for len(t.owed) > 0 {
		ap := t.owed[0]
		card := channel.ApprovalCard{ID: ap.ID, Tool: ap.Tool, Description: ap.Description, Arguments: string(ap.Arguments)}
		if len(t.owed) == 1 {
			card.Text = said
		}
		msgID, cause := r.cards.SendApproval(ctx, ap.Address, card)
		records := []record{approvalShown.of(approvalShownData{ID: ap.ID, MessageID: msgID})}
		if card.Text != "" {
			records = append(records, answerDelivered.of(noData{}))
		}
		if cause != nil {
			records = []record{approvalDecided.of(approvalDecidedData{ID: ap.ID, Status: unshown, Error: cause.Error()})}
		}
		if err := r.ledger.append(ctx, t.seq, records...); err != nil {
			return err
		}
		if cause != nil {
			r.ledger.answers.Store(false)
			r.log.Error("approval card not shown", "request_id", t.origin, "approval_id", ap.ID, "error", cause)
		} else {
			r.log.Info("approval shown", "request_id", t.origin, "approval_id", ap.ID)
		}
	}
	return nil
}
