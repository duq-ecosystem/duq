package integration

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/telemetry"
	telpg "github.com/duq-ecosystem/duq/internal/telemetry/postgres"
)

// Pipeline: Batch Postgres exporter persists spans and usage across restarts, tracks drops, and prunes expired rows
func TestTelemetryPostgresPersistenceAggregatesTraceAndPurge(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	store := telpg.New(pool)
	now := time.Date(2026, 12, 31, 5, 0, 0, 0, time.UTC)

	// Empty DB queries and nil/empty writes succeed cleanly.
	if err := store.WriteSpans(t.Context(), nil); err != nil {
		t.Fatalf("WriteSpans(nil): %v", err)
	}
	if err := store.WriteUsage(t.Context(), nil); err != nil {
		t.Fatalf("WriteUsage(nil): %v", err)
	}
	if emptySpans, err := store.Spans(t.Context(), telemetry.SpanQuery{Since: now.Add(-time.Hour), Limit: 0}); err != nil || len(emptySpans) != 0 {
		t.Fatalf("empty Spans(limit=0) = (%+v, %v)", emptySpans, err)
	}
	if trEmpty, usEmpty, err := store.Trace(t.Context(), "", 0); err != nil || len(trEmpty) != 0 || len(usEmpty) != 0 {
		t.Fatalf("empty Trace('', 0) = (%+v, %+v, %v)", trEmpty, usEmpty, err)
	}

	spans := []telemetry.SpanRecord{
		{
			TraceID:    "t1",
			SpanID:     "s1",
			Service:    "duq",
			Name:       "duq.turn",
			Kind:       "internal",
			Turn:       42,
			StartedAt:  now.Add(-10 * time.Minute),
			DurationMs: 500,
			Status:     "ok",
			Attributes: map[string]string{"gen_ai.operation.name": "invoke_agent"},
		},
		{
			TraceID:      "t1",
			SpanID:       "s2",
			ParentSpanID: "s1",
			Service:      "duq",
			Name:         "duq.tool.call",
			Kind:         "internal",
			Turn:         42,
			StartedAt:    now.Add(-9 * time.Minute),
			DurationMs:   100,
			Status:       "ok",
			Attributes:   map[string]string{"gen_ai.tool.name": "bash"},
			Events:       []telemetry.SpanEventRecord{{Name: "ev1", Time: now.Format(time.RFC3339Nano), Attributes: map[string]string{"k": "v"}}},
		},
		{
			TraceID:      "t1",
			SpanID:       "s3",
			ParentSpanID: "s1",
			Service:      "duq",
			Name:         "duq.tool.call",
			Kind:         "internal",
			Turn:         42,
			StartedAt:    now.Add(-8 * time.Minute),
			DurationMs:   400,
			Status:       "error",
			Error:        "exit_code=1",
			Attributes:   map[string]string{"gen_ai.tool.name": "bash", "duq.tool.exit_code": "1"},
		},
		{
			TraceID:      "t1",
			SpanID:       "s-wrap",
			ParentSpanID: "s1",
			Service:      "duq",
			Name:         "duq.tool.call",
			Kind:         "internal",
			Turn:         42,
			StartedAt:    now.Add(-7 * time.Minute),
			DurationMs:   410,
			Status:       "error",
			Error:        "delegated failure",
			Attributes:   map[string]string{"gen_ai.tool.name": "tool_call", "duq.discovery_wrapper": "true"},
		},
		{
			TraceID:    "t-old",
			SpanID:     "s-old",
			Service:    "duq",
			Name:       "duq.tool.call",
			Turn:       1,
			StartedAt:  now.Add(-20 * 24 * time.Hour),
			DurationMs: 999,
			Status:     "error",
			Error:      "old error",
			Attributes: map[string]string{"gen_ai.tool.name": "bash"},
		},
	}

	if err := store.WriteSpans(t.Context(), spans); err != nil {
		t.Fatalf("WriteSpans: %v", err)
	}
	// Idempotent conflict rewrite must succeed without duplicating or overwriting.
	dup := spans[0]
	dup.Status = "error"
	if err := store.WriteSpans(t.Context(), []telemetry.SpanRecord{dup}); err != nil {
		t.Fatalf("WriteSpans duplicate: %v", err)
	}

	usageRows := []telemetry.UsageRecord{
		{
			At:                  now.Add(-10 * time.Minute),
			TraceID:             "t1",
			SpanID:              "s1",
			Turn:                42,
			Task:                "turn",
			Engine:              "claude",
			Model:               "sonnet",
			Level:               "default",
			InputTokens:         1000,
			OutputTokens:        200,
			CacheReadTokens:     400,
			CacheCreationTokens: 100,
			ReasoningTokens:     50,
			DurationMs:          300,
			Status:              "ok",
		},
		{
			At:                  now.Add(-9 * time.Minute),
			TraceID:             "t1",
			SpanID:              "s-ui",
			Turn:                42,
			Task:                "ui_task",
			Engine:              "native",
			Model:               "gemini-3",
			Level:               "cheap",
			InputTokens:         777, // must be excluded by SQL FILTER (WHERE usage_state <> 'unavailable')
			OutputTokens:        888,
			CacheReadTokens:     111,
			CacheCreationTokens: 222,
			ReasoningTokens:     333,
			UsageState:          "unavailable",
			DurationMs:          120,
			Status:              "error",
			Error:               "timeout",
		},
		{
			At:           now.Add(-20 * 24 * time.Hour),
			TraceID:      "t-old",
			SpanID:       "u-old",
			Turn:         0, // stored as SQL NULL
			Task:         "turn",
			Engine:       "claude",
			Level:        "default",
			InputTokens:  99999,
			OutputTokens: 99999,
			DurationMs:   5000,
			Status:       "ok",
		},
	}
	if err := store.WriteUsage(t.Context(), usageRows); err != nil {
		t.Fatalf("WriteUsage: %v", err)
	}

	col, err := telemetry.New(telemetry.Config{
		Reader: store,
		Now:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "24h", SpanLimit: 10})
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Spans) != 4 || snap.Spans[0].SpanID != "s-wrap" || snap.Spans[3].SpanID != "s1" {
		t.Fatalf("Snapshot spans = %+v", snap.Spans)
	}
	if snap.Spans[3].Status != "ok" {
		t.Fatalf("duplicate conflict overwrote s1 status: %+v", snap.Spans[3])
	}
	// Unavailable row's non-zero token fields must NOT be added to totals.
	if snap.Tokens.InputTokens != 1000 || snap.Tokens.OutputTokens != 200 ||
		snap.Tokens.CacheReadTokens != 400 || snap.Tokens.CacheCreationTokens != 100 ||
		snap.Tokens.ReasoningTokens != 50 || snap.Tokens.UsageUnavailableCount != 1 {
		t.Fatalf("Tokens = %+v", snap.Tokens)
	}
	// ToolStats must exclude duq.discovery_wrapper="true" (tool_call).
	if len(snap.Tools) != 1 || snap.Tools[0].Name != "bash" || snap.Tools[0].Calls != 2 || snap.Tools[0].Errors != 1 ||
		snap.Tools[0].AvgDurationMs != 250 || snap.Tools[0].P95DurationMs != 385 || snap.Tools[0].MaxDurationMs != 400 {
		t.Fatalf("Tools = %+v", snap.Tools)
	}
	if len(snap.Tasks) != 2 || len(snap.Engines) != 2 {
		t.Fatalf("Tasks=%+v Engines=%+v", snap.Tasks, snap.Engines)
	}

	// Failures.ErrorSpans must exclude duq.discovery_wrapper="true".
	failRes, err := col.Failures(t.Context(), telemetry.FailuresQuery{Window: "24h", Limit: 10})
	if err != nil || len(failRes.ErrorSpans) != 1 || failRes.ErrorSpans[0].SpanID != "s3" {
		t.Fatalf("Failures = %+v, err=%v", failRes, err)
	}

	// Trace retains ALL spans including duq.discovery_wrapper="true".
	tr, err := col.Trace(t.Context(), "t1", 0, 20)
	if err != nil || !tr.Found || len(tr.Spans) != 4 || len(tr.Usage) != 2 {
		t.Fatalf("Trace(t1) = %+v, err=%v", tr, err)
	}
	if tr.Spans[1].SpanID != "s2" || len(tr.Spans[1].Events) != 1 || tr.Spans[1].Events[0].Attributes["k"] != "v" {
		t.Fatalf("Trace span events missing: %+v", tr.Spans[1])
	}
	trByTurn, err := col.Trace(t.Context(), "", 42, 20)
	if err != nil || !trByTurn.Found || len(trByTurn.Spans) != 4 || len(trByTurn.Usage) != 2 {
		t.Fatalf("Trace(turn=42) = %+v, err=%v", trByTurn, err)
	}

	// Verify telemetry tool returns valid JSON with found=false for unknown trace.
	tl, err := col.Tool()
	if err != nil {
		t.Fatalf("Tool: %v", err)
	}
	missRes, err := tl.Call(t.Context(), json.RawMessage(`{"mode":"trace","trace_id":"missing"}`))
	if err != nil || missRes.IsError {
		t.Fatalf("Tool(missing) = (%+v, %v)", missRes, err)
	}
	var missTrace telemetry.TraceResult
	if err := json.Unmarshal([]byte(missRes.Content), &missTrace); err != nil || missTrace.Found || len(missTrace.Spans) != 0 || len(missTrace.Usage) != 0 {
		t.Fatalf("missTrace = %+v (err=%v, raw=%s)", missTrace, err, missRes.Content)
	}

	// Purge rows older than 14 days with batchLimit <= 0 (defaults to 1000).
	deleted, err := store.PurgeBefore(t.Context(), now.Add(-14*24*time.Hour), 0)
	if err != nil || deleted != 2 {
		t.Fatalf("PurgeBefore = (%d, %v), want (2, nil)", deleted, err)
	}
	oldTrace, err := col.Trace(t.Context(), "t-old", 0, 10)
	if err != nil || oldTrace.Found {
		t.Fatalf("expected t-old purged, got %+v (err=%v)", oldTrace, err)
	}
	stillThere, err := col.Trace(t.Context(), "t1", 0, 10)
	if err != nil || !stillThere.Found || len(stillThere.Spans) != 4 {
		t.Fatalf("expected t1 retained, got %+v (err=%v)", stillThere, err)
	}
}
