package isolated

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

type memSessionKey struct{ agent, branch, id string }
type memIdemKey struct{ agent, id string }

type memStores struct {
	mu       sync.Mutex
	sessions map[memSessionKey][]dialog.Message
	idem     map[memIdemKey]ClaimResult
	usage    []UsageRecord
}

func newMemStores() *memStores {
	return &memStores{
		sessions: map[memSessionKey][]dialog.Message{},
		idem:     map[memIdemKey]ClaimResult{},
	}
}

func (m *memStores) GetSession(_ context.Context, agent, branch, id string) ([]dialog.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]dialog.Message(nil), m.sessions[memSessionKey{agent, branch, id}]...), nil
}

func (m *memStores) SaveSession(_ context.Context, agent, branch, id string, msgs []dialog.Message, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[memSessionKey{agent, branch, id}] = append([]dialog.Message(nil), msgs...)
	return nil
}

func (m *memStores) DeleteSession(_ context.Context, agent, branch, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, memSessionKey{agent, branch, id})
	return nil
}

func (m *memStores) Claim(_ context.Context, agent, id string, _ time.Time) (ClaimResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memIdemKey{agent, id}
	if cur, ok := m.idem[k]; ok {
		return cur, nil
	}
	m.idem[k] = ClaimResult{State: IdempotencyInFlight}
	return ClaimResult{State: IdempotencyClaimed}, nil
}

func (m *memStores) Complete(_ context.Context, agent, id string, raw json.RawMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.idem[memIdemKey{agent, id}] = ClaimResult{State: IdempotencyDone, Response: raw}
	return nil
}

func (m *memStores) Release(_ context.Context, agent, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, memSessionKey{})
	delete(m.idem, memIdemKey{agent, id})
	return nil
}

func (m *memStores) RecordUsage(_ context.Context, rec UsageRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.usage = append(m.usage, rec)
	return nil
}

func (m *memStores) QueryUsage(_ context.Context, agent string, _ time.Time) (UsageReport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rep UsageReport
	var totalLatency int64
	for _, r := range m.usage {
		if r.Agent != agent {
			continue
		}
		rep.Turns++
		rep.InputTokens += r.InputTokens
		rep.OutputTokens += r.OutputTokens
		rep.CacheReadTokens += r.CacheReadTokens
		totalLatency += r.LatencyMS
	}
	if rep.Turns > 0 {
		rep.AverageLatencyMS = totalLatency / rep.Turns
	}
	return rep, nil
}

type fakeEngine struct {
	fn func(ctx context.Context, req engine.Request) (engine.Reply, error)
}

func (f fakeEngine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	return f.fn(ctx, req)
}

func (f fakeEngine) Close() error { return nil }

