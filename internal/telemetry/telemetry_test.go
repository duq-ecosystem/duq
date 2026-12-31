package telemetry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/telemetry"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type fakeEngine func(context.Context, engine.Request) (engine.Reply, error)

func (f fakeEngine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	return f(ctx, req)
}
func (f fakeEngine) Close() error { return nil }

type fakeSource struct {
	list   []tools.Tool
	groups []tools.Group
}

func (s fakeSource) List(context.Context) ([]tools.Tool, error)    { return s.list, nil }
func (s fakeSource) Groups(context.Context) ([]tools.Group, error) { return s.groups, nil }

type fakeSpeech struct{}

func (fakeSpeech) Transcribe(context.Context, []byte, string) (string, error) { return "hello", nil }
func (fakeSpeech) Synthesize(context.Context, string, string) ([]byte, error) {
	return []byte("ogg"), nil
}
func (fakeSpeech) Converse(context.Context, string, string) (bool, error) { return true, nil }
func (fakeSpeech) Call(context.Context, string, string, string, time.Duration) (speech.CallResult, error) {
	return speech.CallResult{Outcome: speech.CallAccepted, Node: "kitchen"}, nil
}
func (fakeSpeech) ExtractVoiceprint(context.Context, []byte, string, string) ([]float32, uint32, error) {
	return []float32{1}, 1000, nil
}
func (fakeSpeech) SetOwnerVoiceprint(context.Context, []float32, float32) (bool, error) {
	return true, nil
}

type stubRecords struct {
	turns []journal.Turn
	err   error
}

func (r stubRecords) Turns(_ context.Context, q journal.Query) ([]journal.Turn, error) {
	if r.err != nil {
		return nil, r.err
	}
	var out []journal.Turn
	for _, t := range r.turns {
		if q.Turn > 0 {
			if len(t.Events) > 0 && t.Events[0].Seq == q.Turn {
				return []journal.Turn{t}, nil
			}
			continue
		}
		if q.Before > 0 && len(t.Events) > 0 && t.Events[0].Seq >= q.Before {
			continue
		}
		out = append(out, t)
		if q.Limit > 0 && len(out) == q.Limit {
			break
		}
	}
	return out, nil
}

// Pipeline: Engine step and child tool calls record correlated OpenTelemetry spans and log trace IDs
func TestPipelineEngineStepAndChildToolCallsCorrelateSpansAndLogs(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 2, 0, 0, 0, time.UTC)
	col, err := telemetry.New(telemetry.Config{Now: func() time.Time {
		now = now.Add(25 * time.Millisecond)
		return now
	}})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	var logBuf bytes.Buffer
	log := slog.New(telemetry.WrapSlogHandler(slog.NewJSONHandler(&logBuf, nil))).With("component", "test")

	src := col.WrapSource(fakeSource{
		list: []tools.Tool{{
			Name: "srv_ping",
			Call: func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
				log.InfoContext(ctx, "inside tool")
				return tools.Result{Content: "pong"}, nil
			},
		}},
	})
	listed, err := src.List(t.Context())
	if err != nil || len(listed) != 1 {
		t.Fatalf("List = (%d, %v)", len(listed), err)
	}

	eng := col.WrapEngine("native", "gemini-3", "default", fakeEngine(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		if _, callErr := listed[0].Call(ctx, json.RawMessage(`{}`)); callErr != nil {
			return engine.Reply{}, callErr
		}
		return engine.Reply{
			Message: engine.Message(false, "", "ok"),
			Usage:   dialog.Usage{InputTokens: 120, OutputTokens: 30, CacheReadInputTokens: 40},
		}, nil
	}))

	if _, err := eng.Step(t.Context(), engine.Request{}); err != nil {
		t.Fatalf("Step: %v", err)
	}
	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h"})
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Spans) != 2 {
		t.Fatalf("len(Spans) = %d, want 2: %+v", len(snap.Spans), snap.Spans)
	}
	stepSpan := snap.Spans[0]
	toolSpan := snap.Spans[1]
	if stepSpan.Name != "duq.engine.step" || toolSpan.Name != "duq.tool.call" {
		t.Fatalf("spans = %+v", snap.Spans)
	}
	if stepSpan.TraceID == "" || stepSpan.TraceID != toolSpan.TraceID || toolSpan.ParentSpanID != stepSpan.SpanID {
		t.Fatalf("correlation mismatch: step=%+v tool=%+v", stepSpan, toolSpan)
	}

	var logged map[string]any
	if err := json.Unmarshal(logBuf.Bytes(), &logged); err != nil {
		t.Fatalf("log json: %v (%s)", err, logBuf.String())
	}
	if logged["trace_id"] != toolSpan.TraceID || logged["span_id"] != toolSpan.SpanID {
		t.Fatalf("logged = %+v, want trace_id=%s span_id=%s", logged, toolSpan.TraceID, toolSpan.SpanID)
	}
	if len(snap.Tools) != 1 || snap.Tools[0].Name != "srv_ping" || snap.Tools[0].Calls != 1 || snap.Tools[0].AvgDurationMs != 25 {
		t.Fatalf("snap.Tools = %+v", snap.Tools)
	}
	if len(snap.Engines) != 1 || snap.Engines[0].Engine != "native" || snap.Engines[0].Calls != 1 {
		t.Fatalf("snap.Engines = %+v", snap.Engines)
	}
}

