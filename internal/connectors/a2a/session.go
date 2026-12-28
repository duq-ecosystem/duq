package a2a

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/tools"
)

const (
	toolSendTask   = "send_task"
	toolGetTask    = "get_task"
	toolListTasks  = "list_tasks"
	toolCancelTask = "cancel_task"
)

var errSessionEnded = errors.New("the A2A session ended")

const sendTaskSchema = `{
  "type": "object",
  "properties": {
    "prompt": {
      "type": "string",
      "minLength": 1,
      "description": "Instruction or follow-up reply sent to the remote A2A agent."
    },
    "task_id": {
      "type": "string",
      "description": "Existing task ID when replying to an input-required/auth-required task or steering a task back to the owner's requirements."
    },
    "context_id": {
      "type": "string",
      "description": "Optional context ID grouping related tasks on the remote agent."
    },
    "metadata": {
      "type": "object",
      "description": "Optional key-value metadata sent with the message."
    }
  },
  "required": ["prompt"],
  "additionalProperties": false
}`

const taskIDSchema = `{
  "type": "object",
  "properties": {
    "task_id": {
      "type": "string",
      "minLength": 1,
      "description": "ID of the delegated A2A task (for board-backed gateways such as duq-swarm, this equals the board card ID)."
    }
  },
  "required": ["task_id"],
  "additionalProperties": false
}`

const listTasksSchema = `{
  "type": "object",
  "properties": {
    "context_id": {
      "type": "string",
      "description": "Optional context ID filter."
    },
    "status": {
      "type": "string",
      "enum": ["submitted", "working", "input-required", "auth-required", "completed", "failed", "canceled", "rejected"],
      "description": "Optional task state filter."
    },
    "limit": {
      "type": "integer",
      "minimum": 1,
      "maximum": 100,
      "description": "Maximum number of tasks to return (1-100, default 50)."
    }
  },
  "additionalProperties": false
}`