func newTestService(t *testing.T, engs map[string]map[string]engine.Engine) (*Service, *memStores) {
	t.Helper()
	stores := newMemStores()
	cfgs := map[string]AgentConfig{
		"demo": {
			Name:     "demo",
			Model:    "default-model",
			Tools:    []string{"do"},
			Branches: map[string]BranchConfig{"alt": {Model: "alt-model"}},
		},
	}
	svc, err := New(Dependencies{
		Configs:     cfgs,
		Engines:     engs,
		Sessions:    stores,
		Idempotency: stores,
		Usage:       stores,
		Now:         func() time.Time { return time.Unix(1700000000, 0) },
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return svc, stores
}

func TestTurnSessionToolsBranchAndIdempotency(t *testing.T) {
	t.Parallel()
	var calls int
	engDefault := fakeEngine{fn: func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		calls++
		if req.Tools != nil {
			res, err := req.Tools.Call(ctx, "do", json.RawMessage(`{"x":1}`))
			if err != nil || res.IsError {
				t.Fatalf("tool call failed: res=%+v err=%v", res, err)
			}
		}
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "hello"),
			Usage:   dialog.Usage{InputTokens: 10, OutputTokens: 5},
		}, nil
	}}
	engAlt := fakeEngine{fn: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		if len(req.Messages) != 1 {
			t.Fatalf("alt branch leaked default session: len=%d", len(req.Messages))
		}
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "alt"),
			Usage:   dialog.Usage{InputTokens: 4, OutputTokens: 2},
		}, nil
	}}
	svc, _ := newTestService(t, map[string]map[string]engine.Engine{
		"demo": {"": engDefault, "alt": engAlt},
	})

	resp, err := svc.Turn(context.Background(), "demo", TurnRequest{
		RequestID:  "req-1",
		SessionID:  "s1",
		System:     "sys",
		Messages:   []Message{{Role: "user", Content: "hi"}},
		Tools:      []ToolSpec{{Name: "do", Parameters: json.RawMessage(`{"type":"object"}`)}},
		DeadlineMS: 5000,
	})
	if err != nil {
		t.Fatalf("Turn() error = %v", err)
	}
	if resp.Text != "hello" || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "do" {
		t.Fatalf("unexpected TurnResponse: %+v", resp)
	}

	// Idempotent replay should not invoke engine again.
	replay, err := svc.Turn(context.Background(), "demo", TurnRequest{
		RequestID:  "req-1",
		SessionID:  "s1",
		System:     "sys",
		Messages:   []Message{{Role: "user", Content: "hi"}},
		DeadlineMS: 5000,
	})
	if err != nil || replay.Text != "hello" || calls != 1 {
		t.Fatalf("idempotency failed: calls=%d replay=%+v err=%v", calls, replay, err)
	}

	// Alt branch uses separate session state and model.
	altResp, err := svc.Turn(context.Background(), "demo", TurnRequest{
		RequestID:  "req-2",
		SessionID:  "s1",
		Branch:     "alt",
		System:     "sys",
		Messages:   []Message{{Role: "user", Content: "hi alt"}},
		DeadlineMS: 5000,
	})
	if err != nil || altResp.Text != "alt" || altResp.Usage.Model != "alt-model" {
		t.Fatalf("alt branch failed: resp=%+v err=%v", altResp, err)
	}

	rep, err := svc.Usage(context.Background(), "demo", 1)
	if err != nil || rep.Turns != 2 || rep.InputTokens != 14 {
		t.Fatalf("Usage() = %+v, err=%v", rep, err)
	}
}

func TestTurnValidationAndErrors(t *testing.T) {
	t.Parallel()
	eng := fakeEngine{fn: func(_ context.Context, _ engine.Request) (engine.Reply, error) {
		return engine.Reply{}, context.DeadlineExceeded
	}}
	svc, stores := newTestService(t, map[string]map[string]engine.Engine{
		"demo": {"": eng},
	})

	cases := []struct {
		name string
		req  TurnRequest
		want int
	}{
		{"missing_request_id", TurnRequest{DeadlineMS: 100, Messages: []Message{{Role: "user", Content: "a"}}}, 400},
		{"bad_branch", TurnRequest{RequestID: "r1", Branch: "nope", DeadlineMS: 100, Messages: []Message{{Role: "user", Content: "a"}}}, 400},
		{"disallowed_tool", TurnRequest{RequestID: "r2", DeadlineMS: 100, Messages: []Message{{Role: "user", Content: "a"}}, Tools: []ToolSpec{{Name: "exec"}}}, 403},
		{"deadline", TurnRequest{RequestID: "r3", DeadlineMS: 100, Messages: []Message{{Role: "user", Content: "a"}}}, 504},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := svc.Turn(context.Background(), "demo", tc.req)
			var pe *Error
			if !errors.As(err, &pe) || pe.Status != tc.want {
				t.Fatalf("got err=%v, want status %d", err, tc.want)
			}
		})
	}

	// Deadline failure must release idempotency claim.
	if _, ok := stores.idem[memIdemKey{"demo", "r3"}]; ok {
		t.Fatalf("failed turn remained in idempotency store")
	}
}

