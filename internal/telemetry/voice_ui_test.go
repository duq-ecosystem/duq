package telemetry_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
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
	col.RecordUIStep(turnCtx, "lookback", "recent", "ok", 10*time.Millisecond, true)
	finish(nil)

	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h", SpanLimit: 20})
	if err != nil {
		t.Fatal(err)
	}
	var turnSpan telemetry.SpanItem
	byAction := make(map[string]telemetry.SpanItem)
	for _, sp := range snap.Spans {
		if sp.Name == "duq.ui.step" {
			t.Fatalf("unexpected legacy duplicate span name duq.ui.step: %+v", sp)
		}
		if sp.Name == "duq.turn" {
			turnSpan = sp
		}
		if sp.Name == "duq.tool.call" {
			byAction[sp.Attributes["gen_ai.tool.name"]] = sp
		}
	}
	if turnSpan.SpanID == "" || len(byAction) != 4 {
		t.Fatalf("unexpected spans: turn=%+v ui=%+v", turnSpan, byAction)
	}

	okSpan := byAction["browser_act"]
	if okSpan.TraceID != turnSpan.TraceID || okSpan.ParentSpanID != turnSpan.SpanID || okSpan.Turn != 42 {
		t.Fatalf("browser_act lineage mismatch: ok=%+v turn=%+v", okSpan, turnSpan)
	}
	wantOKStart := now.Add(-250 * time.Millisecond).Format(time.RFC3339Nano)
	if okSpan.StartedAt != wantOKStart || okSpan.Attributes["gen_ai.operation.name"] != "execute_tool" || okSpan.Attributes["duq.tool.group"] != "browser" || okSpan.DurationMs != 250 || okSpan.Status != "ok" {
		t.Fatalf("browser_act attrs/dur/status = %+v, want start=%s dur=250 group=browser", okSpan, wantOKStart)
	}
	if strings.Contains(okSpan.Attributes["duq.ui.args"], "sk-supersecret") || !strings.Contains(okSpan.Attributes["duq.ui.args"], "[redacted]") {
		t.Fatalf("browser_act args not masked: %q", okSpan.Attributes["duq.ui.args"])
	}
	if strings.Contains(okSpan.Attributes["duq.ui.result"], longB64) {
		t.Fatalf("browser_act result leaked base64: %q", okSpan.Attributes["duq.ui.result"])
	}

	emptyErr := byAction["screen_act"]
	if emptyErr.StartedAt != now.Format(time.RFC3339Nano) || emptyErr.Attributes["duq.tool.group"] != "screen" || emptyErr.DurationMs != 0 || emptyErr.Status != "error" || emptyErr.Error != "ui step failed" {
		t.Fatalf("screen_act = %+v, want start=%s dur=0 group=screen status=error error='ui step failed'", emptyErr, now.Format(time.RFC3339Nano))
	}

	secretErr := byAction["host_exec"]
	wantHostStart := now.Add(-15 * time.Millisecond).Format(time.RFC3339Nano)
	if secretErr.StartedAt != wantHostStart || secretErr.Attributes["duq.tool.group"] != "host" || secretErr.DurationMs != 15 || secretErr.Status != "error" || strings.Contains(secretErr.Error, "sk-anothersecret") || strings.Contains(secretErr.Attributes["duq.ui.result"], "sk-anothersecret") {
		t.Fatalf("host_exec not masked or bad start: %+v (want start=%s)", secretErr, wantHostStart)
	}

	coreSpan := byAction["lookback"]
	if coreSpan.Attributes["duq.tool.group"] != "core" || coreSpan.DurationMs != 10 || coreSpan.Status != "ok" {
		t.Fatalf("lookback core fallback = %+v", coreSpan)
	}

	toolsByName := make(map[string]telemetry.ToolStats, len(snap.Tools))
	for _, st := range snap.Tools {
		toolsByName[st.Name] = st
	}
	if st := toolsByName["browser_act"]; st.Calls != 1 || st.Errors != 0 || st.AvgDurationMs != 250 {
		t.Fatalf("browser_act ToolStats = %+v, want calls=1 errors=0 avg=250", st)
	}
	if st := toolsByName["screen_act"]; st.Calls != 1 || st.Errors != 1 {
		t.Fatalf("screen_act ToolStats = %+v, want calls=1 errors=1", st)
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

func TestWrapToolAndRecordUIStepEmitSingleEnrichedSpanWithoutAncestorCollision(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 31, 6, 10, 0, 0, time.UTC)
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

	innerScreenAct := col.WrapTool(tools.Tool{
		Name:        "screen_act",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(stepCtx context.Context, _ json.RawMessage) (tools.Result, error) {
			now = now.Add(40 * time.Millisecond)
			col.RecordUIStep(stepCtx, "screen_act", "target=laptop [click @e3, click @e14]", "completed=2 interrupted=false", 40*time.Millisecond, true)
			return tools.Result{Content: "completed=2 interrupted=false"}, nil
		},
	})
	// Discovery wrapper ("tool_call") must NOT register an inner activeToolSpan even when action matches.
	discoveryWrapped := col.WrapDiscoveryTool("tool_call", tools.Tool{
		Name:        "tool_call",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(discCtx context.Context, _ json.RawMessage) (tools.Result, error) {
			col.RecordUIStep(discCtx, "tool_call", "delegated", "ok", 5*time.Millisecond, true)
			return tools.Result{Content: "ok"}, nil
		},
	})
	outerUITask := col.WrapTool(tools.Tool{
		Name:        "ui_task",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(uiCtx context.Context, _ json.RawMessage) (tools.Result, error) {
			// 1. Mismatched action name while outer ui_task tool span is active must NOT overwrite ui_task attributes.
			col.RecordUIStep(uiCtx, "screen_windows", "bad_args", "error: arguments must be a JSON object", 2*time.Millisecond, false)
			// 2. Same action name ("ui_task") under an intervening child span (e.g. engine step) must NOT overwrite outer ui_task span.
			childStep := col.WrapEngine("native", "flash", "cheap", fakeEngine(func(engCtx context.Context, _ engine.Request) (engine.Reply, error) {
				col.RecordUIStep(engCtx, "ui_task", "nested_args", "nested_ok", 3*time.Millisecond, true)
				if _, callErr := innerScreenAct.Call(engCtx, json.RawMessage(`{}`)); callErr != nil {
					return engine.Reply{}, callErr
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
			}))
			if _, stepErr := childStep.Step(telemetry.WithTask(uiCtx, telemetry.TaskUITask), engine.Request{}); stepErr != nil {
				return tools.Result{}, stepErr
			}
			return tools.Result{Content: "status=completed"}, nil
		},
	})

	turnCtx, endTurn := col.StartTurn(t.Context(), 55, "message", "telegram")
	if _, err := outerUITask.Call(turnCtx, json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := discoveryWrapped.Call(turnCtx, json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	endTurn(nil)

	_, blankFinish := col.StartTurn(t.Context(), 56, "   ", "")
	blankFinish(nil)

	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h", SpanLimit: 30})
	if err != nil {
		t.Fatal(err)
	}

	var screenActSpans, screenWinSpans, uiTaskSpans, toolCallSpans []telemetry.SpanItem
	var sawBlankKindTurn bool
	for _, sp := range snap.Spans {
		if sp.Name == "duq.turn" && sp.Turn == 56 {
			if _, hasKind := sp.Attributes["duq.turn.kind"]; hasKind {
				t.Fatalf("blank kind StartTurn should omit duq.turn.kind, got %+v", sp.Attributes)
			}
			sawBlankKindTurn = true
		}
		if sp.Name == "duq.ui.step" {
			t.Fatalf("unexpected duplicate duq.ui.step span: %+v", sp)
		}
		if sp.Name != "duq.tool.call" {
			continue
		}
		switch sp.Attributes["gen_ai.tool.name"] {
		case "screen_act":
			screenActSpans = append(screenActSpans, sp)
		case "screen_windows":
			screenWinSpans = append(screenWinSpans, sp)
		case "ui_task":
			uiTaskSpans = append(uiTaskSpans, sp)
		case "tool_call":
			toolCallSpans = append(toolCallSpans, sp)
		}
	}
	if !sawBlankKindTurn {
		t.Fatal("missing turn=56 span")
	}
	if len(screenActSpans) != 1 {
		t.Fatalf("screen_act spans = %d (%+v), want exact 1 unified span", len(screenActSpans), screenActSpans)
	}
	sa := screenActSpans[0]
	if sa.Attributes["duq.tool.group"] != "screen" ||
		sa.Attributes["gen_ai.operation.name"] != "execute_tool" ||
		sa.Attributes["duq.ui.args"] != "target=laptop [click @e3, click @e14]" ||
		sa.Attributes["duq.ui.result"] != "completed=2 interrupted=false" ||
		sa.Status != "ok" {
		t.Fatalf("unified screen_act span = %+v", sa)
	}
	if len(screenWinSpans) != 1 || screenWinSpans[0].Status != "error" || screenWinSpans[0].Attributes["duq.ui.args"] != "bad_args" {
		t.Fatalf("screen_windows fallback span = %+v", screenWinSpans)
	}
	// Outer ui_task span has no duq.ui.args; nested child ui_task span under engine step got its own child span.
	if len(uiTaskSpans) != 2 {
		t.Fatalf("ui_task spans = %+v, want outer + child under engine step", uiTaskSpans)
	}
	for _, sp := range uiTaskSpans {
		if sp.Attributes["duq.ui.args"] == "bad_args" {
			t.Fatalf("outer ui_task span was polluted by mismatched inner RecordUIStep: %+v", sp)
		}
	}
	// Discovery wrapper span has duq.discovery_wrapper="true" and was NOT overwritten by RecordUIStep.
	if len(toolCallSpans) != 2 {
		t.Fatalf("tool_call spans = %+v, want wrapper + standalone child", toolCallSpans)
	}
	for _, sp := range toolCallSpans {
		if sp.Attributes["duq.discovery_wrapper"] == "true" && sp.Attributes["duq.ui.args"] != "" {
			t.Fatalf("discovery wrapper span was polluted by RecordUIStep: %+v", sp)
		}
	}

	// ToolStats counts screen_act exactly once with exact Collector clock duration (no double counting).
	var screenActStat telemetry.ToolStats
	for _, st := range snap.Tools {
		if st.Name == "screen_act" {
			screenActStat = st
		}
	}
	if screenActStat.Calls != 1 || screenActStat.AvgDurationMs != 40 {
		t.Fatalf("ToolStats[screen_act] = %+v, want calls=1 avg=40", screenActStat)
	}
}