type sendTaskArgs struct {
	Prompt    string         `json:"prompt"`
	TaskID    string         `json:"task_id,omitempty"`
	ContextID string         `json:"context_id,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

type taskIDArgs struct {
	TaskID string `json:"task_id"`
}

type listTasksArgs struct {
	ContextID string `json:"context_id,omitempty"`
	Status    string `json:"status,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}

type listTasksOutput struct {
	Tasks []taskUpdateItem `json:"tasks"`
	Total int              `json:"total"`
}

type activeStream struct {
	cancel context.CancelFunc
}

type session struct {
	client    *Client
	card      *a2a.AgentCard
	a2aClient *a2aclient.Client
	changed   chan struct{}
	updated   chan string
	ended     chan struct{}
	endOnce   sync.Once
	closeOnce sync.Once
	wg        sync.WaitGroup

	mu      sync.Mutex
	closed  bool
	seq     uint64
	pending []taskUpdateItem
	streams map[a2a.TaskID]*activeStream
	running map[*activeStream]struct{}
}

var (
	_ connectors.Session     = (*session)(nil)
	_ connectors.Introduced  = (*session)(nil)
	_ connectors.Transported = (*session)(nil)
	_ connectors.Resources   = (*session)(nil)
	_ connectors.Instructed  = (*session)(nil)
)

const instructionsLimit = 2048

func newSession(client *Client, card *a2a.AgentCard, a2aCli *a2aclient.Client) *session {
	return &session{
		client:    client,
		card:      card,
		a2aClient: a2aCli,
		changed:   make(chan struct{}),
		updated:   make(chan string, 1),
		ended:     make(chan struct{}),
		streams:   map[a2a.TaskID]*activeStream{},
		running:   map[*activeStream]struct{}{},
	}
}

func (s *session) Transport() string { return connectors.A2A }

func (s *session) Introduction() (name, title string) {
	trimmed := strings.TrimSpace(s.card.Name)
	return trimmed, trimmed
}

func (s *session) Instructions() string {
	return cutUTF8(strings.TrimSpace(cardSummary(s.card)), instructionsLimit)
}

func (s *session) Changed() <-chan struct{} { return s.changed }
func (s *session) Ended() <-chan struct{}   { return s.ended }

func (s *session) end() { s.endOnce.Do(func() { close(s.ended) }) }

func (s *session) Close() {
	s.closeOnce.Do(func() {
		s.cancelAllStreams()
		s.end()
		s.wg.Wait()
		if err := s.a2aClient.Destroy(); err != nil && s.client.log != nil {
			s.client.log.Error("a2a session close", "agent", s.card.Name, "error", err)
		}
	})
}

func (s *session) Tools(context.Context) ([]connectors.Definition, connectors.Failure, error) {
	select {
	case <-s.ended:
		return nil, connectors.Failure{Cause: errSessionEnded}, nil
	default:
	}
	return []connectors.Definition{
		{
			Name:        toolSendTask,
			Description: sendTaskDescription(s.card),
			InputSchema: json.RawMessage(sendTaskSchema),
		},
		{
			Name:        toolGetTask,
			Description: fmt.Sprintf("Read the live runtime state, latest message, metadata, and artifacts of a task by task_id on %s.", s.card.Name),
			InputSchema: json.RawMessage(taskIDSchema),
			ReadOnly:    true,
		},
		{
			Name:        toolListTasks,
			Description: fmt.Sprintf("List active and recent tasks (with task_id, state, context_id, and metadata) on %s for live runtime inspection.", s.card.Name),
			InputSchema: json.RawMessage(listTasksSchema),
			ReadOnly:    true,
		},
		{
			Name:        toolCancelTask,
			Description: fmt.Sprintf("Force-cancel and stop an active or stuck task by task_id on %s.", s.card.Name),
			InputSchema: json.RawMessage(taskIDSchema),
		},
	}, connectors.Failure{}, nil
}

func sendTaskDescription(card *a2a.AgentCard) string {
	return "Directly start a standalone task, reply to an input-required task, or steer an active/existing task by task_id back to the owner's requirements on " + cardSummary(card)
}

func cardSummary(card *a2a.AgentCard) string {
	var b strings.Builder
	b.WriteString(card.Name)
	if desc := strings.TrimSpace(card.Description); desc != "" {
		b.WriteString(": ")
		b.WriteString(desc)
	}
	if !strings.HasSuffix(b.String(), ".") {
		b.WriteByte('.')
	}
	if len(card.Skills) > 0 {
		parts := make([]string, 0, len(card.Skills))
		for _, sk := range card.Skills {
			label := strings.TrimSpace(sk.Name)
			if label == "" {
				label = strings.TrimSpace(sk.ID)
			}
			if skDesc := strings.TrimSpace(sk.Description); skDesc != "" && label != "" {
				parts = append(parts, label+" ("+skDesc+")")
			} else if label != "" {
				parts = append(parts, label)
			}
		}
		if len(parts) > 0 {
			b.WriteString("\nSkills: ")
			b.WriteString(strings.Join(parts, "; "))
		}
	}
	return b.String()
}

func (s *session) Call(ctx context.Context, tool string, arguments json.RawMessage) (tools.Result, connectors.Failure, error) {
	select {
	case <-s.ended:
		return tools.Result{}, connectors.Failure{Cause: errSessionEnded}, nil
	default:
	}
	switch tool {
	case toolSendTask:
		return s.callSendTask(ctx, arguments)
	case toolGetTask:
		return s.callGetTask(ctx, arguments)
	case toolListTasks:
		return s.callListTasks(ctx, arguments)
	case toolCancelTask:
		return s.callCancelTask(ctx, arguments)
	default:
		return tools.Result{Content: fmt.Sprintf("unknown tool %q", tool), IsError: true}, connectors.Failure{}, nil
	}
}

func decodeStrict[T any](tool string, raw json.RawMessage, out *T) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return tool + ": arguments must be a JSON object"
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return tool + ": " + err.Error()
	}
	return ""
}

func buildSendRequest(args sendTaskArgs) *a2a.SendMessageRequest {
	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart(args.Prompt))
	msg.TaskID = a2a.TaskID(strings.TrimSpace(args.TaskID))
	msg.ContextID = strings.TrimSpace(args.ContextID)
	msg.Metadata = args.Metadata
	return &a2a.SendMessageRequest{Message: msg, Metadata: args.Metadata}
}

