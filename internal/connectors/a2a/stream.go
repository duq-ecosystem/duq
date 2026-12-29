package a2a

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"strings"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type taskUpdateFeed struct {
	Items []taskUpdateItem `json:"items"`
}

type taskUpdateItem struct {
	Seq       uint64            `json:"seq,omitempty"`
	TaskID    string            `json:"task_id,omitempty"`
	ContextID string            `json:"context_id,omitempty"`
	State     string            `json:"state,omitempty"`
	Text      string            `json:"text,omitempty"`
	Metadata  map[string]any    `json:"metadata,omitempty"`
	Artifacts []artifactSummary `json:"artifacts,omitempty"`
	Timestamp string            `json:"timestamp,omitempty"`
}

type artifactSummary struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Text        string `json:"text,omitempty"`
}

type streamFirst struct {
	item        taskUpdateItem
	appErrText  string
	unsupported bool
	failed      connectors.Failure
	err         error
}

// Resources lists the task updates resource of the A2A session.
func (s *session) Resources(context.Context) ([]connectors.Resource, connectors.Failure, error) {
	return []connectors.Resource{{
		URI:         UpdatesURI,
		Name:        "tasks",
		Description: "Asynchronous state transitions and artifacts of delegated A2A tasks.",
		MIMEType:    "application/json",
	}}, connectors.Failure{}, nil
}

// ReadResource drains queued background task updates as JSON {"items":[...]}.
func (s *session) ReadResource(_ context.Context, uri string) (connectors.ResourceContent, connectors.Failure, error) {
	if uri != UpdatesURI {
		return connectors.ResourceContent{}, connectors.Failure{Cause: fmt.Errorf("unknown resource %q", uri)}, nil
	}
	s.mu.Lock()
	items := s.pending
	s.pending = nil
	s.mu.Unlock()
	if items == nil {
		items = []taskUpdateItem{}
	}
	text, err := marshalCompact(taskUpdateFeed{Items: items})
	if err != nil {
		return connectors.ResourceContent{}, connectors.Failure{}, err
	}
	return connectors.ResourceContent{URI: uri, MIMEType: "application/json", Text: s.cutResult(text)}, connectors.Failure{}, nil
}

// Subscribe discovers active remote tasks via ListTasks and attaches SubscribeToTask streams in the background.
func (s *session) Subscribe(ctx context.Context, uri string) (connectors.Failure, error) {
	if uri != UpdatesURI {
		return connectors.Failure{Cause: fmt.Errorf("unknown resource %q", uri)}, nil
	}
	for _, st := range []a2a.TaskState{a2a.TaskStateSubmitted, a2a.TaskStateWorking} {
		failed, err := s.recoverActiveState(ctx, st)
		if failed.Occurred() || err != nil {
			return failed, err
		}
	}
	return connectors.Failure{}, nil
}

func (s *session) recoverActiveState(ctx context.Context, st a2a.TaskState) (connectors.Failure, error) {
	reqCtx, cancel := s.client.withTimeout(ctx)
	defer cancel()
	reqCtx, note := withNote(reqCtx)

	resp, err := s.a2aClient.ListTasks(reqCtx, &a2a.ListTasksRequest{Status: st, IncludeArtifacts: true})
	if err != nil {
		if isIgnorableListErr(err, s.card, note) {
			return connectors.Failure{}, nil
		}
		failed := classifyError(note, err)
		if failed.Refused {
			s.end()
		}
		return failed, nil
	}
	for _, task := range resp.Tasks {
		if task != nil && task.ID != "" {
			s.startResubscribe(ctx, task)
		}
	}
	return connectors.Failure{}, nil
}

func isIgnorableListErr(err error, card *a2a.AgentCard, note *exchangeNote) bool {
	if errors.Is(err, a2a.ErrUnsupportedOperation) || errors.Is(err, a2a.ErrMethodNotFound) {
		return true
	}
	if prev := note.last.Load(); prev != nil && prev.Refused {
		return false
	}
	return !requiresAuth(card) && (errors.Is(err, a2a.ErrUnauthenticated) || errors.Is(err, a2a.ErrUnauthorized))
}

