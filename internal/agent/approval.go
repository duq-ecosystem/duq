package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// The types of the events of an approval lifecycle, kept in the append-only journal (A-6).
const (
	approvalRequested = "approval.requested"
	approvalShown     = "approval.shown"
	approvalDecided   = "approval.decided"
	toolExecuted      = "tool.executed"
)

// approvalShownData is the data of an approval.shown event.
type approvalShownData struct {
	ID        string `json:"id"`
	MessageID string `json:"message_id"`
}

// toolExecutedData is the data of a tool.executed event.
type toolExecutedData struct {
	ID      string `json:"id"`
	Tool    string `json:"tool"`
	Content string `json:"content"`
	IsError bool   `json:"is_error"`
}

// noApprovalsText is the error of a start whose default channel does not implement channel.Approvals.
const noApprovalsText = "the default channel %s does not support approvals"

// approvals leads the approvals of the tools on the channels: it shows their cards, closes them when they are
// decided or left unanswered, and runs an approved call.
type approvals struct {
	// channels are the channels with approval cards by name.
	channels map[string]channel.Approvals
	// execute runs an approved call: the gate's ExecuteApproved.
	execute func(context.Context, approval.Pending) (tools.Result, error)
	place   *place
	ledger  *ledger
}

// openApproval holds a pending approval folded from approval.requested until it is decided.
type openApproval struct {
	approvalRequestedData
	turn      int64
	messageID string
	shown     bool
	decided   bool
}

// decidedApproval records the approval decided on a kindApproval turn.
type decidedApproval struct {
	approval.Pending
	status channel.ApprovalStatus
}

// turnRecorder collects approval requests recorded during one engine.Step call.
type turnRecorder struct {
	pending []approval.Pending
}

func (r *turnRecorder) Record(_ context.Context, p approval.Pending) error {
	r.pending = append(r.pending, p)
	return nil
}

// seen returns the message of the turn as the model sees it, including unanswered approvals and command marks, unless
// its kind sees it otherwise.
func (t *turn) seen() dialog.Message {
	if t.kind.seen != nil {
		return t.kind.seen(t)
	}
	if len(t.unanswered) == 0 && t.input.Command == "" {
		return t.input.Message
	}
	var b strings.Builder
	for _, ap := range t.unanswered {
		fmt.Fprintf(&b, "[unanswered approval for %s (%s): the owner sent a new message without answering the confirmation prompt; the action did not run]\n", ap.Tool, string(ap.Arguments))
	}
	if t.input.Command != "" {
		fmt.Fprintf(&b, "[command /%s]\n", t.input.Command)
	}
	b.WriteString(t.input.Message.Text())
	return dialog.TextMessage(t.input.Message.Role, b.String())
}

// approvalNotice returns the message of a turn of an approval as the model sees it: the notice of its decision, which
// the context receives once it is known.
func (t *turn) approvalNotice() dialog.Message {
	d := t.decided
	if d.status == channel.ApprovalRejected {
		return dialog.TextMessage(dialog.User, fmt.Sprintf("[rejected tool %s (%s): the owner declined this action]", d.Tool, string(d.Arguments)))
	}
	outcome := "executed"
	if t.executed.IsError {
		outcome = "error"
	}
	return dialog.TextMessage(dialog.User, fmt.Sprintf("[approved tool %s (%s): %s]\n%s", d.Tool, string(d.Arguments), outcome, t.executed.Content))
}

// approvalAnswer returns the answer of a finished turn of an approval: the silence marker when the approval was no
// longer pending and the turn ended without a step, else the model's.
func (t *turn) approvalAnswer() string {
	if t.decided == nil {
		return silence
	}
	return t.answer
}

// unshown returns the requested approvals of t that have neither been shown nor decided.
func (t *turn) unshown() []*openApproval {
	var out []*openApproval
	for _, ap := range t.requested {
		if !ap.shown && !ap.decided {
			out = append(out, ap)
		}
	}
	return out
}

func (s *state) approval(id string) *openApproval {
	for _, ap := range s.approvals {
		if ap.ID == id {
			return ap
		}
	}
	return nil
}

func (s *state) closeIfComplete(t *turn) {
	if !t.answered || len(t.unshown()) > 0 {
		return
	}
	s.open = slices.DeleteFunc(s.open, func(o *turn) bool { return o == t })
}

func (s *state) addApprovalContext(t *turn) {
	if t.contextAdded || !t.started || t.decided == nil {
		return
	}
	if t.decided.status == channel.ApprovalApproved && t.executed == nil {
		return
	}
	t.contextAdded = true
	s.context = append(s.context, entry{turn: t.seq, message: t.seen()})
}

func (s *state) foldApprovalRequested(t *turn, e journal.Event) error {
	d, err := decode[approvalRequestedData](e)
	if err != nil {
		return err
	}
	ap := &openApproval{approvalRequestedData: d, turn: t.seq}
	s.approvals = append(s.approvals, ap)
	t.requested = append(t.requested, ap)
	return nil
}

func (s *state) foldApprovalShown(t *turn, e journal.Event) error {
	d, err := decode[approvalShownData](e)
	if err != nil {
		return err
	}
	ap := s.approval(d.ID)
	if ap == nil {
		return fmt.Errorf("approval %q is not open", d.ID)
	}
	ap.shown = true
	ap.messageID = d.MessageID
	s.closeIfComplete(t)
	return nil
}