func TestBatchAndSessionDelete(t *testing.T) {
	t.Parallel()
	eng := fakeEngine{fn: func(_ context.Context, req engine.Request) (engine.Reply, error) {
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, req.Messages[len(req.Messages)-1].Text())}, nil
	}}
	svc, _ := newTestService(t, map[string]map[string]engine.Engine{
		"demo": {"": eng},
	})

	batch, err := svc.Batch(context.Background(), "demo", BatchRequest{
		RequestID: "b1",
		Turns: []TurnRequest{
			{RequestID: "t1", DeadlineMS: 1000, Messages: []Message{{Role: "user", Content: "one"}}},
			{RequestID: "t2", Branch: "missing", DeadlineMS: 1000, Messages: []Message{{Role: "user", Content: "two"}}},
		},
	})
	if err != nil {
		t.Fatalf("Batch() error = %v", err)
	}
	if len(batch.Results) != 2 || batch.Results[0].Status != 200 || batch.Results[0].Text != "one" || batch.Results[1].Status != 400 {
		t.Fatalf("unexpected batch results: %+v", batch.Results)
	}

	if err := svc.DeleteSession(context.Background(), "demo", "", "s1"); err != nil {
		t.Fatalf("DeleteSession() error = %v", err)
	}
	h, err := svc.Health("demo")
	if err != nil || h.Agent != "demo" || len(h.Branches) != 1 {
		t.Fatalf("Health() = %+v, err=%v", h, err)
	}
}

func TestEdgeCasesAndValidation(t *testing.T) {
	t.Parallel()
	if _, err := New(Dependencies{}); err == nil {
		t.Fatal("expected error for empty Dependencies")
	}
	if _, err := New(Dependencies{Configs: map[string]AgentConfig{"a": {}}}); err == nil {
		t.Fatal("expected error for missing stores")
	}

	eng := fakeEngine{fn: func(_ context.Context, _ engine.Request) (engine.Reply, error) {
		return engine.Reply{}, errors.New("boom")
	}}
	svc, stores := newTestService(t, map[string]map[string]engine.Engine{
		"demo": {"": eng},
	})
	if hz := svc.Healthz(); hz.Status != "ok" || hz.Agents != 1 {
		t.Fatalf("Healthz() = %+v", hz)
	}
	if _, err := svc.Health("unknown"); err == nil {
		t.Fatal("expected error for unknown agent")
	}
	if err := svc.DeleteSession(context.Background(), "unknown", "", "s1"); err == nil {
		t.Fatal("expected error for unknown agent")
	}
	if err := svc.DeleteSession(context.Background(), "demo", "", ""); err == nil {
		t.Fatal("expected error for empty session_id")
	}
	if _, err := svc.Usage(context.Background(), "demo", 0); err == nil {
		t.Fatal("expected error for 0 hours")
	}
	if _, err := svc.Batch(context.Background(), "demo", BatchRequest{}); err == nil {
		t.Fatal("expected error for empty batch request_id")
	}
	if _, err := svc.Batch(context.Background(), "demo", BatchRequest{RequestID: "b"}); err == nil {
		t.Fatal("expected error for empty turns")
	}

	// Engine failure maps to 503 and releases idempotency.
	_, err := svc.Turn(context.Background(), "demo", TurnRequest{
		RequestID: "fail-1", DeadlineMS: 1000, Messages: []Message{{Role: "user", Content: "hi"}},
	})
	var pe *Error
	if !errors.As(err, &pe) || pe.Status != 503 || pe.Error() == "" {
		t.Fatalf("got err=%v, want 503", err)
	}

	// In-flight conflict maps to 409.
	stores.mu.Lock()
	stores.idem[memIdemKey{"demo", "inflight-1"}] = ClaimResult{State: IdempotencyInFlight}
	stores.mu.Unlock()
	_, err = svc.Turn(context.Background(), "demo", TurnRequest{
		RequestID: "inflight-1", DeadlineMS: 1000, Messages: []Message{{Role: "user", Content: "hi"}},
	})
	if !errors.As(err, &pe) || pe.Status != 409 {
		t.Fatalf("got err=%v, want 409", err)
	}

	// Tool validation and session trimming.
	for _, spec := range []ToolSpec{{Name: ""}, {Name: "do", Parameters: json.RawMessage("{bad")}} {
		_, err = svc.Turn(context.Background(), "demo", TurnRequest{
			RequestID: "tool-bad-" + spec.Name, DeadlineMS: 1000,
			Messages: []Message{{Role: "user", Content: "hi"}},
			Tools:    []ToolSpec{spec},
		})
		if !errors.As(err, &pe) || pe.Status != 400 {
			t.Fatalf("tool spec %+v got err=%v, want 400", spec, err)
		}
	}
	many := make([]dialog.Message, maxSessionMsgs+5)
	if len(trimSession(many)) != maxSessionMsgs {
		t.Fatalf("trimSession did not cap at %d", maxSessionMsgs)
	}
}