func (s *session) callSendTask(ctx context.Context, raw json.RawMessage) (tools.Result, connectors.Failure, error) {
	var args sendTaskArgs
	if wrong := decodeStrict(toolSendTask, raw, &args); wrong != "" {
		return tools.Result{Content: wrong, IsError: true}, connectors.Failure{}, nil
	}
	if strings.TrimSpace(args.Prompt) == "" {
		return tools.Result{Content: toolSendTask + ": prompt is required", IsError: true}, connectors.Failure{}, nil
	}
	req := buildSendRequest(args)
	if s.card.Capabilities.Streaming {
		return s.sendStreaming(ctx, req)
	}
	callCtx, cancel := s.client.withTimeout(ctx)
	defer cancel()
	callCtx, note := withNote(callCtx)

	res, err := s.a2aClient.SendMessage(callCtx, req)
	if errors.Is(err, a2a.ErrUnsupportedOperation) {
		if nextReq, ok := s.continueTerminalRequest(ctx, req); ok {
			req = nextReq
			res, err = s.a2aClient.SendMessage(callCtx, req)
		}
	}
	if err != nil {
		return s.handleCallError(note, err)
	}
	acc := newTaskAccumulator(req.Message.TaskID, req.Message.ContextID)
	item, _, _ := acc.apply(res)
	item.Seq = 0
	return s.formatItemResult(item)
}

func (s *session) callGetTask(ctx context.Context, raw json.RawMessage) (tools.Result, connectors.Failure, error) {
	var args taskIDArgs
	if wrong := decodeStrict(toolGetTask, raw, &args); wrong != "" {
		return tools.Result{Content: wrong, IsError: true}, connectors.Failure{}, nil
	}
	id := a2a.TaskID(strings.TrimSpace(args.TaskID))
	if id == "" {
		return tools.Result{Content: toolGetTask + ": task_id is required", IsError: true}, connectors.Failure{}, nil
	}
	callCtx, cancel := s.client.withTimeout(ctx)
	defer cancel()
	callCtx, note := withNote(callCtx)

	task, err := s.a2aClient.GetTask(callCtx, &a2a.GetTaskRequest{ID: id})
	if err != nil {
		return s.handleCallError(note, err)
	}
	return s.formatTaskResult(task)
}

func (s *session) callListTasks(ctx context.Context, raw json.RawMessage) (tools.Result, connectors.Failure, error) {
	var args listTasksArgs
	if len(bytes.TrimSpace(raw)) > 0 {
		if wrong := decodeStrict(toolListTasks, raw, &args); wrong != "" {
			return tools.Result{Content: wrong, IsError: true}, connectors.Failure{}, nil
		}
	}
	if args.Limit < 0 || args.Limit > 100 {
		return tools.Result{Content: toolListTasks + ": limit must be between 1 and 100", IsError: true}, connectors.Failure{}, nil
	}
	st, ok := parseTaskState(args.Status)
	if !ok {
		return tools.Result{Content: fmt.Sprintf("%s: unsupported status %q", toolListTasks, args.Status), IsError: true}, connectors.Failure{}, nil
	}
	callCtx, cancel := s.client.withTimeout(ctx)
	defer cancel()
	callCtx, note := withNote(callCtx)

	resp, err := s.a2aClient.ListTasks(callCtx, &a2a.ListTasksRequest{
		ContextID: strings.TrimSpace(args.ContextID),
		Status:    st,
		PageSize:  args.Limit,
	})
	if err != nil {
		if isIgnorableListErr(err, s.card, note) {
			return tools.Result{Content: err.Error(), IsError: true}, connectors.Failure{}, nil
		}
		return s.handleCallError(note, err)
	}
	items := make([]taskUpdateItem, 0, len(resp.Tasks))
	for _, task := range resp.Tasks {
		if task == nil {
			continue
		}
		acc := newTaskAccumulator("", "")
		item, _, _ := acc.apply(task)
		item.Seq = 0
		items = append(items, item)
	}
	data, err := marshalCompact(listTasksOutput{Tasks: items, Total: resp.TotalSize})
	if err != nil {
		return tools.Result{}, connectors.Failure{}, err
	}
	return tools.Result{Content: s.cutResult(data)}, connectors.Failure{}, nil
}

