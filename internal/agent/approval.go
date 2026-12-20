package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
)

// The types of the events of an approval lifecycle, kept in the append-only journal (A-6).
const (
	approvalRequested = "approval.requested"
	approvalShown     = "approval.shown"
	approvalDecided   = "approval.decided"
	toolExecuted      = "tool.executed"
)

// approvalRequestedData is the data of an approval.requested event.
type approvalRequestedData struct {
	ID          string          `json:"id"`
	Channel     string          `json:"channel"`
	Address     string          `json:"address"`
	Tool        string          `json:"tool"`
	Description string          `json:"description"`
	Arguments   json.RawMessage `json:"arguments"`
}

// approvalShownData is the data of an approval.shown event.
type approvalShownData struct {
	ID        string `json:"id"`
	MessageID string `json:"message_id"`
}

// approvalDecidedData is the data of an approval.decided event.
type approvalDecidedData struct {
	ID     string                 `json:"id"`
	Status channel.ApprovalStatus `json:"status"`
}

// toolExecutedData is the data of a tool.executed event.
type toolExecutedData struct {
	ID      string `json:"id"`
	Tool    string `json:"tool"`
	Content string `json:"content"`
	IsError bool   `json:"is_error"`
}

// openApproval holds a pending approval folded from approval.requested until it is decided.
type openApproval struct {
	id          string
	turn        int64
	channel     string
	address     string
	tool        string
	description string
	arguments   json.RawMessage
	messageID   string
	shown       bool
	decided     bool
}

// decidedApproval records the approval decided on a kindApproval turn.
type decidedApproval struct {
	id          string
	tool        string
	description string
	arguments   json.RawMessage
	status      channel.ApprovalStatus
}

// turnRecorder collects approval requests recorded during one engine.Step call.
type turnRecorder struct {
	pending []approval.Pending
}

func (r *turnRecorder) Record(_ context.Context, p approval.Pending) error {
	r.pending = append(r.pending, p)
	return nil
}

// seen returns the message of the turn as the model sees it, including approval notices and command marks.
func (t *turn) seen() dialog.Message {
	if t.input.Kind == kindApproval && t.decided != nil {
		return dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: t.approvalNotice()}}}
	}
	if len(t.unanswered) == 0 && t.input.Command == "" {
		return t.input.Message
	}
	var b strings.Builder
	for _, ap := range t.unanswered {
		fmt.Fprintf(&b, "[unanswered approval for %s (%s): the owner sent a new message without answering the confirmation prompt; the action did not run]\n", ap.tool, string(ap.arguments))
	}
	if t.input.Command != "" {
		fmt.Fprintf(&b, "[command /%s]\n", t.input.Command)
	}
	b.WriteString(t.input.Message.Text())
	return dialog.Message{Role: t.input.Message.Role, Parts: []dialog.Part{{Type: dialog.Text, Content: b.String()}}}
}