// Pipeline: Stopped context cancellation is not recorded as an operational telemetry error
func TestPipelineStoppedContextIsNotOperationalError(t *testing.T) {
	t.Parallel()
	col, err := telemetry.New(telemetry.Config{})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()

	eng := col.WrapEngine("claude", "sonnet", "default", fakeEngine(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		return engine.Reply{}, ctx.Err()
	}))
	if _, err := eng.Step(canceledCtx, engine.Request{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Step err = %v, want context.Canceled", err)
	}
	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "24h"})
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Spans) != 1 || snap.Spans[0].Status != "ok" || snap.Spans[0].Attributes["duq.canceled"] != "true" {
		t.Fatalf("span = %+v", snap.Spans)
	}
	if len(snap.Engines) != 1 || snap.Engines[0].Errors != 0 {
		t.Fatalf("engines = %+v, want 0 errors", snap.Engines)
	}
}

// Pipeline: Span ring buffer retains the newest bounded spans in reverse chronological order
func TestPipelineSpanRingBufferBoundedReverseChronological(t *testing.T) {
	t.Parallel()
	col, err := telemetry.New(telemetry.Config{SpanCapacity: 3})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	for i := range 5 {
		kind := "cron"
		var fireErr error
		if i == 3 {
			kind = "event"
			fireErr = errors.New("trigger failed")
		}
		_, done := col.RecordTriggerFire(t.Context(), kind, string(rune('a'+i)), "trig")
		done(fireErr)
	}

	snap, err := col.Snapshot(t.Context(), telemetry.Query{SpanLimit: 10})
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Spans) != 3 {
		t.Fatalf("len(Spans) = %d, want 3", len(snap.Spans))
	}
	gotIDs := []string{snap.Spans[0].Attributes["duq.trigger.id"], snap.Spans[1].Attributes["duq.trigger.id"], snap.Spans[2].Attributes["duq.trigger.id"]}
	if gotIDs[0] != "e" || gotIDs[1] != "d" || gotIDs[2] != "c" {
		t.Fatalf("reverse order IDs = %v, want [e d c]", gotIDs)
	}

	errSnap, err := col.Snapshot(t.Context(), telemetry.Query{ErrorsOnly: true})
	if err != nil {
		t.Fatalf("Snapshot(ErrorsOnly): %v", err)
	}
	if len(errSnap.Spans) != 1 || errSnap.Spans[0].Status != "error" || errSnap.Spans[0].Error != "trigger failed" {
		t.Fatalf("errSnap.Spans = %+v", errSnap.Spans)
	}
}

