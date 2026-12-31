package telemetry_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/telemetry"
	"github.com/duq-ecosystem/duq/internal/tools"
)

func TestRecordUIStepRecordsDurationStatusAndMasksSecrets(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 31, 6, 0, 0, 0, time.UTC)
	col, err := telemetry.New(telemetry.Config{
		ServiceName: "duqcore",
		Now:         func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	var nilCol *telemetry.Collector
	nilCol.RecordUIStep(t.Context(), "ignored", "a", "b", time.Second, true)

	turnCtx, finish := col.StartTurn(t.Context(), 42, "message", "telegram")
	longB64 := strings.Repeat("Ab3+Cd9/", 40)
	col.RecordUIStep(turnCtx, "browser_act", "fill Bearer sk-supersecret123456", "ok "+longB64, 250*time.Millisecond, true)
	col.RecordUIStep(turnCtx, "screen_act", "click @e2", "", -5*time.Millisecond, false)
	col.RecordUIStep(turnCtx, "host_exec", "launch", "boom Bearer sk-anothersecret98765", 15*time.Millisecond, false)
	finish(nil)

	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h", SpanLimit: 20})
	if err != nil {
		t.Fatal(err)
	}
	var turnSpan telemetry.SpanItem
	byAction := make(map[string]telemetry.SpanItem)
	for _, sp := range snap.Spans {
		if sp.Name == "duq.turn" {
			turnSpan = sp
		}
		if sp.Name == "duq.ui.step" {
			byAction[sp.Attributes["gen_ai.tool.name"]] = sp
		}
	}
	if turnSpan.SpanID == "" || len(byAction) != 3 {
		t.Fatalf("unexpected spans: turn=%+v ui=%+v", turnSpan, byAction)
	}

	okSpan := byAction["browser_act"]
	if okSpan.TraceID != turnSpan.TraceID || okSpan.ParentSpanID != turnSpan.SpanID || okSpan.Turn != 42 {
		t.Fatalf("browser_act lineage mismatch: ok=%+v turn=%+v", okSpan, turnSpan)
	}
	wantOKStart := now.Add(-250 * time.Millisecond).Format(time.RFC3339Nano)
	if okSpan.StartedAt != wantOKStart || okSpan.Attributes["gen_ai.operation.name"] != "execute_tool" || okSpan.DurationMs != 250 || okSpan.Status != "ok" {
		t.Fatalf("browser_act attrs/dur/status = %+v, want start=%s dur=250", okSpan, wantOKStart)
	}
	if strings.Contains(okSpan.Attributes["duq.ui.args"], "sk-supersecret") || !strings.Contains(okSpan.Attributes["duq.ui.args"], "[redacted]") {
		t.Fatalf("browser_act args not masked: %q", okSpan.Attributes["duq.ui.args"])
	}
	if strings.Contains(okSpan.Attributes["duq.ui.result"], longB64) {
		t.Fatalf("browser_act result leaked base64: %q", okSpan.Attributes["duq.ui.result"])
	}

	emptyErr := byAction["screen_act"]
	if emptyErr.StartedAt != now.Format(time.RFC3339Nano) || emptyErr.DurationMs != 0 || emptyErr.Status != "error" || emptyErr.Error != "ui step failed" {
		t.Fatalf("screen_act = %+v, want start=%s dur=0 status=error error='ui step failed'", emptyErr, now.Format(time.RFC3339Nano))
	}

	secretErr := byAction["host_exec"]
	wantHostStart := now.Add(-15 * time.Millisecond).Format(time.RFC3339Nano)
	if secretErr.StartedAt != wantHostStart || secretErr.DurationMs != 15 || secretErr.Status != "error" || strings.Contains(secretErr.Error, "sk-anothersecret") || strings.Contains(secretErr.Attributes["duq.ui.result"], "sk-anothersecret") {
		t.Fatalf("host_exec not masked or bad start: %+v (want start=%s)", secretErr, wantHostStart)
	}
}

func TestStartVoiceTurnAndRecordVoiceEvents(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 31, 6, 5, 0, 0, time.UTC)
	col, err := telemetry.New(telemetry.Config{
		ServiceName: "duqcore",
		Now:         func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	var nilCol *telemetry.Collector
	nilCtx, nilFinish := nilCol.StartVoiceTurn(t.Context(), "n", "t", "")
	if nilCtx != t.Context() {
		t.Fatal("nil collector StartVoiceTurn changed ctx")
	}
	nilFinish(nil)
	nilCol.RecordVoiceEvents(t.Context(), "n", "t", []telemetry.VoiceStageEvent{{Name: "stt"}})

	// Valid traceparent continues trace_id with parent-child linkage.
	seedCtx, seedFinish := col.StartVoiceTurn(t.Context(), "seed", "vt-0", "")
	parentTP := telemetry.TraceparentFromContext(seedCtx)
	if parentTP == "" {
		t.Fatal("expected non-empty traceparent from root voice turn")
	}
	parts := strings.Split(parentTP, "-")
	wantTraceID, wantParentSpanID := parts[1], parts[2]
	seedFinish(nil)

	turnCtx, turnFinish := col.StartVoiceTurn(t.Context(), "laptop", "vt-1", parentTP)
	fixedUnixMs := now.Add(-2 * time.Second).UnixMilli()
	col.RecordVoiceEvents(turnCtx, "laptop", "vt-1", []telemetry.VoiceStageEvent{
		{Name: "   ", DurationMs: 5, OK: true},
		{
			Name:       "stt",
			DurationMs: 180,
			OK:         true,
			UnixMs:     fixedUnixMs,
			Attributes: map[string]string{
				"model":             "gigaam",
				"api_key":           "secret-val",
				"duq.node.name":     "spoof",
				"duq.voice.turn_id": "spoof",
				"":                  "drop",
			},
		},
		{
			Name:       "tts",
			DurationMs: -10,
			OK:         false,
			UnixMs:     0,
			Attributes: map[string]string{"error": "synth Bearer sk-ttstoken123456"},
		},
		{
			Name:       "vad",
			DurationMs: 25,
			OK:         false,
		},
		{
			Name:       "early",
			DurationMs: 180,
			OK:         true,
			UnixMs:     50,
		},
	})
	turnFinish(errors.New("step boom"))

	// Invalid traceparent creates a new root voice turn; context.Canceled marks duq.canceled even when parent ctx is live.
	badCtx, badFinish := col.StartVoiceTurn(t.Context(), "kitchen", "vt-bad", "not-a-traceparent")
	badTP := telemetry.TraceparentFromContext(badCtx)
	if badTP == "" || strings.Split(badTP, "-")[1] == wantTraceID {
		t.Fatalf("invalid traceparent = %q, want fresh trace_id != %q", badTP, wantTraceID)
	}
	badFinish(context.Canceled)

	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h", SpanLimit: 20})
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]telemetry.SpanItem)
	var vt1, vtBad telemetry.SpanItem
	for _, sp := range snap.Spans {
		switch {
		case sp.Name == "duq.voice.turn" && sp.Attributes["duq.voice.turn_id"] == "vt-1":
			vt1 = sp
		case sp.Name == "duq.voice.turn" && sp.Attributes["duq.voice.turn_id"] == "vt-bad":
			vtBad = sp
		case strings.HasPrefix(sp.Name, "duq.voice.") && sp.Name != "duq.voice.turn":
			byName[sp.Name] = sp
		}
	}
	if vt1.TraceID != wantTraceID || vt1.ParentSpanID != wantParentSpanID || vt1.Status != "error" || vt1.Error != "step boom" {
		t.Fatalf("vt1 = %+v, want trace=%s parent=%s error='step boom'", vt1, wantTraceID, wantParentSpanID)
	}
	if vt1.Attributes["gen_ai.operation.name"] != "invoke_agent" || vt1.Attributes["duq.node.name"] != "laptop" {
		t.Fatalf("vt1 attrs = %+v", vt1.Attributes)
	}
	if vtBad.ParentSpanID != "" || vtBad.Attributes["duq.canceled"] != "true" || vtBad.Status == "error" {
		t.Fatalf("vtBad = %+v, want root canceled non-error span", vtBad)
	}
	if len(byName) != 4 {
		t.Fatalf("voice stage spans = %+v, want 4 (blank skipped)", byName)
	}

	stt := byName["duq.voice.stt"]
	wantStart := time.UnixMilli(fixedUnixMs).UTC().Add(-180 * time.Millisecond).Format(time.RFC3339Nano)
	if stt.TraceID != wantTraceID || stt.ParentSpanID != vt1.SpanID || stt.StartedAt != wantStart || stt.DurationMs != 180 || stt.Status != "ok" {
		t.Fatalf("stt = %+v, want start=%s dur=180 status=ok parent=%s", stt, wantStart, vt1.SpanID)
	}
	if stt.Attributes["duq.node.name"] != "laptop" || stt.Attributes["duq.voice.turn_id"] != "vt-1" || stt.Attributes["model"] != "gigaam" || stt.Attributes["api_key"] != "[redacted]" {
		t.Fatalf("stt attrs = %+v", stt.Attributes)
	}
	if _, hasEmpty := stt.Attributes[""]; hasEmpty {
		t.Fatalf("stt retained empty attribute key: %+v", stt.Attributes)
	}

	tts := byName["duq.voice.tts"]
	if tts.StartedAt != now.Format(time.RFC3339Nano) || tts.DurationMs != 0 || tts.Status != "error" || strings.Contains(tts.Error, "sk-ttstoken") {
		t.Fatalf("tts = %+v", tts)
	}
	vad := byName["duq.voice.vad"]
	wantVadStart := now.Add(-25 * time.Millisecond).Format(time.RFC3339Nano)
	if vad.StartedAt != wantVadStart || vad.DurationMs != 25 || vad.Status != "error" || vad.Error != "vad failed" {
		t.Fatalf("vad = %+v, want start=%s dur=25", vad, wantVadStart)
	}
	early := byName["duq.voice.early"]
	wantEarlyStart := time.UnixMilli(0).UTC().Format(time.RFC3339Nano)
	if early.StartedAt != wantEarlyStart || early.DurationMs != 50 || early.Status != "ok" {
		t.Fatalf("early = %+v, want start=%s dur=50 status=ok", early, wantEarlyStart)
	}
}

func TestWrapToolRecordsSpanAndHandlesNil(t *testing.T) {
	t.Parallel()
	col, err := telemetry.New(telemetry.Config{ServiceName: "duqcore"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	var nilCol *telemetry.Collector
	raw := tools.Tool{
		Name:        "browser_act",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "done"}, nil
		},
	}
	if got := nilCol.WrapTool(raw); got.Call == nil {
		t.Fatal("nil collector WrapTool dropped Call")
	}
	if got := col.WrapTool(tools.Tool{Name: "no_call"}); got.Call != nil {
		t.Fatal("WrapTool synthesized Call for nil Call")
	}
	wrapped := col.WrapTool(raw)
	if _, err := wrapped.Call(t.Context(), json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h", SpanLimit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Spans) != 1 || snap.Spans[0].Name != "duq.tool.call" || snap.Spans[0].Attributes["gen_ai.tool.name"] != "browser_act" {
		t.Fatalf("spans = %+v", snap.Spans)
	}
}
