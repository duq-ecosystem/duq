package agent

import (
	"context"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// approvals leads the approvals of the tools on the channels: it names them, shows their cards, closes them when
// they are decided or left unanswered, and runs an approved call.
type approvals struct {
	// channels are the channels with approval cards by name.
	channels map[string]channel.Approvals
	// execute runs an approved call: the gate's ExecuteApproved.
	execute func(context.Context, approval.Pending) (tools.Result, error)
	place   place
	ledger  *ledger
}

// turnRecorder collects the approvals requested during one model call.
type turnRecorder struct {
	pending []approval.Pending
}

func (r *turnRecorder) Record(_ context.Context, p approval.Pending) error {
	r.pending = append(r.pending, p)
	return nil
}

// ids returns the identifiers of the approvals of the turn seq, in order: <seq>-1, <seq>-2 and so on.
func (*approvals) ids(seq int64) func() string {
	var n int
	return func() string {
		n++
		return fmt.Sprintf("%d-%d", seq, n)
	}
}

// nothingBefore is what precedes the step of a turn that needs nothing first.
func nothingBefore(context.Context, *turn) error { return nil }

// closeUnanswered closes every approval still undecided as unanswered by the turn t.
func (r *approvals) closeUnanswered(ctx context.Context, t *turn) error {
	for _, ap := range r.ledger.pending() {
		if err := r.decide(ctx, t.seq, ap, channel.ApprovalUnanswered); err != nil {
			return err
		}
	}
	return nil
}

// prepare readies the turn t of a press for its step: it decides the approval the press answers, ends the turn
// without a step when that approval is no longer open, and runs the approved call.
func (r *approvals) prepare(ctx context.Context, t *turn) error {
	open, err := r.decidePress(ctx, t)
	if err != nil {
		return err
	}
	if !open {
		return r.endWithoutStep(ctx, t)
	}
	return r.runApproved(ctx, t)
}

// decidePress decides, once, the approval the press of the turn t answers as the press says, and reports whether
// the approval was still open.
func (r *approvals) decidePress(ctx context.Context, t *turn) (bool, error) {
	if t.decided != nil {
		return true, nil
	}
	ap := r.ledger.approval(t.input.ApprovalID)
	if ap == nil {
		return false, nil
	}
	status := channel.ApprovalRejected
	if t.input.Approved {
		status = channel.ApprovalApproved
	}
	return true, r.decide(ctx, t.seq, ap, status)
}

// endWithoutStep appends the turn.started and the turn.finished of the turn t in one append.
func (r *approvals) endWithoutStep(ctx context.Context, t *turn) error {
	finished, err := event(t.seq, turnFinished, finishedData{})
	if err != nil {
		return err
	}
	return r.ledger.start(ctx, t, finished)
}

// runApproved runs the approved call of the turn t once and appends its outcome; a call that fails fails the turn.
func (r *approvals) runApproved(ctx context.Context, t *turn) error {
	if t.decided.status != channel.ApprovalApproved || t.executed != nil {
		return nil
	}
	res, err := r.execute(ctx, t.decided.Pending)
	if err != nil {
		return r.ledger.fail(ctx, t.seq, err)
	}
	return r.ledger.append(ctx, t.seq, toolExecuted, toolExecutedData{
		ID: t.decided.ID, Tool: t.decided.Tool, Content: res.Content, IsError: res.IsError,
	})
}

// decide clears the card of the approval ap and appends its approval.decided as status to the turn seq.
func (r *approvals) decide(ctx context.Context, seq int64, ap *openApproval, status channel.ApprovalStatus) error {
	if err := r.resolve(ctx, ap); err != nil {
		return err
	}
	return r.ledger.append(ctx, seq, approvalDecided, approvalDecidedData{ID: ap.ID, Status: string(status)})
}

// resolve clears the buttons of the card of the approval ap, when it was shown.
func (r *approvals) resolve(ctx context.Context, ap *openApproval) error {
	if ap.messageID == "" {
		return nil
	}
	cards, err := r.cards(ap.Channel)
	if err != nil {
		return err
	}
	if err := cards.ResolveApproval(ctx, ap.Address, ap.messageID); err != nil {
		return fmt.Errorf("resolve approval %s: %w", ap.ID, err)
	}
	return nil
}

// cards returns the channel of the name, which shows the cards of the approvals it holds.
func (r *approvals) cards(name string) (channel.Approvals, error) {
	cards, ok := r.channels[name]
	if !ok {
		return nil, fmt.Errorf("the channel %s of an approval does not support approvals", name)
	}
	return cards, nil
}

// requestEvents returns the approval.requested of the pending calls of the turn seq, addressed to the owner in the
// default channel.
func (r *approvals) requestEvents(seq int64, pending []approval.Pending) ([]journal.Event, error) {
	events := make([]journal.Event, 0, len(pending))
	for _, p := range pending {
		e, err := event(seq, approvalRequested, requestedData(p, r.place.channel, r.place.address))
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

// show sends the card of every approval of the turn t neither shown nor decided, and appends its approval.shown.
func (r *approvals) show(ctx context.Context, t *turn) error {
	for _, ap := range t.unshown() {
		cards, err := r.cards(ap.Channel)
		if err != nil {
			return err
		}
		msgID, err := cards.SendApproval(ctx, ap.Address, channel.ApprovalCard{
			ID: ap.ID, Tool: ap.Tool, Description: ap.Description, Arguments: string(ap.Arguments),
		})
		if err != nil {
			return fmt.Errorf("send approval %s of %s: %w", ap.ID, t.origin, err)
		}
		if err := r.ledger.append(ctx, t.seq, approvalShown, approvalShownData{ID: ap.ID, MessageID: msgID}); err != nil {
			return err
		}
		r.ledger.log.Info("approval shown", "request_id", t.origin, "approval_id", ap.ID)
	}
	return nil
}
