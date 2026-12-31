package agent

import (
	"cmp"
	"encoding/json"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
)

// TurnToolCall records one tool invocation observed inside a journal turn.
type TurnToolCall struct {
	Name       string
	IsError    bool
	ApprovalID string
}

// TurnFailure records one categorized failure observed inside a journal turn.
type TurnFailure struct {
	Category   string
	Message    string
	ApprovalID string
}

// ApprovalTool maps an approval.requested ID to its tool name within a turn.
type ApprovalTool struct {
	ID   string
	Tool string
}

// TurnTelemetry summarizes metrics and failures decoded from one recorded journal turn.
type TurnTelemetry struct {
	Turn            int64
	At              time.Time
	Duration        time.Duration
	Kind            string
	Outcome         string
	Engine          string
	Level           string
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	Compactions     int64
	Tools           []TurnToolCall
	Failures        []TurnFailure
	Approvals       []ApprovalTool
}

type pendingReplyTool struct {
	name    string
	isError bool
	content string
}

type turnFoldState struct {
	telemetry         TurnTelemetry
	in                inputData
	approvalTools     map[string]string
	pendingReplyTools []pendingReplyTool
	startedAt         time.Time
	finishedAt        time.Time
	repliedAt         time.Time
	repliedDuration   time.Duration
	hasReplied        bool
	hasDelivered      bool
	hasWithheld       bool
	hasSendFailed     bool
	finishedErr       string
	joined            bool
}

// InspectTurnTelemetry extracts structured telemetry metrics and categorized failures from a recorded journal turn.
func InspectTurnTelemetry(t journal.Turn) TurnTelemetry {
	if len(t.Events) == 0 {
		return TurnTelemetry{}
	}
	root := t.Events[0]
	var in inputData
	if json.Unmarshal(root.Data, &in) != nil {
		in = inputData{}
	}
	st := turnFoldState{
		telemetry: TurnTelemetry{
			Turn: root.Seq,
			At:   root.At.UTC(),
			Kind: string(in.Kind),
		},
		in:            in,
		approvalTools: make(map[string]string),
	}
	for _, ev := range t.Events {
		st.apply(ev)
	}
	return st.finish(root.At)
}

func (s *turnFoldState) apply(ev journal.Recorded) {
	switch ev.Type {
	case string(turnStarted):
		s.startedAt = ev.At.UTC()
	case string(modelReplied):
		s.repliedAt = ev.At.UTC()
		s.hasReplied = true
		s.applyReplied(ev.Data)
	case string(contextCompacted):
		s.applyCompacted(ev.Data)
	case string(approvalRequested):
		s.applyApprovalRequested(ev.Data)
	case string(toolExecuted):
		s.applyToolExecuted(ev.Data)
	case string(turnFinished):
		s.finishedAt = ev.At.UTC()
		s.applyFinished(ev.Data)
	case string(answerDelivered):
		s.hasDelivered = true
	case string(answerWithheld):
		s.hasWithheld = true
	case string(turnJoined):
		s.joined = true
	default:
		s.applyFailureEvent(ev)
	}
}

func (s *turnFoldState) applyFailureEvent(ev journal.Recorded) {
	switch ev.Type {
	case string(sendFailed), string(answerUndelivered):
		s.hasSendFailed = true
		s.applySendFailed(ev.Type, ev.Data)
	case string(approvalDecided):
		s.applyApprovalDecided(ev.Data)
	case string(faultNoted):
		s.applyFaultNoted(ev.Type, ev.Data)
	case string(engineAwaited):
		s.applyEngineAwaited(ev.Data)
	}
}

func (s *turnFoldState) applyReplied(raw json.RawMessage) {
	var d repliedData
	if json.Unmarshal(raw, &d) != nil {
		return
	}
	if d.Engine != "" {
		s.telemetry.Engine = d.Engine
	} else if s.telemetry.Engine == "" {
		s.telemetry.Engine = "unknown"
	}
	s.telemetry.Level = cmp.Or(d.Level, s.telemetry.Level, "default")
	if d.DurationMs > 0 {
		s.repliedDuration += time.Duration(d.DurationMs) * time.Millisecond
	}
	s.telemetry.InputTokens += d.Usage.InputTokens
	s.telemetry.OutputTokens += d.Usage.OutputTokens
	s.telemetry.CacheReadTokens += d.Usage.CacheReadInputTokens

	callNames := make(map[string]string)
	for _, p := range d.Message.Parts {
		if p.Type == dialog.ToolCall && p.ID != "" {
			callNames[p.ID] = resolvedToolCallName(p)
		}
	}
	for _, p := range d.Message.Parts {
		if p.Type != dialog.ToolResponse {
			continue
		}
		name := cmp.Or(callNames[p.ID], p.Name, "unknown")
		s.pendingReplyTools = append(s.pendingReplyTools, pendingReplyTool{
			name:    name,
			isError: p.IsError,
			content: p.Content,
		})
	}
}

