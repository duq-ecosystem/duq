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
func ids(seq int64) func() string {
	var n int
	return func() string {
		n++
		return fmt.Sprintf("%d-%d", seq, n)
	}
}

// nothingBefore is what precedes the step of a turn that needs nothing first.
func (*approvals) nothingBefore(context.Context, *turn) error { return nil }

// closeUnanswered closes every approval still undecided as unanswered by the turn t.
func (r *approvals) closeUnanswered(ctx context.Context, t *turn) error {
	for _, ap := range r.ledger.pending() {
		if err := r.decide(ctx, t.seq, ap, unanswered); err != nil {
			return err
		}
	}
	return nil
}

// prepare readies the turn t of a press for its step: it decides, once, the approval the press answers as the press
// says, ends the turn without a step, in one append, when that approval is no longer open, and runs the approved call
// once, its tool.started appended before and its outcome after; a call started before a stop is not run again. A call
// that fails while ctx lives has its error as an error outcome; one cut short by the end of ctx leaves the turn to the
// next start, which finds it interrupted.
func (r *approvals) prepare(ctx context.Context, t *turn) error {
	if t.decided == nil {
		ap := r.ledger.approval(t.input.ApprovalID)
		if ap == nil {
			return r.ledger.start(ctx, t, record{turnFinished, finishedData{}})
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
	if d.status != approved || t.called || t.executed != nil {
		return nil
	}
	if err := r.ledger.append(ctx, t.seq, record{toolStarted, toolStartedData{ID: d.ID}}); err != nil {
		return err
	}
	res, err := r.execute(ctx, approval.Pending{ID: d.ID, Tool: d.Tool, Description: d.Description, Arguments: d.Arguments})
	if err != nil && ctx.Err() != nil {
		return err
	}
	if err != nil {
		res = tools.Result{Content: err.Error(), IsError: true}
	}
	executed := toolExecutedData{ID: d.ID, Tool: d.Tool, Content: res.Content, IsError: res.IsError}
	return r.ledger.append(ctx, t.seq, record{toolExecuted, executed})
}

// decide clears the buttons of the card of the approval ap and appends its approval.decided as status to the turn
// seq.
func (r *approvals) decide(ctx context.Context, seq int64, ap *openApproval, status decision) error {
	cards, err := r.cards(ap.Channel)
	if err != nil {
		return err
	}
	if err := cards.ResolveApproval(ctx, ap.Address, ap.messageID); err != nil {
		return fmt.Errorf("resolve approval %s: %w", ap.ID, err)
	}
	return r.ledger.append(ctx, seq, record{approvalDecided, approvalDecidedData{ID: ap.ID, Status: status}})
}

// cards returns the channel of the name, which shows the cards of the approvals it holds.
func (r *approvals) cards(name string) (channel.Approvals, error) {
	cards, ok := r.channels[name]
	if !ok {
		return nil, fmt.Errorf("the channel %s of an approval does not support approvals", name)
	}
	return cards, nil
}

// requestEvents returns the approval.requested of the pending calls, addressed to the owner in the default channel.
func (r *approvals) requestEvents(pending []approval.Pending) []record {
	records := make([]record, 0, len(pending))
	for _, p := range pending {
		records = append(records, record{approvalRequested, approvalRequestedData{
			ID: p.ID, Tool: p.Tool, Description: p.Description, Arguments: p.Arguments,
			Channel: r.place.channel, Address: r.place.address,
		}})
	}
	return records
}

// show sends the card of every approval of the turn t not shown yet, and appends its approval.shown.
func (r *approvals) show(ctx context.Context, t *turn) error {
	for _, ap := range t.unshown() {
		cards, err := r.cards(ap.Channel)
		if err != nil {
			return err
		}
		card := channel.ApprovalCard{ID: ap.ID, Tool: ap.Tool, Description: ap.Description, Arguments: string(ap.Arguments)}
		msgID, err := cards.SendApproval(ctx, ap.Address, card)
		if err != nil {
			return fmt.Errorf("send approval %s of %s: %w", ap.ID, t.origin, err)
		}
		if err := r.ledger.append(ctx, t.seq, record{approvalShown, approvalShownData{ID: ap.ID, MessageID: msgID}}); err != nil {
			return err
		}
		r.log.Info("approval shown", "request_id", t.origin, "approval_id", ap.ID)
	}
	return nil
}