func (s *state) foldApprovalDecided(t *turn, e journal.Event) error {
	d, err := decode[approvalDecidedData](e)
	if err != nil {
		return err
	}
	status := channel.ApprovalStatus(d.Status)
	if status != channel.ApprovalApproved && status != channel.ApprovalRejected && status != channel.ApprovalUnanswered {
		return fmt.Errorf("unknown approval status %q", d.Status)
	}
	ap := s.approval(d.ID)
	if ap == nil {
		return fmt.Errorf("approval %q is not open", d.ID)
	}
	ap.decided = true
	s.approvals = slices.DeleteFunc(s.approvals, func(cur *openApproval) bool { return cur == ap })
	if owner := s.turn(ap.turn); owner != nil {
		s.closeIfComplete(owner)
	}
	if status == channel.ApprovalUnanswered {
		t.unanswered = append(t.unanswered, *ap)
		return nil
	}
	t.decided = &decidedApproval{Pending: ap.pending(), status: status}
	s.addApprovalContext(t)
	return nil
}

func (s *state) foldToolExecuted(t *turn, e journal.Event) error {
	d, err := decode[toolExecutedData](e)
	if err != nil {
		return err
	}
	t.executed = &d
	s.addApprovalContext(t)
	return nil
}

func (a *approvals) approvalsFor(name string) (channel.Approvals, error) {
	ap, ok := a.channels[name]
	if !ok {
		return nil, fmt.Errorf(noApprovalsText, name)
	}
	return ap, nil
}

func (a *approvals) resolve(ctx context.Context, ap *openApproval, status channel.ApprovalStatus) error {
	if ap.messageID == "" {
		return nil
	}
	apCh, err := a.approvalsFor(ap.Channel)
	if err != nil {
		return err
	}
	if err := apCh.ResolveApproval(ctx, ap.Address, ap.messageID, status); err != nil {
		if ctx.Err() != nil {
			return nil //nolint:nilerr // the context ended: the core is stopping.
		}
		return fmt.Errorf("resolve approval %s: %w", ap.ID, err)
	}
	return nil
}

func (a *approvals) prepare(ctx context.Context, t *turn) (bool, error) {
	if t.decided == nil {
		ap := a.ledger.state.approval(t.input.ApprovalID)
		if ap == nil {
			finished, err := event(t.seq, turnFinished, finishedData{})
			if err != nil {
				return false, err
			}
			return false, a.ledger.start(ctx, t, finished)
		}
		status := channel.ApprovalRejected
		if t.input.Approved {
			status = channel.ApprovalApproved
		}
		if decided, err := a.decide(ctx, t.seq, ap, status); !decided {
			return false, err
		}
	}
	if t.decided.status == channel.ApprovalApproved && t.executed == nil {
		return a.executeApproved(ctx, t)
	}
	return true, nil
}

func (a *approvals) executeApproved(ctx context.Context, t *turn) (bool, error) {
	res, err := a.execute(ctx, t.decided.Pending)
	if err != nil {
		if ctx.Err() != nil {
			return false, nil //nolint:nilerr // the context ended: the core is stopping.
		}
		return false, a.ledger.append(ctx, t.seq, turnFinished, finishedData{Error: err.Error()})
	}
	err = a.ledger.append(ctx, t.seq, toolExecuted, toolExecutedData{
		ID:      t.decided.ID,
		Tool:    t.decided.Tool,
		Content: res.Content,
		IsError: res.IsError,
	})
	return err == nil, err
}

// closeUnanswered closes every approval still undecided as unanswered by the turn t, and reports whether the turn
// goes on.
func (a *approvals) closeUnanswered(ctx context.Context, t *turn) (bool, error) {
	for _, ap := range slices.Clone(a.ledger.state.approvals) {
		if decided, err := a.decide(ctx, t.seq, ap, channel.ApprovalUnanswered); !decided {
			return false, err
		}
	}
	return true, nil
}

// decide clears the card of the approval ap as status and appends its approval.decided to the turn seq, and reports
// whether the caller goes on: not after an error or once ctx has ended.
func (a *approvals) decide(ctx context.Context, seq int64, ap *openApproval, status channel.ApprovalStatus) (bool, error) {
	if err := a.resolve(ctx, ap, status); err != nil || ctx.Err() != nil {
		return false, err
	}
	if err := a.ledger.append(ctx, seq, approvalDecided, approvalDecidedData{ID: ap.ID, Status: string(status)}); err != nil {
		return false, err
	}
	return true, nil
}

func (a *approvals) requestEvents(seq int64, pending []approval.Pending) ([]journal.Event, error) {
	events := make([]journal.Event, 0, len(pending))
	for _, p := range pending {
		e, err := event(seq, approvalRequested, requestedData(p, a.place.channel, a.place.address))
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

func (a *approvals) show(ctx context.Context, t *turn) error {
	for _, ap := range t.unshown() {
		apCh, err := a.approvalsFor(ap.Channel)
		if err != nil {
			return err
		}
		msgID, err := apCh.SendApproval(ctx, ap.Address, channel.ApprovalCard{
			ID:          ap.ID,
			Tool:        ap.Tool,
			Description: ap.Description,
			Arguments:   string(ap.Arguments),
		})
		if err != nil {
			if ctx.Err() != nil {
				return nil //nolint:nilerr // the context ended: the core is stopping.
			}
			return fmt.Errorf("send approval %s of %s: %w", ap.ID, t.origin, err)
		}
		if err := a.ledger.append(ctx, t.seq, approvalShown, approvalShownData{ID: ap.ID, MessageID: msgID}); err != nil {
			return err
		}
		a.ledger.log.Info("approval shown", "request_id", t.origin, "approval_id", ap.ID)
	}
	return nil
}