// Unsubscribe stops nothing on individual tasks; streams end when tasks finish or the session closes.
func (s *session) Unsubscribe(_ context.Context, uri string) (connectors.Failure, error) {
	if uri != UpdatesURI {
		return connectors.Failure{Cause: fmt.Errorf("unknown resource %q", uri)}, nil
	}
	return connectors.Failure{}, nil
}

// Updated returns the channel notified whenever background task updates are queued.
func (s *session) Updated() <-chan string { return s.updated }

func (s *session) enqueueUpdate(item taskUpdateItem) {
	if item.Timestamp == "" {
		item.Timestamp = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}
	s.mu.Lock()
	s.seq++
	item.Seq = s.seq
	s.pending = append(s.pending, item)
	s.mu.Unlock()

	select {
	case s.updated <- UpdatesURI:
	default:
	}
}

func (s *session) cancelAllStreams() {
	s.mu.Lock()
	s.closed = true
	handles := make([]*activeStream, 0, len(s.running))
	for h := range s.running {
		handles = append(handles, h)
	}
	clear(s.running)
	clear(s.streams)
	s.mu.Unlock()
	for _, h := range handles {
		h.cancel()
	}
}

func (s *session) trackStream(stream *activeStream) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.running[stream] = struct{}{}
	return true
}

func (s *session) registerStream(id a2a.TaskID, stream *activeStream) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	if id != "" {
		if _, exists := s.streams[id]; exists {
			return false
		}
		s.streams[id] = stream
	}
	s.running[stream] = struct{}{}
	return true
}

func (s *session) replaceStream(id a2a.TaskID, stream *activeStream) {
	if id == "" {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		stream.cancel()
		return
	}
	prev := s.streams[id]
	s.streams[id] = stream
	s.mu.Unlock()
	if prev != nil && prev != stream {
		prev.cancel()
	}
}

func (s *session) stopStream(id a2a.TaskID) {
	s.mu.Lock()
	prev, ok := s.streams[id]
	delete(s.streams, id)
	s.mu.Unlock()
	if ok && prev != nil {
		prev.cancel()
	}
}

func (s *session) clearStream(id a2a.TaskID, stream *activeStream) {
	s.mu.Lock()
	delete(s.running, stream)
	if id != "" && s.streams[id] == stream {
		delete(s.streams, id)
	}
	s.mu.Unlock()
}

func (s *session) sendStreaming(ctx context.Context, req *a2a.SendMessageRequest) (tools.Result, connectors.Failure, error) {
	first := s.sendStreamingOnce(ctx, req)
	if first.unsupported {
		if nextReq, ok := s.continueTerminalRequest(ctx, req); ok {
			first = s.sendStreamingOnce(ctx, nextReq)
		}
	}
	if first.appErrText != "" {
		return tools.Result{Content: first.appErrText, IsError: true}, connectors.Failure{}, nil
	}
	if first.err != nil || first.failed.Occurred() {
		if first.failed.Refused {
			s.end()
		}
		return tools.Result{}, first.failed, first.err
	}
	return s.formatItemResult(first.item)
}

func (s *session) sendStreamingOnce(ctx context.Context, req *a2a.SendMessageRequest) streamFirst {
	if req.Message.TaskID != "" {
		s.stopStream(req.Message.TaskID)
	}
	streamCtx, cancelStream := context.WithCancel(context.WithoutCancel(ctx))
	streamCtx, note := withNote(streamCtx)
	handle := &activeStream{cancel: cancelStream}
	if !s.trackStream(handle) {
		cancelStream()
		return streamFirst{failed: connectors.Failure{Cause: errSessionEnded}}
	}
	if req.Message.TaskID != "" {
		s.replaceStream(req.Message.TaskID, handle)
	}

	firstCh := make(chan streamFirst, 1)
	s.wg.Go(func() {
		s.consumeSendStream(streamCtx, note, handle, req, firstCh)
	})

	callCtx, cancelCall := s.client.withTimeout(ctx)
	defer cancelCall()

	select {
	case first := <-firstCh:
		return first
	case <-callCtx.Done():
		cancelStream()
		return streamFirst{failed: connectors.Failure{Cause: callCtx.Err()}}
	}
}