func (t *turn) approvalNotice() string {
	d := t.decided
	if d.status == channel.ApprovalRejected {
		return fmt.Sprintf("[rejected tool %s (%s): the owner declined this action]", d.tool, string(d.arguments))
	}
	outcome := "executed"
	if t.executed.IsError {
		outcome = "error"
	}
	return fmt.Sprintf("[approved tool %s (%s): %s]\n%s", d.tool, string(d.arguments), outcome, t.executed.Content)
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
		if ap.id == id {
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

func (s *state) foldApprovalEvent(t *turn, e journal.Event) (bool, error) {
	switch e.Type {
	case approvalRequested:
		return true, s.foldApprovalRequested(t, e)
	case approvalShown:
		return true, s.foldApprovalShown(t, e)
	case approvalDecided:
		return true, s.foldApprovalDecided(t, e)
	case toolExecuted:
		return true, s.foldToolExecuted(t, e)
	default:
		return false, nil
	}
}

func (s *state) foldApprovalRequested(t *turn, e journal.Event) error {
	var d approvalRequestedData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return err
	}
	ap := &openApproval{
		id:          d.ID,
		turn:        t.seq,
		channel:     d.Channel,
		address:     d.Address,
		tool:        d.Tool,
		description: d.Description,
		arguments:   d.Arguments,
	}
	s.approvals = append(s.approvals, ap)
	t.requested = append(t.requested, ap)
	return nil
}

func (s *state) foldApprovalShown(t *turn, e journal.Event) error {
	var d approvalShownData
	if err := json.Unmarshal(e.Data, &d); err != nil {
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
	var d approvalDecidedData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return err
	}
	if d.Status != channel.ApprovalApproved && d.Status != channel.ApprovalRejected && d.Status != channel.ApprovalUnanswered {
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
	if d.Status == channel.ApprovalUnanswered {
		t.unanswered = append(t.unanswered, *ap)
		return nil
	}
	t.decided = &decidedApproval{
		id:          ap.id,
		tool:        ap.tool,
		description: ap.description,
		arguments:   ap.arguments,
		status:      d.Status,
	}
	s.addApprovalContext(t)
	return nil
}

func (s *state) foldToolExecuted(t *turn, e journal.Event) error {
	var d toolExecutedData
	if err := json.Unmarshal(e.Data, &d); err != nil {
		return err
	}
	t.executed = &d
	s.addApprovalContext(t)
	return nil
}

func (a *Agent) approvalsFor(name string) (channel.Approvals, error) {
	ap, ok := a.channels[name].(channel.Approvals)
	if !ok {
		return nil, fmt.Errorf(noApprovalsText, name)
	}
	return ap, nil
}

func (a *Agent) resolveApproval(ctx context.Context, ap *openApproval, status channel.ApprovalStatus) error {
	if ap.messageID == "" {
		return nil
	}
	apCh, err := a.approvalsFor(ap.channel)
	if err != nil {
		return err
	}
	if err := apCh.ResolveApproval(ctx, ap.address, ap.messageID, status); err != nil {
		if ctx.Err() != nil {
			return nil //nolint:nilerr // the context ended: the core is stopping.
		}
		return fmt.Errorf("resolve approval %s: %w", ap.id, err)
	}
	return nil
}

func (a *Agent) prepareApprovalTurn(ctx context.Context, t *turn) (bool, error) {
	if t.decided == nil {
		ap := a.state.approval(t.input.ApprovalID)
		if ap == nil {
			if !t.started {
				if err := a.append(ctx, t.seq, turnStarted, struct{}{}); err != nil {
					return false, err
				}
			}
			return false, a.append(ctx, t.seq, turnFinished, finishedData{})
		}
		status := channel.ApprovalRejected
		if t.input.Approved {
			status = channel.ApprovalApproved
		}
		if err := a.resolveApproval(ctx, ap, status); err != nil || ctx.Err() != nil {
			return false, err
		}
		if err := a.append(ctx, t.seq, approvalDecided, approvalDecidedData{ID: ap.id, Status: status}); err != nil {
			return false, err
		}
	}
	if t.decided.status == channel.ApprovalApproved && t.executed == nil {
		return a.executeApproved(ctx, t)
	}
	return true, nil
}

func (a *Agent) executeApproved(ctx context.Context, t *turn) (bool, error) {
	res, err := a.gate.ExecuteApproved(ctx, approval.Pending{
		ID:          t.decided.id,
		Tool:        t.decided.tool,
		Description: t.decided.description,
		Arguments:   t.decided.arguments,
	})
	if err != nil {
		if ctx.Err() != nil {
			return false, nil //nolint:nilerr // the context ended: the core is stopping.
		}
		return false, a.append(ctx, t.seq, turnFinished, finishedData{Error: err.Error()})
	}
	err = a.append(ctx, t.seq, toolExecuted, toolExecutedData{
		ID:      t.decided.id,
		Tool:    t.decided.tool,
		Content: res.Content,
		IsError: res.IsError,
	})
	return err == nil, err
}

func (a *Agent) closeUnanswered(ctx context.Context, t *turn) error {
	for _, ap := range slices.Clone(a.state.approvals) {
		if err := a.resolveApproval(ctx, ap, channel.ApprovalUnanswered); err != nil || ctx.Err() != nil {
			return err
		}
		if err := a.append(ctx, t.seq, approvalDecided, approvalDecidedData{ID: ap.id, Status: channel.ApprovalUnanswered}); err != nil {
			return err
		}
	}
	return nil
}

func (a *Agent) approvalRequestEvents(seq int64, pending []approval.Pending) ([]journal.Event, error) {
	events := make([]journal.Event, 0, len(pending))
	for _, p := range pending {
		e, err := event(seq, approvalRequested, approvalRequestedData{
			ID:          p.ID,
			Channel:     a.defaultChannel,
			Address:     a.address,
			Tool:        p.Tool,
			Description: p.Description,
			Arguments:   p.Arguments,
		})
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, nil
}

func (a *Agent) showApprovals(ctx context.Context, t *turn) error {
	for _, ap := range t.unshown() {
		apCh, err := a.approvalsFor(ap.channel)
		if err != nil {
			return err
		}
		msgID, err := apCh.SendApproval(ctx, ap.address, channel.ApprovalCard{
			ID:          ap.id,
			Tool:        ap.tool,
			Description: ap.description,
			Arguments:   string(ap.arguments),
		})
		if err != nil {
			if ctx.Err() != nil {
				return nil //nolint:nilerr // the context ended: the core is stopping.
			}
			return fmt.Errorf("send approval %s of %s: %w", ap.id, t.origin, err)
		}
		if err := a.append(ctx, t.seq, approvalShown, approvalShownData{ID: ap.id, MessageID: msgID}); err != nil {
			return err
		}
		a.log.Info("approval shown", "request_id", t.origin, "approval_id", ap.id)
	}
	return nil
}