func resolvedToolCallName(p dialog.Part) string {
	if p.Name == "tool_call" && len(p.Arguments) > 0 {
		var wrapped struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(p.Arguments, &wrapped) == nil && strings.TrimSpace(wrapped.Name) != "" {
			return strings.TrimSpace(wrapped.Name)
		}
	}
	return p.Name
}

func (s *turnFoldState) applyCompacted(raw json.RawMessage) {
	var d compactedData
	if json.Unmarshal(raw, &d) != nil {
		return
	}
	s.telemetry.Compactions++
	s.telemetry.InputTokens += d.Usage.InputTokens
	s.telemetry.OutputTokens += d.Usage.OutputTokens
	s.telemetry.CacheReadTokens += d.Usage.CacheReadInputTokens
}

func (s *turnFoldState) applyApprovalRequested(raw json.RawMessage) {
	var d approvalRequestedData
	if json.Unmarshal(raw, &d) == nil && d.ID != "" && d.Tool != "" {
		s.approvalTools[d.ID] = d.Tool
		s.telemetry.Approvals = append(s.telemetry.Approvals, ApprovalTool{ID: d.ID, Tool: d.Tool})
	}
}

func (s *turnFoldState) applyToolExecuted(raw json.RawMessage) {
	var d toolExecutedData
	if json.Unmarshal(raw, &d) != nil {
		return
	}
	if toolName := s.approvalTools[d.ID]; toolName != "" {
		s.telemetry.Tools = append(s.telemetry.Tools, TurnToolCall{Name: toolName, IsError: d.IsError})
		if d.IsError {
			s.addFailure("tool", labeledText(toolName, d.Content))
		}
		return
	}
	s.telemetry.Tools = append(s.telemetry.Tools, TurnToolCall{
		Name:       "approved_tool",
		IsError:    d.IsError,
		ApprovalID: d.ID,
	})
	if d.IsError {
		s.telemetry.Failures = append(s.telemetry.Failures, TurnFailure{
			Category:   "tool",
			Message:    cutEllipsis(d.Content, summaryCut),
			ApprovalID: d.ID,
		})
	}
}

func (s *turnFoldState) applyFinished(raw json.RawMessage) {
	var d finishedData
	if json.Unmarshal(raw, &d) == nil && d.Error != "" {
		s.finishedErr = d.Error
		s.addFailure("engine", d.Error)
	}
}

func (s *turnFoldState) applySendFailed(evType string, raw json.RawMessage) {
	var d sendFailedData
	if json.Unmarshal(raw, &d) == nil {
		s.addFailure("delivery", labeledText(evType, d.Error))
	}
}

func (s *turnFoldState) applyApprovalDecided(raw json.RawMessage) {
	var d approvalDecidedData
	if json.Unmarshal(raw, &d) == nil && d.Status == unshown {
		s.addFailure("approval", labeledText("approval unshown", d.Error))
	}
}

func (s *turnFoldState) applyFaultNoted(evType string, raw json.RawMessage) {
	var d faultNotedData
	if json.Unmarshal(raw, &d) == nil {
		s.addFailure("fault", labeledText(cmp.Or(d.Action, evType), d.Error))
	}
}

func (s *turnFoldState) applyEngineAwaited(raw json.RawMessage) {
	var d awaitedData
	if json.Unmarshal(raw, &d) == nil {
		s.addFailure("engine", labeledText(string(engineAwaited), d.Error))
	}
}

func (s *turnFoldState) addFailure(category, msg string) {
	s.telemetry.Failures = append(s.telemetry.Failures, TurnFailure{
		Category: category,
		Message:  cutEllipsis(msg, summaryCut),
	})
}

func (s *turnFoldState) flushReplyTools() {
	skip := make(map[string]int, len(s.telemetry.Approvals))
	for _, ap := range s.telemetry.Approvals {
		skip[ap.Tool]++
	}
	for _, pt := range s.pendingReplyTools {
		if !pt.isError && skip[pt.name] > 0 {
			skip[pt.name]--
			continue
		}
		s.telemetry.Tools = append(s.telemetry.Tools, TurnToolCall{Name: pt.name, IsError: pt.isError})
		if pt.isError {
			s.addFailure("tool", labeledText(cmp.Or(pt.name, "tool error"), pt.content))
		}
	}
}

func (s *turnFoldState) finish(rootAt time.Time) TurnTelemetry {
	s.flushReplyTools()
	switch {
	case s.repliedDuration > 0:
		s.telemetry.Duration = s.repliedDuration
	case !s.startedAt.IsZero() && !s.finishedAt.IsZero():
		s.telemetry.Duration = max(s.finishedAt.Sub(s.startedAt), 0)
	case !s.repliedAt.IsZero() && !rootAt.IsZero():
		s.telemetry.Duration = max(s.repliedAt.Sub(rootAt.UTC()), 0)
	}
	if s.joined {
		s.telemetry.Outcome = "joined"
	} else {
		s.telemetry.Outcome = turnOutcome(s.in.Kind, s.hasReplied, s.hasDelivered, s.hasWithheld, s.hasSendFailed, s.finishedErr)
	}
	return s.telemetry
}

func labeledText(prefix, detail string) string {
	if detail == "" {
		return prefix
	}
	return prefix + ": " + detail
}