func (s *session) consumeSendStream(
	streamCtx context.Context,
	note *exchangeNote,
	handle *activeStream,
	req *a2a.SendMessageRequest,
	firstCh chan<- streamFirst,
) {
	defer handle.cancel()
	acc := newTaskAccumulator(req.Message.TaskID, req.Message.ContextID)
	defer func() { s.clearStream(acc.taskID, handle) }()

	delivered := false
	settled := false
	for ev, err := range s.a2aClient.SendStreamingMessage(streamCtx, req) {
		if err != nil {
			s.handleSendStreamError(streamCtx, note, err, delivered, firstCh)
			return
		}
		item, actionable, terminal := acc.apply(ev)
		if actionable {
			settled = true
		}
		if !terminal && acc.taskID != "" {
			s.replaceStream(acc.taskID, handle)
		}
		if !delivered {
			delivered = true
			firstCh <- streamFirst{item: item}
			if terminal {
				return
			}
			continue
		}
		if actionable {
			s.enqueueUpdate(item)
		}
		if terminal {
			return
		}
	}
	if !delivered {
		firstCh <- streamFirst{failed: connectors.Failure{Cause: errors.New("stream ended without an event")}}
		return
	}
	if !settled {
		s.recoverDroppedStream(streamCtx, acc.taskID, acc)
	}
}

func (s *session) handleSendStreamError(
	streamCtx context.Context,
	note *exchangeNote,
	err error,
	delivered bool,
	firstCh chan<- streamFirst,
) {
	if !delivered {
		if isAppCallErr(err) {
			firstCh <- streamFirst{
				appErrText:  err.Error(),
				unsupported: errors.Is(err, a2a.ErrUnsupportedOperation),
			}
			return
		}
		firstCh <- streamFirst{failed: classifyError(note, err)}
		return
	}
	if streamCtx.Err() == nil {
		s.end()
	}
}

func (s *session) startResubscribe(ctx context.Context, initial *a2a.Task) {
	streamCtx, cancelStream := context.WithCancel(context.WithoutCancel(ctx))
	handle := &activeStream{cancel: cancelStream}
	if !s.registerStream(initial.ID, handle) {
		cancelStream()
		return
	}
	s.wg.Go(func() {
		defer cancelStream()
		defer s.clearStream(initial.ID, handle)
		acc := newTaskAccumulator(initial.ID, initial.ContextID)
		_, _, _ = acc.apply(initial)
		s.consumeResubscribe(streamCtx, initial.ID, acc, s.a2aClient.SubscribeToTask(streamCtx, &a2a.SubscribeToTaskRequest{ID: initial.ID}))
	})
}

func (s *session) consumeResubscribe(
	streamCtx context.Context,
	taskID a2a.TaskID,
	acc *taskAccumulator,
	events iter.Seq2[a2a.Event, error],
) {
	settled := false
	for ev, err := range events {
		if err != nil {
			if errors.Is(err, a2a.ErrUnsupportedOperation) {
				s.pollTerminalOnce(streamCtx, taskID, acc)
				return
			}
			if streamCtx.Err() == nil && !errors.Is(err, a2a.ErrTaskNotFound) {
				s.end()
			}
			return
		}
		item, actionable, terminal := acc.apply(ev)
		if actionable {
			settled = true
			s.enqueueUpdate(item)
		}
		if terminal {
			return
		}
	}
	if !settled {
		s.recoverDroppedStream(streamCtx, taskID, acc)
	}
}