// Pipeline: Telemetry snapshot aggregates durable turn usage, latencies, tool counts, and categorized failures within window
func TestPipelineTelemetrySnapshotAggregatesDurableTurns(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	recs := stubRecords{
		turns: []journal.Turn{
			{Events: []journal.Recorded{{Event: journal.Event{Seq: 5}, At: now.Add(-10 * time.Minute)}}},
			{Events: []journal.Recorded{{Event: journal.Event{Seq: 4}, At: now.Add(-2 * time.Hour)}}},
			{Events: []journal.Recorded{{Event: journal.Event{Seq: 3}, At: now.Add(-3 * time.Hour)}}},
			{Events: []journal.Recorded{{Event: journal.Event{Seq: 1}, At: now.Add(-30 * time.Hour)}}},
		},
	}
	inspect := func(t journal.Turn) telemetry.TurnRecord {
		switch t.Events[0].Seq {
		case 5:
			return telemetry.TurnRecord{
				Turn: 5, At: now.Add(-10 * time.Minute), Duration: 100 * time.Millisecond,
				Kind: "message", Outcome: "answered", Engine: "native", Level: "default",
				InputTokens: 200, OutputTokens: 50, CacheReadTokens: 80, Compactions: 1,
				Tools: []telemetry.TurnToolCall{{Name: "journal"}},
			}
		case 4:
			return telemetry.TurnRecord{
				Turn: 4, At: now.Add(-2 * time.Hour), Duration: 300 * time.Millisecond,
				Kind: "trigger", Outcome: "silent", Engine: "native", Level: "default",
				InputTokens: 100, OutputTokens: 10,
			}
		case 3:
			return telemetry.TurnRecord{
				Turn: 3, At: now.Add(-3 * time.Hour), Duration: 900 * time.Millisecond,
				Kind: "message", Outcome: "failed", Engine: "claude", Level: "default",
				Tools:    []telemetry.TurnToolCall{{Name: "srv_x", IsError: true}},
				Failures: []telemetry.TurnFailure{{Category: "engine", Message: "down"}},
			}
		default:
			return telemetry.TurnRecord{
				Turn: 1, At: now.Add(-30 * time.Hour), Duration: 5 * time.Second,
				Kind: "message", Outcome: "answered", Engine: "native", Level: "default",
				InputTokens: 9999,
			}
		}
	}

	col, err := telemetry.New(telemetry.Config{
		Records: recs,
		Inspect: inspect,
		Now:     func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "24h"})
	if err != nil {
		t.Fatalf("Snapshot(24h): %v", err)
	}
	if snap.Turns.Total != 3 || snap.Turns.Answered != 1 || snap.Turns.Silent != 1 || snap.Turns.Failed != 1 || snap.Turns.Compactions != 1 {
		t.Fatalf("Turns = %+v", snap.Turns)
	}
	if snap.Turns.AvgDurationMs != 433 || snap.Turns.P95DurationMs != 900 || snap.Turns.MaxDurationMs != 900 {
		t.Fatalf("Turn durations = %+v", snap.Turns)
	}
	if snap.Tokens.InputTokens != 300 || snap.Tokens.OutputTokens != 60 || snap.Tokens.CacheReadTokens != 80 {
		t.Fatalf("Tokens = %+v", snap.Tokens)
	}
	if len(snap.Engines) != 2 || len(snap.Tools) != 2 || len(snap.Failures) != 1 || snap.Failures[0].Category != "engine" {
		t.Fatalf("Engines/Tools/Failures = %+v / %+v / %+v", snap.Engines, snap.Tools, snap.Failures)
	}
}