func parseTaskState(raw string) (a2a.TaskState, bool) {
	switch strings.TrimSpace(raw) {
	case "":
		return a2a.TaskStateUnspecified, true
	case "submitted":
		return a2a.TaskStateSubmitted, true
	case "working":
		return a2a.TaskStateWorking, true
	case "input-required":
		return a2a.TaskStateInputRequired, true
	case "auth-required":
		return a2a.TaskStateAuthRequired, true
	case "completed":
		return a2a.TaskStateCompleted, true
	case "failed":
		return a2a.TaskStateFailed, true
	case "canceled":
		return a2a.TaskStateCanceled, true
	case "rejected":
		return a2a.TaskStateRejected, true
	default:
		return a2a.TaskStateUnspecified, false
	}
}

func (s *session) callCancelTask(ctx context.Context, raw json.RawMessage) (tools.Result, connectors.Failure, error) {
	var args taskIDArgs
	if wrong := decodeStrict(toolCancelTask, raw, &args); wrong != "" {
		return tools.Result{Content: wrong, IsError: true}, connectors.Failure{}, nil
	}
	id := a2a.TaskID(strings.TrimSpace(args.TaskID))
	if id == "" {
		return tools.Result{Content: toolCancelTask + ": task_id is required", IsError: true}, connectors.Failure{}, nil
	}
	s.stopStream(id)

	callCtx, cancel := s.client.withTimeout(ctx)
	defer cancel()
	callCtx, note := withNote(callCtx)

	task, err := s.a2aClient.CancelTask(callCtx, &a2a.CancelTaskRequest{ID: id})
	if err != nil {
		return s.handleCallError(note, err)
	}
	return s.formatTaskResult(task)
}

func isAppCallErr(err error) bool {
	return errors.Is(err, a2a.ErrTaskNotFound) ||
		errors.Is(err, a2a.ErrTaskNotCancelable) ||
		errors.Is(err, a2a.ErrInvalidParams) ||
		errors.Is(err, a2a.ErrInvalidRequest) ||
		errors.Is(err, a2a.ErrMethodNotFound) ||
		errors.Is(err, a2a.ErrUnsupportedOperation)
}

func (s *session) continueTerminalRequest(ctx context.Context, req *a2a.SendMessageRequest) (*a2a.SendMessageRequest, bool) {
	if req.Message.TaskID == "" {
		return nil, false
	}
	callCtx, cancel := s.client.withTimeout(ctx)
	defer cancel()
	task, err := s.a2aClient.GetTask(callCtx, &a2a.GetTaskRequest{ID: req.Message.TaskID})
	if err != nil || !task.Status.State.Terminal() {
		return nil, false
	}
	msg := a2a.NewMessage(req.Message.Role, req.Message.Parts...)
	msg.ContextID = cmp.Or(req.Message.ContextID, task.ContextID)
	msg.Metadata = req.Message.Metadata
	return &a2a.SendMessageRequest{Message: msg, Metadata: req.Metadata}, true
}

func (s *session) handleCallError(note *exchangeNote, err error) (tools.Result, connectors.Failure, error) {
	if isAppCallErr(err) {
		return tools.Result{Content: err.Error(), IsError: true}, connectors.Failure{}, nil
	}
	failed := classifyError(note, err)
	if failed.Refused {
		s.end()
	}
	return tools.Result{}, failed, nil
}

func (s *session) formatTaskResult(task *a2a.Task) (tools.Result, connectors.Failure, error) {
	acc := newTaskAccumulator("", "")
	item, _, _ := acc.apply(task)
	item.Seq = 0
	return s.formatItemResult(item)
}

func (s *session) formatItemResult(item taskUpdateItem) (tools.Result, connectors.Failure, error) {
	data, err := marshalCompact(item)
	if err != nil {
		return tools.Result{}, connectors.Failure{}, err
	}
	return tools.Result{Content: s.cutResult(data)}, connectors.Failure{}, nil
}

func (s *session) cutResult(content string) string {
	limit := s.client.Result
	if limit <= 0 || len(content) <= limit {
		return content
	}
	return fmt.Sprintf("%s… (cut: the result was %d bytes)", cutUTF8(content, limit), len(content))
}

func cutUTF8(content string, limit int) string {
	if len(content) <= limit {
		return content
	}
	bound := limit
	for bound > 0 && !utf8.RuneStart(content[bound]) {
		bound--
	}
	return content[:bound]
}