func (s *session) recoverDroppedStream(streamCtx context.Context, taskID a2a.TaskID, acc *taskAccumulator) {
	if streamCtx.Err() != nil {
		return
	}
	if taskID != "" && s.fetchTerminalFallback(streamCtx, taskID, acc) {
		return
	}
	s.end()
}

func (s *session) pollTerminalOnce(ctx context.Context, taskID a2a.TaskID, acc *taskAccumulator) {
	if s.fetchTerminalFallback(ctx, taskID, acc) {
		return
	}
}

func (s *session) fetchTerminalFallback(ctx context.Context, taskID a2a.TaskID, acc *taskAccumulator) bool {
	getCtx, cancel := s.client.withTimeout(ctx)
	defer cancel()
	task, err := s.a2aClient.GetTask(getCtx, &a2a.GetTaskRequest{ID: taskID})
	if err != nil || task == nil {
		return false
	}
	item, actionable, _ := acc.apply(task)
	if actionable {
		s.enqueueUpdate(item)
	}
	return actionable
}

type taskAccumulator struct {
	taskID    a2a.TaskID
	contextID string
	state     string
	text      string
	timestamp string
	metadata  map[string]any
	order     []a2a.ArtifactID
	artifacts map[a2a.ArtifactID]artifactSummary
}

func newTaskAccumulator(taskID a2a.TaskID, contextID string) *taskAccumulator {
	return &taskAccumulator{
		taskID:    taskID,
		contextID: contextID,
		artifacts: map[a2a.ArtifactID]artifactSummary{},
	}
}

func (a *taskAccumulator) apply(ev a2a.Event) (item taskUpdateItem, actionable, terminal bool) {
	switch v := ev.(type) {
	case *a2a.Message:
		a.updateIDs(v.TaskID, v.ContextID)
		a.state = cmp.Or(a.state, "message")
		a.text = partsText(v.Parts)
		return a.snapshot(), true, v.TaskID == ""
	case *a2a.Task:
		a.updateIDs(v.ID, v.ContextID)
		a.state = stateName(v.Status.State)
		if txt := taskText(v); txt != "" {
			a.text = txt
		}
		if len(v.Metadata) > 0 {
			a.metadata = v.Metadata
		}
		a.timestamp = formatTime(v.Status.Timestamp)
		a.setArtifacts(v.Artifacts)
		return a.snapshot(), isActionableState(v.Status.State), v.Status.State.Terminal()
	case *a2a.TaskArtifactUpdateEvent:
		a.updateIDs(v.TaskID, v.ContextID)
		a.state = cmp.Or(a.state, stateName(a2a.TaskStateWorking))
		a.mergeArtifact(v.Artifact, v.Append)
		return a.snapshot(), false, false
	case *a2a.TaskStatusUpdateEvent:
		a.updateIDs(v.TaskID, v.ContextID)
		a.state = stateName(v.Status.State)
		if v.Status.Message != nil {
			a.text = partsText(v.Status.Message.Parts)
		}
		if len(v.Metadata) > 0 {
			a.metadata = v.Metadata
		}
		a.timestamp = formatTime(v.Status.Timestamp)
		return a.snapshot(), isActionableState(v.Status.State) || hasAlertMetadata(v.Metadata), v.Status.State.Terminal()
	default:
		return a.snapshot(), false, false
	}
}

func (a *taskAccumulator) updateIDs(taskID a2a.TaskID, contextID string) {
	if taskID != "" {
		a.taskID = taskID
	}
	if contextID != "" {
		a.contextID = contextID
	}
}

func (a *taskAccumulator) setArtifacts(list []*a2a.Artifact) {
	if len(list) == 0 {
		return
	}
	a.order = a.order[:0]
	clear(a.artifacts)
	for _, art := range list {
		a.mergeArtifact(art, false)
	}
}