// Pipeline: Telemetry tool validates arguments and bounds UTF-8 output
func TestPipelineTelemetryToolValidatesAndBoundsUTF8(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	recs := stubRecords{
		turns: []journal.Turn{{Events: []journal.Recorded{{Event: journal.Event{Seq: 1}, At: now}}}},
	}
	col, err := telemetry.New(telemetry.Config{
		Records:     recs,
		ResultLimit: 140,
		Now:         func() time.Time { return now },
		Inspect: func(t journal.Turn) telemetry.TurnRecord {
			return telemetry.TurnRecord{
				Turn:     t.Events[0].Seq,
				At:       now,
				Kind:     "message",
				Outcome:  "failed",
				Failures: []telemetry.TurnFailure{{Category: "tool", Message: strings.Repeat("Привет", 20)}},
			}
		},
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	tl, err := col.Tool()
	if err != nil {
		t.Fatalf("Tool: %v", err)
	}
	if tl.Consequences {
		t.Fatal("telemetry tool must be read-only (Consequences=false)")
	}

	for _, bad := range []string{`{"window":"30d"}`, `{"span_limit":0}`, `{"extra":1}`} {
		res, callErr := tl.Call(t.Context(), json.RawMessage(bad))
		if callErr != nil || !res.IsError {
			t.Fatalf("Call(%s) = (%+v, %v), want error result with nil err", bad, res, callErr)
		}
	}

	res, err := tl.Call(t.Context(), json.RawMessage(`{"window":"24h"}`))
	if err != nil || res.IsError {
		t.Fatalf("Call(24h) = (%+v, %v)", res, err)
	}
	if !utf8.ValidString(res.Content) || len(res.Content) > 140 {
		t.Fatalf("bounded content invalid or oversized (len=%d): %q", len(res.Content), res.Content)
	}
	var compacted map[string]any
	if err := json.Unmarshal([]byte(res.Content), &compacted); err != nil {
		t.Fatalf("bounded content is not valid JSON: %v (%q)", err, res.Content)
	}
	if compacted["truncated"] != true {
		t.Fatalf("expected truncated=true in compacted JSON, got %q", res.Content)
	}
}

func TestWrappersSpeechHTTPAndParseWindow(t *testing.T) {
	t.Parallel()
	col, err := telemetry.New(telemetry.Config{})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	sp := col.WrapSpeech(fakeSpeech{})
	if txt, err := sp.Transcribe(t.Context(), []byte("a"), "audio/ogg"); err != nil || txt != "hello" {
		t.Fatalf("Transcribe = (%q, %v)", txt, err)
	}
	if _, err := sp.Synthesize(t.Context(), "hi", "ogg_opus"); err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if ok, err := sp.Converse(t.Context(), "kitchen", "hi"); err != nil || !ok {
		t.Fatalf("Converse = (%v, %v)", ok, err)
	}
	if emb, dur, err := sp.ExtractVoiceprint(t.Context(), []byte("a"), "audio/ogg", "phone"); err != nil || len(emb) != 1 || dur != 1000 {
		t.Fatalf("ExtractVoiceprint = (%v, %d, %v)", emb, dur, err)
	}
	if active, err := sp.SetOwnerVoiceprint(t.Context(), []float32{1}, 0.42); err != nil || !active {
		t.Fatalf("SetOwnerVoiceprint = (%v, %v)", active, err)
	}

	h := col.WrapHTTP(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/duq.client.v1.ClientService/GetStatus", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("HTTP code = %d", rec.Code)
	}

	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "7d"})
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Spans) != 6 || snap.Spans[0].Name != "duq.client.rpc" || snap.Spans[0].Status != "error" {
		t.Fatalf("Spans = %+v", snap.Spans)
	}
}

