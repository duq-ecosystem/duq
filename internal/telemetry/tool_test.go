package telemetry_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/telemetry"
)

// Pipeline: Telemetry tool serves summary, failures, and trace modes
func TestPipelineTelemetryToolModesAndProgressiveCompaction(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 31, 5, 0, 0, 0, time.UTC)
	store := &memStore{
		readSpans: []telemetry.SpanItem{
			{TraceID: "tr1", SpanID: "s1", Name: "duq.tool.call", Status: "error", Error: strings.Repeat("ошибка", 80), Attributes: map[string]string{"gen_ai.tool.name": "bash", "detail": strings.Repeat("x", 300)}},
			{TraceID: "tr1", SpanID: "s2", Name: "duq.engine.step", Status: "ok", Attributes: map[string]string{"gen_ai.system": "native"}},
		},
		readTools: []telemetry.ToolStats{{Name: "bash", Calls: 4, Errors: 1, AvgDurationMs: 50, P95DurationMs: 120, MaxDurationMs: 150}},
		readUsage: telemetry.UsageAggregate{
			Tokens:  telemetry.TokenStats{InputTokens: 500, OutputTokens: 100, CacheReadTokens: 200, CacheCreationTokens: 50, ReasoningTokens: 25, UsageUnavailableCount: 1},
			Engines: []telemetry.EngineStats{{Engine: "native", Level: "default", Calls: 2, InputTokens: 500, OutputTokens: 100}},
			Tasks:   []telemetry.TaskStats{{Task: "turn", Calls: 2, InputTokens: 500, OutputTokens: 100, P95DurationMs: 300}},
		},
		traceSpans: []telemetry.SpanItem{
			{TraceID: "tr1", SpanID: "s1", Name: "duq.turn", Turn: 12, Status: "ok"},
			{TraceID: "tr1", SpanID: "s2", ParentSpanID: "s1", Name: "duq.tool.call", Turn: 12, Status: "error", Error: strings.Repeat("fail", 50)},
		},
		traceUsage: []telemetry.UsageItem{
			{At: now.Format(time.RFC3339), TraceID: "tr1", SpanID: "s1", Turn: 12, Task: "turn", Engine: "native", Level: "default", InputTokens: 500},
		},
	}
	col, err := telemetry.New(telemetry.Config{
		Reader:      store,
		Now:         func() time.Time { return now },
		ResultLimit: 16384,
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()
	tl, err := col.Tool()
	if err != nil {
		t.Fatalf("Tool: %v", err)
	}

	// Invalid inputs return IsError=true without failing the step.
	for _, bad := range []string{
		`{"mode":"bogus"}`,
		`{"window":"30d"}`,
		`{"mode":"trace","window":"30d","trace_id":"tr1"}`,
		`{"mode":"trace"}`,
		`{"mode":"trace","turn":-1}`,
		`{"limit":0}`,
		`{"span_limit":0}`,
	} {
		res, callErr := tl.Call(t.Context(), json.RawMessage(bad))
		if callErr != nil || !res.IsError {
			t.Fatalf("Call(%s) = (%+v, %v), want IsError=true", bad, res, callErr)
		}
	}

	// summary ignores negative turn (turn validation applies only to mode="trace") and passes errors_only.
	sumRes, err := tl.Call(t.Context(), json.RawMessage(`{"mode":"summary","window":"24h","limit":10,"span_limit":3,"errors_only":true,"turn":-1}`))
	if err != nil || sumRes.IsError {
		t.Fatalf("summary = (%+v, %v)", sumRes, err)
	}
	if store.lastQuery.Limit != 3 || !store.lastQuery.ErrorsOnly {
		t.Fatalf("summary span query = %+v, want limit=3 errors_only=true", store.lastQuery)
	}

	// Clamp limit > 200 to 200.
	if _, err := tl.Call(t.Context(), json.RawMessage(`{"mode":"failures","window":"24h","limit":999,"span_limit":2}`)); err != nil {
		t.Fatalf("failures(999): %v", err)
	}
	if store.lastQuery.Limit != 200 || !store.lastQuery.ErrorsOnly {
		t.Fatalf("failures clamped query = %+v, want limit=200 errors_only=true", store.lastQuery)
	}

	// failures with both limit and span_limit: limit governs failures list.
	failRes, err := tl.Call(t.Context(), json.RawMessage(`{"mode":"failures","window":"24h","limit":7,"span_limit":2}`))
	if err != nil || failRes.IsError {
		t.Fatalf("failures = (%+v, %v)", failRes, err)
	}
	if store.lastQuery.Limit != 7 || !store.lastQuery.ErrorsOnly {
		t.Fatalf("failures query = %+v, want limit=7 errors_only=true", store.lastQuery)
	}

	// trace hit by trace_id and by turn with valid window.
	trRes, err := tl.Call(t.Context(), json.RawMessage(`{"mode":"trace","trace_id":"tr1","limit":1}`))
	if err != nil || trRes.IsError {
		t.Fatalf("trace hit = (%+v, %v)", trRes, err)
	}
	var tr telemetry.TraceResult
	if err := json.Unmarshal([]byte(trRes.Content), &tr); err != nil || !tr.Found || len(tr.Spans) != 1 || !tr.Truncated || tr.OmittedCounts == nil || tr.OmittedCounts.Spans != 1 {
		t.Fatalf("trace hit parsed = %+v (err=%v)", tr, err)
	}
	turnTrRes, err := tl.Call(t.Context(), json.RawMessage(`{"mode":"trace","window":"1h","turn":12}`))
	if err != nil || turnTrRes.IsError {
		t.Fatalf("trace by turn = (%+v, %v)", turnTrRes, err)
	}

	store.traceSpans = nil
	store.traceUsage = nil
	missRes, err := tl.Call(t.Context(), json.RawMessage(`{"mode":"trace","trace_id":"unknown"}`))
	if err != nil || missRes.IsError {
		t.Fatalf("trace miss = (%+v, %v)", missRes, err)
	}
	var miss telemetry.TraceResult
	if err := json.Unmarshal([]byte(missRes.Content), &miss); err != nil || miss.Found || miss.Spans == nil || miss.Usage == nil || len(miss.Spans) != 0 || len(miss.Usage) != 0 {
		t.Fatalf("trace miss parsed = %+v (err=%v)", miss, err)
	}

	// readErr propagates from Snapshot, Failures, and Trace.
	store.mu.Lock()
	store.readErr = errors.New("reader boom")
	store.mu.Unlock()
	for _, raw := range []string{`{"mode":"summary"}`, `{"mode":"failures"}`, `{"mode":"trace","trace_id":"tr1"}`} {
		if _, callErr := tl.Call(t.Context(), json.RawMessage(raw)); callErr == nil {
			t.Fatalf("Call(%s) expected readErr propagation", raw)
		}
	}
}

func TestTelemetryToolIntermediateCompactionAndFloors(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 31, 5, 0, 0, 0, time.UTC)
	store := &memStore{
		readSpans: []telemetry.SpanItem{
			{TraceID: "tr1", SpanID: "s1", Name: "duq.tool.call", Status: "error", Error: strings.Repeat("ошибка", 80), Attributes: map[string]string{"k": strings.Repeat("v", 300)}},
			{TraceID: "tr1", SpanID: "s2", Name: "duq.tool.call", Status: "error", Error: strings.Repeat("fail", 40)},
		},
		readTools:  []telemetry.ToolStats{{Name: "bash", Calls: 4, Errors: 1}},
		readUsage:  telemetry.UsageAggregate{Tokens: telemetry.TokenStats{InputTokens: 100}, Engines: []telemetry.EngineStats{{Engine: "native", Level: "default", Calls: 1}}, Tasks: []telemetry.TaskStats{{Task: "turn", Calls: 1}}},
		traceSpans: []telemetry.SpanItem{{TraceID: "tr1", SpanID: "s1", Name: "duq.turn", Status: "ok", Error: strings.Repeat("e", 200), Attributes: map[string]string{"a": strings.Repeat("b", 200)}}},
		traceUsage: []telemetry.UsageItem{{At: now.Format(time.RFC3339), Task: "turn", Engine: "native", Level: "default", Error: strings.Repeat("u", 200)}},
	}

	// Medium ResultLimit forces string compaction + tail shrinking with omitted_counts while preserving valid JSON.
	medCol, err := telemetry.New(telemetry.Config{
		Reader:      store,
		Now:         func() time.Time { return now },
		ResultLimit: 560,
	})
	if err != nil {
		t.Fatalf("medCol: %v", err)
	}
	defer func() {
		if shutErr := medCol.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()
	medTool, err := medCol.Tool()
	if err != nil {
		t.Fatalf("Tool: %v", err)
	}
	for _, tc := range []struct {
		raw  string
		want func(map[string]any) bool
	}{
		{`{"mode":"summary"}`, func(m map[string]any) bool {
			omitted, ok := m["omitted_counts"].(map[string]any)
			if m["truncated"] != true || !ok {
				return false
			}
			spans, okSpans := m["spans"].([]any)
			omittedSpans, okOmitted := omitted["spans"].(float64)
			return okOmitted && (len(spans) == 0 || okSpans) && len(spans)+int(omittedSpans) == len(store.readSpans)
		}},
		{`{"mode":"failures"}`, func(m map[string]any) bool { return m["truncated"] == true }},
		{`{"mode":"trace","trace_id":"tr1"}`, func(m map[string]any) bool { return m["truncated"] == true }},
	} {
		res, callErr := medTool.Call(t.Context(), json.RawMessage(tc.raw))
		if callErr != nil || res.IsError || len(res.Content) > 560 || !utf8.ValidString(res.Content) {
			t.Fatalf("medTool(%s) = (len=%d, err=%v, raw=%q)", tc.raw, len(res.Content), callErr, res.Content)
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(res.Content), &parsed); err != nil || !tc.want(parsed) {
			t.Fatalf("medTool(%s) parsed = %+v (err=%v)", tc.raw, parsed, err)
		}
	}

	// Tiny ResultLimit values strictly respect len(out) <= ResultLimit.
	for _, tc := range []struct {
		limit int
		want  string
	}{
		{18, `{"truncated":true}`},
		{10, `{}`},
		{5, `{}`},
		{2, `{}`},
		{1, ` `},
	} {
		col, err := telemetry.New(telemetry.Config{
			Reader:      store,
			Now:         func() time.Time { return now },
			ResultLimit: tc.limit,
		})
		if err != nil {
			t.Fatalf("New(%d): %v", tc.limit, err)
		}
		tl, err := col.Tool()
		if err != nil {
			t.Fatalf("Tool(%d): %v", tc.limit, err)
		}
		for _, raw := range []string{`{"mode":"summary"}`, `{"mode":"failures"}`, `{"mode":"trace","trace_id":"tr1"}`} {
			res, callErr := tl.Call(t.Context(), json.RawMessage(raw))
			if callErr != nil || res.IsError || res.Content != tc.want || len(res.Content) > tc.limit {
				t.Fatalf("limit=%d Call(%s) = %q (len=%d, err=%v), want %q", tc.limit, raw, res.Content, len(res.Content), callErr, tc.want)
			}
		}
		if err := col.Shutdown(t.Context()); err != nil {
			t.Fatalf("Shutdown(%d): %v", tc.limit, err)
		}
	}
}

func TestSnapshotReaderJournalFallbackAndMergePersistentTools(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 31, 5, 0, 0, 0, time.UTC)
	store := &memStore{
		readTools: []telemetry.ToolStats{
			{Name: "bash", Calls: 5, Errors: 2, AvgDurationMs: 40, P95DurationMs: 90, MaxDurationMs: 100},
		},
	}
	recs := stubRecords{
		turns: []journal.Turn{{Events: []journal.Recorded{{Event: journal.Event{Seq: 1}, At: now}}}},
	}
	col, err := telemetry.New(telemetry.Config{
		Records: recs,
		Reader:  store,
		Now:     func() time.Time { return now },
		Inspect: func(jt journal.Turn) telemetry.TurnRecord {
			return telemetry.TurnRecord{
				Turn:            jt.Events[0].Seq,
				At:              now,
				Kind:            "message",
				Outcome:         "answered",
				Engine:          "native",
				Level:           "default",
				InputTokens:     333,
				OutputTokens:    44,
				CacheReadTokens: 111,
				Tools: []telemetry.TurnToolCall{
					{Name: "bash"},
					{Name: "journal_only_tool"},
				},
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
	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "24h"})
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	// Empty telemetry_usage falls back to journal tokens and engines.
	if snap.Tokens.InputTokens != 333 || len(snap.Engines) != 1 || snap.Engines[0].Engine != "native" {
		t.Fatalf("expected journal usage fallback, got tokens=%+v engines=%+v", snap.Tokens, snap.Engines)
	}
	// mergePersistentTools keeps journal_only_tool and overrides bash with Postgres percentiles.
	if len(snap.Tools) != 2 || snap.Tools[0].Name != "bash" || snap.Tools[0].P95DurationMs != 90 || snap.Tools[1].Name != "journal_only_tool" {
		t.Fatalf("merged tools = %+v", snap.Tools)
	}
}