func (a *taskAccumulator) mergeArtifact(art *a2a.Artifact, appendChunk bool) {
	if art == nil {
		return
	}
	chunk := partsText(art.Parts)
	prev, exists := a.artifacts[art.ID]
	if !exists {
		a.order = append(a.order, art.ID)
	}
	if exists && appendChunk {
		prev.Text += chunk
		prev.Name = cmp.Or(art.Name, prev.Name)
		prev.Description = cmp.Or(art.Description, prev.Description)
		a.artifacts[art.ID] = prev
		return
	}
	a.artifacts[art.ID] = artifactSummary{
		ID:          string(art.ID),
		Name:        art.Name,
		Description: art.Description,
		Text:        chunk,
	}
}

func (a *taskAccumulator) snapshot() taskUpdateItem {
	var arts []artifactSummary
	if len(a.order) > 0 {
		arts = make([]artifactSummary, 0, len(a.order))
		for _, id := range a.order {
			arts = append(arts, a.artifacts[id])
		}
	}
	return taskUpdateItem{
		TaskID:    string(a.taskID),
		ContextID: a.contextID,
		State:     a.state,
		Text:      a.text,
		Metadata:  a.metadata,
		Artifacts: arts,
		Timestamp: a.timestamp,
	}
}

func hasAlertMetadata(meta map[string]any) bool {
	if len(meta) == 0 {
		return false
	}
	v, ok := meta["alert"].(string)
	return ok && strings.TrimSpace(v) != ""
}

func isActionableState(st a2a.TaskState) bool {
	switch st {
	case a2a.TaskStateInputRequired, a2a.TaskStateAuthRequired,
		a2a.TaskStateCompleted, a2a.TaskStateFailed, a2a.TaskStateCanceled, a2a.TaskStateRejected:
		return true
	case a2a.TaskStateUnspecified, a2a.TaskStateSubmitted, a2a.TaskStateWorking:
		return false
	default:
		return false
	}
}

func stateName(st a2a.TaskState) string {
	switch st {
	case a2a.TaskStateSubmitted:
		return "submitted"
	case a2a.TaskStateWorking:
		return "working"
	case a2a.TaskStateInputRequired:
		return "input-required"
	case a2a.TaskStateAuthRequired:
		return "auth-required"
	case a2a.TaskStateCompleted:
		return "completed"
	case a2a.TaskStateFailed:
		return "failed"
	case a2a.TaskStateCanceled:
		return "canceled"
	case a2a.TaskStateRejected:
		return "rejected"
	case a2a.TaskStateUnspecified:
		return ""
	default:
		return strings.ToLower(strings.TrimPrefix(string(st), "TASK_STATE_"))
	}
}

func taskText(t *a2a.Task) string {
	if t == nil {
		return ""
	}
	if t.Status.Message != nil {
		if txt := partsText(t.Status.Message.Parts); txt != "" {
			return txt
		}
	}
	for i := len(t.History) - 1; i >= 0; i-- {
		if m := t.History[i]; m != nil && m.Role == a2a.MessageRoleAgent {
			if txt := partsText(m.Parts); txt != "" {
				return txt
			}
		}
	}
	return ""
}

func partsText(parts a2a.ContentParts) string {
	lines := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == nil {
			continue
		}
		switch v := p.Content.(type) {
		case a2a.Text:
			lines = append(lines, string(v))
		case a2a.Data:
			if encoded, err := marshalCompact(v.Value); err == nil {
				lines = append(lines, encoded)
			}
		case a2a.URL:
			if p.Filename != "" {
				lines = append(lines, "[url] "+string(v)+" "+p.Filename)
			} else {
				lines = append(lines, "[url] "+string(v))
			}
		case a2a.Raw:
			lines = append(lines, fmt.Sprintf("[raw %d bytes]", len(v)))
		}
	}
	return strings.Join(lines, "\n")
}

func formatTime(ts *time.Time) string {
	if ts == nil {
		return ""
	}
	return ts.UTC().Format("2006-01-02T15:04:05.000Z")
}

func marshalCompact(v any) (string, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}