func TestTelemetryEdgeCasesAndBoundaries(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 4, 0, 0, 0, time.UTC)
	col, err := telemetry.New(telemetry.Config{
		SpanCapacity: 5,
		ResultLimit:  260,
		Now:          func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	// Nil wrappers return nil/inner cleanly.
	if col.WrapEngine("native", "m", "default", nil) != nil {
		t.Fatal("WrapEngine(nil) != nil")
	}
	if col.WrapSource(nil) != nil {
		t.Fatal("WrapSource(nil) != nil")
	}
	if col.WrapSpeech(nil) != nil {
		t.Fatal("WrapSpeech(nil) != nil")
	}
	if col.WrapHTTP(nil) != nil {
		t.Fatal("WrapHTTP(nil) != nil")
	}

	// Operational engine error records error status and error count.
	errEng := col.WrapEngine("native", "m", "default", fakeEngine(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{}, errors.New("provider failed")
	}))
	if _, err := errEng.Step(t.Context(), engine.Request{}); err == nil {
		t.Fatal("expected engine error")
	}

	// WrapSource.Groups covers Held tools, Read tools, Read error, and core tool error/IsError/cancel.
	src := col.WrapSource(fakeSource{
		groups: []tools.Group{
			{
				Name: "held",
				Held: []tools.Tool{{
					Name: "held_ok",
					Call: func(context.Context, json.RawMessage) (tools.Result, error) {
						return tools.Result{Content: "held"}, nil
					},
				}},
			},
			{
				Name: "dyn",
				Read: func(context.Context) ([]tools.Tool, string, error) {
					return []tools.Tool{
						{
							Name: "corefail",
							Call: func(context.Context, json.RawMessage) (tools.Result, error) {
								return tools.Result{Content: "tool err", IsError: true}, nil
							},
						},
						{
							Name: "corecrash",
							Call: func(context.Context, json.RawMessage) (tools.Result, error) {
								return tools.Result{}, errors.New("core boom")
							},
						},
					}, "", nil
				},
			},
			{
				Name: "refused",
				Read: func(context.Context) ([]tools.Tool, string, error) {
					return nil, "offline", nil
				},
			},
		},
	})
	groups, err := src.Groups(t.Context())
	if err != nil || len(groups) != 3 {
		t.Fatalf("Groups = (%d, %v)", len(groups), err)
	}
	if res, err := groups[0].Held[0].Call(t.Context(), json.RawMessage(`{}`)); err != nil || res.Content != "held" {
		t.Fatalf("held tool = (%+v, %v)", res, err)
	}
	dynTools, _, err := groups[1].Read(t.Context())
	if err != nil || len(dynTools) != 2 {
		t.Fatalf("dyn Read = (%d, %v)", len(dynTools), err)
	}
	if res, err := dynTools[0].Call(t.Context(), json.RawMessage(`{}`)); err != nil || !res.IsError {
		t.Fatalf("corefail = (%+v, %v)", res, err)
	}
	if _, err := dynTools[1].Call(t.Context(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("expected corecrash error")
	}
	if _, refused, err := groups[2].Read(t.Context()); err != nil || refused != "offline" {
		t.Fatalf("refused Read = (%q, %v)", refused, err)
	}

	// WrapHTTP skips WatchActivity and records 200 OK for normal paths.
	httpH := col.WrapHTTP(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	httpH.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/duq.client.v1.ClientService/WatchActivity", nil))
	httpH.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/duq.client.v1.ClientService/GetStatus", nil))

	// Ring limit < count and exact ResultLimit non-truncation.
	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "24h", SpanLimit: 2})
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Spans) != 2 || snap.Spans[0].Name != "duq.client.rpc" || snap.Spans[0].Status != "ok" {
		t.Fatalf("Spans(limit=2) = %+v", snap.Spans)
	}
	tl, err := col.Tool()
	if err != nil {
		t.Fatalf("Tool: %v", err)
	}
	res, err := tl.Call(t.Context(), json.RawMessage(`{"window":"24h","span_limit":1}`))
	if err != nil || res.IsError {
		t.Fatalf("Tool.Call = (%+v, %v)", res, err)
	}

	// Multi-page foldJournal (> 100 turns) and error propagation.
	many := make([]journal.Turn, 105)
	for i := range many {
		many[i] = journal.Turn{Events: []journal.Recorded{{Event: journal.Event{Seq: int64(200 - i)}, At: now.Add(-time.Minute)}}}
	}
	multiCol, err := telemetry.New(telemetry.Config{
		Records: stubRecords{turns: many},
		Inspect: func(jt journal.Turn) telemetry.TurnRecord {
			return telemetry.TurnRecord{Turn: jt.Events[0].Seq, At: now.Add(-time.Minute), Kind: "message", Outcome: "answered"}
		},
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("multiCol: %v", err)
	}
	defer func() {
		if shutErr := multiCol.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("multiCol Shutdown: %v", shutErr)
		}
	}()
	multiSnap, err := multiCol.Snapshot(t.Context(), telemetry.Query{Window: "1h"})
	if err != nil || multiSnap.Turns.Total != 105 {
		t.Fatalf("multiSnap.Turns.Total = %d, err = %v", multiSnap.Turns.Total, err)
	}

	errCol, err := telemetry.New(telemetry.Config{
		Records: stubRecords{err: errors.New("db down")},
		Inspect: func(journal.Turn) telemetry.TurnRecord { return telemetry.TurnRecord{} },
	})
	if err != nil {
		t.Fatalf("errCol: %v", err)
	}
	defer func() {
		if shutErr := errCol.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("errCol Shutdown: %v", shutErr)
		}
	}()
	if _, err := errCol.Snapshot(t.Context(), telemetry.Query{}); err == nil {
		t.Fatal("expected Snapshot error on db down")
	}
}

func TestCrossTurnApprovalResolutionAndWindowScopedLiveStats(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 6, 0, 0, 0, time.UTC)

	// 1. Cross-turn approval lookup: turn 10 (outside 1h) holds approval.requested for node_exec,
	// turn 15 (inside 1h) holds tool.executed referencing "10-1" with an error.
	recs := stubRecords{
		turns: []journal.Turn{
			{Events: []journal.Recorded{{Event: journal.Event{Seq: 15}, At: now.Add(-10 * time.Minute)}}},
			{Events: []journal.Recorded{{Event: journal.Event{Seq: 10}, At: now.Add(-3 * time.Hour)}}},
		},
	}
	col, err := telemetry.New(telemetry.Config{
		Records: recs,
		Now:     func() time.Time { return now },
		Inspect: func(jt journal.Turn) telemetry.TurnRecord {
			if jt.Events[0].Seq == 10 {
				return telemetry.TurnRecord{
					Turn:      10,
					At:        now.Add(-3 * time.Hour),
					Kind:      "message",
					Outcome:   "answered",
					Approvals: []telemetry.ApprovalTool{{ID: "10-1", Tool: "node_exec"}},
				}
			}
			return telemetry.TurnRecord{
				Turn:     15,
				At:       now.Add(-10 * time.Minute),
				Kind:     "approval",
				Outcome:  "answered",
				Tools:    []telemetry.TurnToolCall{{Name: "approved_tool", IsError: true, ApprovalID: "10-1"}},
				Failures: []telemetry.TurnFailure{{Category: "tool", ApprovalID: "10-1", Message: "exit 1"}},
			}
		},
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	snap1h, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h"})
	if err != nil {
		t.Fatalf("Snapshot(1h): %v", err)
	}
	if len(snap1h.Tools) != 1 || snap1h.Tools[0].Name != "node_exec" || snap1h.Tools[0].Calls != 1 || snap1h.Tools[0].Errors != 1 {
		t.Fatalf("snap1h.Tools = %+v, want [node_exec calls=1 errors=1]", snap1h.Tools)
	}
	if len(snap1h.Failures) != 1 || snap1h.Failures[0].Message != "node_exec: exit 1" {
		t.Fatalf("snap1h.Failures = %+v", snap1h.Failures)
	}

	// 2. Window-scoped live stats: 2 calls at now-2h, 1 call at now-5m.
	cur := now.Add(-2 * time.Hour)
	liveCol, err := telemetry.New(telemetry.Config{Now: func() time.Time { return cur }})
	if err != nil {
		t.Fatalf("liveCol: %v", err)
	}
	defer func() {
		if shutErr := liveCol.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("liveCol Shutdown: %v", shutErr)
		}
	}()
	src := liveCol.WrapSource(fakeSource{
		list: []tools.Tool{{
			Name: "ping",
			Call: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "ok"}, nil
			},
		}},
	})
	listed, err := src.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, offset := range []time.Duration{-2 * time.Hour, -2 * time.Hour, -5 * time.Minute} {
		cur = now.Add(offset)
		if _, err := listed[0].Call(t.Context(), json.RawMessage(`{}`)); err != nil {
			t.Fatalf("Call: %v", err)
		}
	}
	cur = now

	s1h, err := liveCol.Snapshot(t.Context(), telemetry.Query{Window: "1h"})
	if err != nil || len(s1h.Tools) != 1 || s1h.Tools[0].Calls != 1 {
		t.Fatalf("1h live Tools = %+v (err=%v), want 1 call", s1h.Tools, err)
	}
	s24h, err := liveCol.Snapshot(t.Context(), telemetry.Query{Window: "24h"})
	if err != nil || len(s24h.Tools) != 1 || s24h.Tools[0].Calls != 3 {
		t.Fatalf("24h live Tools = %+v (err=%v), want 3 calls", s24h.Tools, err)
	}
}

// Pipeline: Client error reported by a paired node appears in telemetry error spans.
func TestPipelineClientErrorReportedByPairedNodeAppearsInTelemetryErrorSpans(t *testing.T) {
	t.Parallel()
	col, err := telemetry.New(telemetry.Config{})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	var nilCol *telemetry.Collector
	_ = nilCol.RecordNodeError(t.Context(), "phone", "ignored")
	_ = col.RecordNodeError(t.Context(), "phone", "   ")

	var logBuf bytes.Buffer
	log := slog.New(telemetry.WrapSlogHandler(slog.NewJSONHandler(&logBuf, nil)))
	spanCtx := col.RecordNodeError(t.Context(), "phone", "AudioRecord failed to initialize")
	log.WarnContext(spanCtx, "node client error", "node", "phone")

	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h", ErrorsOnly: true})
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Spans) != 1 {
		t.Fatalf("len(snap.Spans) = %d, want 1", len(snap.Spans))
	}
	got := snap.Spans[0]
	if got.Name != "duq.node.error" || got.Status != "error" || got.Error != "AudioRecord failed to initialize" {
		t.Fatalf("span = %+v", got)
	}
	if got.Attributes["duq.node.name"] != "phone" {
		t.Fatalf("span attributes = %+v", got.Attributes)
	}
	if !strings.Contains(logBuf.String(), got.TraceID) || !strings.Contains(logBuf.String(), got.SpanID) {
		t.Fatalf("correlated log = %q, missing trace_id=%q or span_id=%q", logBuf.String(), got.TraceID, got.SpanID)
	}
}
