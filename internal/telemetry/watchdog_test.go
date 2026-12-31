package telemetry_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/telemetry"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Pipeline: Rolling-window token watchdog emits exponential alerts without self-triggering loops and resets after window expiry
func TestPipelineRollingWindowTokenWatchdogEmitsExponentialAlertsAndResets(t *testing.T) {
	t.Parallel()

	if telemetry.DefaultTokenWarnThreshold != 1_000_000 || telemetry.DefaultTokenWarnWindow != 15*time.Minute {
		t.Fatalf("unexpected defaults: threshold=%d window=%v", telemetry.DefaultTokenWarnThreshold, telemetry.DefaultTokenWarnWindow)
	}
	if got := telemetry.EffectiveStepTokens(150, 40, 50); got != 145 {
		t.Fatalf("EffectiveStepTokens(150,40,50) = %d, want 145", got)
	}
	if got := telemetry.EffectiveStepTokens(50, 20, 50); got != 25 {
		t.Fatalf("EffectiveStepTokens(50,20,50) = %d, want 25", got)
	}
	if got := telemetry.EffectiveStepTokens(30, 20, 59); got != 25 {
		t.Fatalf("EffectiveStepTokens(30,20,59) = %d, want 25 (input<cache clamped, 59/10=5)", got)
	}
	if got := telemetry.EffectiveStepTokens(0, 0, 9); got != 0 {
		t.Fatalf("EffectiveStepTokens(0,0,9) = %d, want 0", got)
	}
	if got := telemetry.EffectiveStepTokens(0, 0, 10); got != 1 {
		t.Fatalf("EffectiveStepTokens(0,0,10) = %d, want 1", got)
	}

	var nilCol *telemetry.Collector
	nilCol.SetTokenAlert(func(context.Context, telemetry.TokenAlert) {})

	now := time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC)
	const window = 10 * time.Minute
	col, err := telemetry.New(telemetry.Config{
		Now:                func() time.Time { return now },
		TokenWarnThreshold: 1000,
		TokenWarnWindow:    window,
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	var alerts []telemetry.TokenAlert
	col.SetTokenAlert(func(_ context.Context, a telemetry.TokenAlert) {
		alerts = append(alerts, a)
	})

	var nextUsage dialog.Usage
	eng := col.WrapEngine("native", "gemini-3", "default", fakeEngine(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "ok"),
			Usage:   nextUsage,
		}, nil
	}))

	stepWith := func(in, out, cache int64) {
		t.Helper()
		nextUsage = dialog.Usage{InputTokens: in, OutputTokens: out, CacheReadInputTokens: cache}
		if _, err := eng.Step(t.Context(), engine.Request{}); err != nil {
			t.Fatalf("Step(%d,%d,%d): %v", in, out, cache, err)
		}
	}

	// 0 effective tokens -> ignored, does not start or alert.
	stepWith(0, 0, 0)
	// 999 effective tokens (< 1000) -> no alert.
	stepWith(900, 99, 0)
	if len(alerts) != 0 {
		t.Fatalf("alerts at 999 = %+v, want empty", alerts)
	}

	// +1 effective token -> exact 1000 (1x) -> fires Multiplier 1!
	stepWith(1, 0, 0)
	if len(alerts) != 1 || alerts[0].Multiplier != 1 || alerts[0].EffectiveTokens != 1000 || alerts[0].Threshold != 1000 || alerts[0].Steps != 2 {
		t.Fatalf("alerts at 1000 = %+v, want 1 alert (mult=1, eff=1000, steps=2)", alerts)
	}
	if notice := alerts[0].FormatNotice(); !strings.Contains(notice, "1000") || !strings.Contains(notice, "1x") || !strings.Contains(notice, "native") {
		t.Fatalf("FormatNotice() = %q", notice)
	}

	// Simulated Agent.Notify turn (both StartTurn kind="notice" and standalone [notice]/[token watchdog] requests)
	// burning 5000 tokens (5x threshold!) MUST NOT fire recursive alerts or inflate the rolling-window bucket,
	// while still recording truthful span usage attributes.
	noticeTurnCtx, endNoticeTurn := col.StartTurn(t.Context(), 12, "notice", "telegram")
	nextUsage = dialog.Usage{InputTokens: 5000, OutputTokens: 10}
	if _, stepErr := eng.Step(noticeTurnCtx, engine.Request{
		Messages: []dialog.Message{dialog.TextMessage(dialog.User, "plain body inside notice turn")},
	}); stepErr != nil {
		t.Fatalf("notice StartTurn Step: %v", stepErr)
	}
	endNoticeTurn(nil)
	nestedCheap := col.WrapEngine("native", "gemini-flash", "cheap", fakeEngine(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "sub-ok"),
			Usage:   dialog.Usage{InputTokens: 5000, OutputTokens: 20},
		}, nil
	}))
	outerNoticeEng := col.WrapEngine("native", "gemini-3", "default", fakeEngine(func(stepCtx context.Context, _ engine.Request) (engine.Reply, error) {
		if _, subErr := nestedCheap.Step(stepCtx, engine.Request{
			Messages: []dialog.Message{dialog.TextMessage(dialog.User, "plain child ui_task prompt")},
		}); subErr != nil {
			t.Errorf("nested cheap step: %v", subErr)
		}
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY"),
			Usage:   dialog.Usage{InputTokens: 4000, OutputTokens: 5},
		}, nil
	}))
	for _, noticeText := range []string{
		"[notice]\n[token watchdog] Abnormal token usage on engine native (default).",
		"[owner language: ru]\n[notice]\nsigned in to connector",
		"[token watchdog] Abnormal token usage on engine native (default).",
	} {
		if _, stepErr := outerNoticeEng.Step(t.Context(), engine.Request{
			Messages: []dialog.Message{dialog.TextMessage(dialog.User, noticeText)},
		}); stepErr != nil {
			t.Fatalf("standalone notice Step(%q): %v", noticeText, stepErr)
		}
	}
	if len(alerts) != 1 {
		t.Fatalf("notice turns must not self-trigger token watchdog, got %+v", alerts)
	}

	// Authoritative non-notice StartTurn (kind="message") is NOT suppressed even if the owner quotes "[notice]" or "[token watchdog]".
	now = now.Add(window - time.Nanosecond)
	msgTurnCtx, endMsgTurn := col.StartTurn(t.Context(), 13, "message", "telegram")
	nextUsage = dialog.Usage{InputTokens: 900, OutputTokens: 99}
	if _, stepErr := eng.Step(msgTurnCtx, engine.Request{
		Messages: []dialog.Message{dialog.TextMessage(dialog.User, "[notice]\n[token watchdog] why did this fire?")},
	}); stepErr != nil {
		t.Fatalf("owner message Step quoting notice: %v", stepErr)
	}
	endMsgTurn(nil)
	if len(alerts) != 1 {
		t.Fatalf("alerts at 1999 before window expiry = %+v, want still 1", alerts)
	}

	// Still inside same window: +1 token -> exact 2000 (2x) -> fires Multiplier 2!
	stepWith(1, 0, 0)
	if len(alerts) != 2 || alerts[1].Multiplier != 2 || alerts[1].EffectiveTokens != 2000 {
		t.Fatalf("alerts at 2000 = %+v, want mult=2", alerts)
	}

	// Jump straight across 4x to exact 8x (8000) inside same window -> fires Multiplier 8!
	stepWith(6000, 0, 0)
	if len(alerts) != 3 || alerts[2].Multiplier != 8 || alerts[2].EffectiveTokens != 8000 {
		t.Fatalf("alerts at 8000 = %+v, want mult=8", alerts)
	}

	// Verify span attribute duq.token_alert.multiplier == "8" on latest span.
	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h"})
	if err != nil || len(snap.Spans) == 0 || snap.Spans[0].Attributes["duq.token_alert.multiplier"] != "8" {
		t.Fatalf("latest span = %+v (err=%v), want duq.token_alert.multiplier=8", snap.Spans, err)
	}

	// Advance by exact 1ns so total elapsed == window -> rolling window resets cleanly back to 1x!
	now = now.Add(time.Nanosecond)
	stepWith(999, 0, 0)
	if len(alerts) != 3 {
		t.Fatalf("alerts after reset at 999 = %+v, want still 3", alerts)
	}
	stepWith(1, 0, 0)
	if len(alerts) != 4 || alerts[3].Multiplier != 1 || alerts[3].EffectiveTokens != 1000 || alerts[3].Steps != 2 {
		t.Fatalf("alerts after window reset at 1000 = %+v, want fresh mult=1 eff=1000 steps=2", alerts)
	}
}

func TestTokenWatchdogIsolatesEngineAndLevelBuckets(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC)
	col, err := telemetry.New(telemetry.Config{
		Now:                func() time.Time { return now },
		TokenWarnThreshold: 1000,
		TokenWarnWindow:    10 * time.Minute,
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	var alerts []telemetry.TokenAlert
	col.SetTokenAlert(func(_ context.Context, a telemetry.TokenAlert) {
		alerts = append(alerts, a)
	})

	wrap := func(engineName, level string) func(in, out, cache int64) {
		var nextUsage dialog.Usage
		eng := col.WrapEngine(engineName, "model-x", level, fakeEngine(func(context.Context, engine.Request) (engine.Reply, error) {
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, "ok"),
				Usage:   nextUsage,
			}, nil
		}))
		return func(in, out, cache int64) {
			t.Helper()
			nextUsage = dialog.Usage{InputTokens: in, OutputTokens: out, CacheReadInputTokens: cache}
			if _, stepErr := eng.Step(t.Context(), engine.Request{}); stepErr != nil {
				t.Fatalf("Step(%s,%s): %v", engineName, level, stepErr)
			}
		}
	}

	agDefault := wrap("antigravity", "default")
	agCheap := wrap("antigravity", "cheap")
	nativeDefault := wrap("native", "default")

	agDefault(900, 0, 0)
	agCheap(900, 0, 0)
	nativeDefault(900, 0, 0)
	if len(alerts) != 0 {
		t.Fatalf("expected 0 alerts across isolated buckets, got %+v", alerts)
	}

	agCheap(100, 0, 0)
	if len(alerts) != 1 {
		t.Fatalf("expected 1 alert after antigravity/cheap crossed threshold, got %+v", alerts)
	}
	a := alerts[0]
	if a.Engine != "antigravity" || a.Level != "cheap" || a.EffectiveTokens != 1000 || a.Steps != 2 || a.InputTokens != 1000 {
		t.Fatalf("unexpected antigravity/cheap alert: %+v", a)
	}

	agDefault(100, 0, 0)
	if len(alerts) != 2 {
		t.Fatalf("expected 2nd alert after antigravity/default crossed threshold, got %+v", alerts)
	}
	b := alerts[1]
	if b.Engine != "antigravity" || b.Level != "default" || b.EffectiveTokens != 1000 || b.Steps != 2 || b.InputTokens != 1000 {
		t.Fatalf("unexpected antigravity/default alert: %+v", b)
	}

	nativeDefault(100, 0, 0)
	if len(alerts) != 3 {
		t.Fatalf("expected 3rd alert after native/default crossed threshold, got %+v", alerts)
	}
	c := alerts[2]
	if c.Engine != "native" || c.Level != "default" || c.EffectiveTokens != 1000 || c.Steps != 2 || c.InputTokens != 1000 {
		t.Fatalf("unexpected native/default alert: %+v", c)
	}
}

type failingSpeech struct {
	fakeSpeech
	err error
}

func (f failingSpeech) Transcribe(context.Context, []byte, string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return "ok", nil
}

// Pipeline: Failure observer emits exponential alerts across operational boundaries and resets after window expiry
func TestPipelineFailureObserverEmitsExponentialAlertsAcrossOperationalBoundariesAndResetsAfterWindowExpiry(t *testing.T) {
	t.Parallel()

	if telemetry.DefaultFailureWarnWindow != 15*time.Minute || telemetry.DefaultToolFailureThreshold != 3 {
		t.Fatalf("unexpected defaults: window=%v toolThreshold=%d", telemetry.DefaultFailureWarnWindow, telemetry.DefaultToolFailureThreshold)
	}

	var nilCol *telemetry.Collector
	nilCol.SetFailureAlert(func(context.Context, telemetry.FailureAlert) {})

	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	const window = 15 * time.Minute
	var alerts []telemetry.FailureAlert
	col, err := telemetry.New(telemetry.Config{
		Now:               func() time.Time { return now },
		FailureWarnWindow: window,
		OnFailureAlert: func(_ context.Context, a telemetry.FailureAlert) {
			alerts = append(alerts, a)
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

	// Replace via SetFailureAlert to verify dynamic registration overrides Config.OnFailureAlert.
	alerts = nil
	col.SetFailureAlert(func(_ context.Context, a telemetry.FailureAlert) {
		alerts = append(alerts, a)
	})

	// 1. Node errors (threshold 1 -> milestones 1, 2, 4...).
	_ = col.RecordNodeError(t.Context(), "phone", "mic read failed\ninjected line")
	if len(alerts) != 1 || alerts[0].Category != "node" || alerts[0].Subject != "phone" || alerts[0].Count != 1 || alerts[0].Threshold != 1 || alerts[0].Multiplier != 1 || alerts[0].WindowSeconds != 900 {
		t.Fatalf("node 1x alert = %+v", alerts)
	}
	notice := alerts[0].FormatNotice()
	if !strings.HasPrefix(notice, "[observation: node/phone] ") || strings.Contains(notice, "\n") || !strings.Contains(notice, `\n`) {
		t.Fatalf("FormatNotice() = %q, want single-line quoted [observation: node/phone] prefix", notice)
	}
	_ = col.RecordNodeError(t.Context(), "phone", "mic read failed 2")
	if len(alerts) != 2 || alerts[1].Multiplier != 2 || alerts[1].Count != 2 {
		t.Fatalf("node 2x alert = %+v", alerts)
	}
	_ = col.RecordNodeError(t.Context(), "phone", "mic read failed 3")
	if len(alerts) != 2 {
		t.Fatalf("node count=3 should not fire 4x yet: %+v", alerts)
	}
	// Separate node bucket is isolated.
	_ = col.RecordNodeError(t.Context(), "laptop", "pipewire offline")
	if len(alerts) != 3 || alerts[2].Subject != "laptop" || alerts[2].Multiplier != 1 {
		t.Fatalf("isolated laptop alert = %+v", alerts)
	}
	_ = col.RecordNodeError(t.Context(), "phone", "mic read failed 4")
	if len(alerts) != 4 || alerts[3].Subject != "phone" || alerts[3].Multiplier != 4 || alerts[3].Count != 4 {
		t.Fatalf("node 4x alert = %+v", alerts)
	}

	// 2. Speech operational error (threshold 1).
	sp := col.WrapSpeech(failingSpeech{err: context.DeadlineExceeded})
	if _, spErr := sp.Transcribe(t.Context(), []byte("ogg"), "audio/ogg"); spErr == nil {
		t.Fatal("expected speech error")
	}
	if len(alerts) != 5 || alerts[4].Category != "speech" || alerts[4].Subject != "transcribe" || alerts[4].Multiplier != 1 {
		t.Fatalf("speech alert = %+v", alerts)
	}

	// 3. Trigger fire operational error (threshold 1; uses name when non-empty, else id).
	_, doneNamed := col.RecordTriggerFire(t.Context(), "trigger", "t-1", "morning-digest")
	doneNamed(context.DeadlineExceeded)
	if len(alerts) != 6 || alerts[5].Category != "trigger" || alerts[5].Subject != "morning-digest" || alerts[5].Multiplier != 1 {
		t.Fatalf("named trigger alert = %+v", alerts)
	}
	_, doneIDOnly := col.RecordTriggerFire(t.Context(), "trigger", "t-2", "  ")
	doneIDOnly(context.DeadlineExceeded)
	if len(alerts) != 7 || alerts[6].Category != "trigger" || alerts[6].Subject != "t-2" || alerts[6].Multiplier != 1 {
		t.Fatalf("id-only trigger alert = %+v", alerts)
	}

	// 4. Engine errors: level=="default" emits NO FailureAlert; level!="default" emits threshold 1 under <engine>/<level>.
	defaultEng := col.WrapEngine("native", "m-def", "default", fakeEngine(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{}, context.DeadlineExceeded
	}))
	if _, engErr := defaultEng.Step(t.Context(), engine.Request{}); engErr == nil {
		t.Fatal("expected default engine error")
	}
	if len(alerts) != 7 {
		t.Fatalf("default engine level must not emit FailureAlert, got %+v", alerts)
	}
	cheapEng := col.WrapEngine("antigravity", "m-cheap", "cheap", fakeEngine(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{}, context.DeadlineExceeded
	}))
	if _, engErr := cheapEng.Step(t.Context(), engine.Request{}); engErr == nil {
		t.Fatal("expected cheap engine error")
	}
	if len(alerts) != 8 || alerts[7].Category != "engine" || alerts[7].Subject != "antigravity/cheap" || alerts[7].Multiplier != 1 {
		t.Fatalf("cheap engine alert = %+v", alerts)
	}

	// 5. Tool / connector errors (threshold 3 -> milestones 3, 6, 12...).
	src := col.WrapSource(fakeSource{
		list: []tools.Tool{{
			Name: "hub_card_list",
			Call: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: strings.Repeat("502 Bad Gateway ", 30), IsError: true}, nil
			},
		}},
	})
	listed, err := src.List(t.Context())
	if err != nil || len(listed) != 1 {
		t.Fatalf("List = (%d, %v)", len(listed), err)
	}
	callBrokenTool := func(ctx context.Context) {
		t.Helper()
		res, callErr := listed[0].Call(ctx, json.RawMessage(`{}`))
		if callErr != nil || !res.IsError {
			t.Fatalf("Call(hub_card_list) = (%+v, %v), want IsError=true nil", res, callErr)
		}
	}
	for i := 1; i <= 2; i++ {
		callBrokenTool(t.Context())
		if len(alerts) != 8 {
			t.Fatalf("tool call %d below threshold 3 fired early: %+v", i, alerts)
		}
	}
	callBrokenTool(t.Context())
	if len(alerts) != 9 || alerts[8].Category != "tool" || alerts[8].Subject != "hub_card_list" || alerts[8].Count != 3 || alerts[8].Threshold != 3 || alerts[8].Multiplier != 1 {
		t.Fatalf("tool 1x (count=3) alert = %+v", alerts)
	}
	if toolNotice := alerts[8].FormatNotice(); !strings.HasPrefix(toolNotice, "[observation: tool/hub_card_list] ") || len(toolNotice) > 400 {
		t.Fatalf("bounded tool FormatNotice() = %q (len=%d)", toolNotice, len(toolNotice))
	}
	for range 2 {
		callBrokenTool(t.Context())
	}
	if len(alerts) != 9 {
		t.Fatalf("tool count=5 should not fire 2x yet: %+v", alerts)
	}
	now = now.Add(window - time.Nanosecond)
	callBrokenTool(t.Context())
	if len(alerts) != 10 || alerts[9].Multiplier != 2 || alerts[9].Count != 6 {
		t.Fatalf("tool 2x (count=6) alert before window end = %+v", alerts)
	}

	// Verify span attribute duq.failure_alert.multiplier == "2" on latest span.
	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h", ErrorsOnly: true})
	if err != nil || len(snap.Spans) == 0 || snap.Spans[0].Attributes["duq.failure_alert.multiplier"] != "2" {
		t.Fatalf("latest error span = %+v (err=%v), want duq.failure_alert.multiplier=2", snap.Spans, err)
	}

	// 6. Window expiry (elapsed == window) resets buckets cleanly back to 1x!
	now = now.Add(time.Nanosecond)
	_ = col.RecordNodeError(t.Context(), "phone", "fresh window failure")
	if len(alerts) != 11 || alerts[10].Category != "node" || alerts[10].Subject != "phone" || alerts[10].Count != 1 || alerts[10].Multiplier != 1 {
		t.Fatalf("node alert after window reset = %+v, want fresh mult=1 count=1", alerts)
	}
	for range 2 {
		callBrokenTool(t.Context())
	}
	if len(alerts) != 11 {
		t.Fatalf("tool count=2 after window reset should not fire yet: %+v", alerts)
	}
	callBrokenTool(t.Context())
	if len(alerts) != 12 || alerts[11].Category != "tool" || alerts[11].Multiplier != 1 || alerts[11].Count != 3 {
		t.Fatalf("tool alert after window reset = %+v, want fresh mult=1 count=3", alerts)
	}
}

// Pipeline: Failure observer ignores canceled contexts and suppresses alerts during observation notice turns
func TestPipelineFailureObserverIgnoresCanceledContextsAndSuppressesAlertsDuringObservationNoticeTurns(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 14, 0, 0, 0, time.UTC)
	var alerts []telemetry.FailureAlert
	col, err := telemetry.New(telemetry.Config{
		Now:                  func() time.Time { return now },
		ToolFailureThreshold: 2,
		OnFailureAlert: func(_ context.Context, a telemetry.FailureAlert) {
			alerts = append(alerts, a)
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

	sp := col.WrapSpeech(failingSpeech{err: context.DeadlineExceeded})
	cheapEng := col.WrapEngine("native", "m-cheap", "cheap", fakeEngine(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{}, context.DeadlineExceeded
	}))
	src := col.WrapSource(fakeSource{
		list: []tools.Tool{{
			Name: "broken_mcp",
			Call: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "upstream 503", IsError: true}, nil
			},
		}},
	})
	listed, err := src.List(t.Context())
	if err != nil || len(listed) != 1 {
		t.Fatalf("List = (%d, %v)", len(listed), err)
	}

	callMCP := func(ctx context.Context) {
		t.Helper()
		res, callErr := listed[0].Call(ctx, json.RawMessage(`{}`))
		if callErr != nil || !res.IsError {
			t.Fatalf("Call(broken_mcp) = (%+v, %v), want IsError=true nil", res, callErr)
		}
	}

	// 1. Canceled contexts never count as failures or emit alerts.
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	_ = col.RecordNodeError(canceledCtx, "phone", "canceled node")
	if _, spErr := sp.Transcribe(canceledCtx, []byte("a"), "audio/ogg"); spErr == nil {
		t.Fatal("expected speech error")
	}
	_, trigDone := col.RecordTriggerFire(canceledCtx, "trigger", "t1", "daily")
	trigDone(context.Canceled)
	if _, stepErr := cheapEng.Step(canceledCtx, engine.Request{}); stepErr == nil {
		t.Fatal("expected cheap engine error")
	}
	for range 3 {
		callMCP(canceledCtx)
	}
	if len(alerts) != 0 {
		t.Fatalf("canceled context calls emitted alerts: %+v", alerts)
	}

	// 2. Engine steps servicing [observation: ...] notice turns suppress alerts on themselves and all child spanCtx calls.
	defaultEng := col.WrapEngine("native", "m-def", "default", fakeEngine(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		for range 3 {
			callMCP(ctx)
		}
		if _, spErr := sp.Transcribe(ctx, []byte("a"), "audio/ogg"); spErr == nil {
			t.Error("expected nested speech error")
		}
		if _, stepErr := cheapEng.Step(ctx, engine.Request{
			Messages: []dialog.Message{dialog.TextMessage(dialog.User, "nested sub-step without observation header")},
		}); stepErr == nil {
			t.Error("expected nested cheap engine error")
		}
		_, d := col.RecordTriggerFire(ctx, "signal", "hub", "board://1")
		d(context.DeadlineExceeded)
		_ = col.RecordNodeError(ctx, "phone", "nested node err")
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
	}))

	for _, obsMsg := range []string{
		"[observation: tool/broken_mcp] 2 operational failure(s) (1x threshold 2) in 900s.",
		"[notice]\n[observation: tool/broken_mcp] 2 operational failure(s) (1x threshold 2) in 900s.",
		"[owner language: ru]\n[notice]\n[observation: speech/transcribe] 1 operational failure(s) (1x threshold 1) in 900s.",
	} {
		if _, stepErr := defaultEng.Step(t.Context(), engine.Request{
			Messages: []dialog.Message{dialog.TextMessage(dialog.User, obsMsg)},
		}); stepErr != nil {
			t.Fatalf("observation Step(%q): %v", obsMsg, stepErr)
		}
	}
	// Direct non-default engine step on an observation request also suppresses its own engine alert.
	if _, stepErr := cheapEng.Step(t.Context(), engine.Request{
		Messages: []dialog.Message{dialog.TextMessage(dialog.User, "[notice]\n[observation: engine/native/cheap] 1 operational failure(s).")},
	}); stepErr == nil {
		t.Fatal("expected cheap engine error")
	}
	if len(alerts) != 0 {
		t.Fatalf("observation notice turns must suppress all recursive FailureAlerts, got %+v", alerts)
	}

	// 3. Subsequent normal owner turn (even with prior observation turn in history and "[observation: " in owner text) is NOT suppressed.
	ownerHistory := []dialog.Message{
		dialog.TextMessage(dialog.User, "[notice]\n[observation: tool/broken_mcp] 2 operational failure(s)."),
		dialog.TextMessage(dialog.Assistant, "Connector broken_mcp returned 503."),
		dialog.TextMessage(dialog.User, "[owner language: ru]\n[channel: telegram, modality: text]\n[message_id: 9]\n[observation: tool/broken_mcp] проверь ещё раз"),
	}
	normalEng := col.WrapEngine("native", "m-def", "default", fakeEngine(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		for range 2 {
			callMCP(ctx)
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Still failing.")}, nil
	}))
	if _, stepErr := normalEng.Step(t.Context(), engine.Request{Messages: ownerHistory}); stepErr != nil {
		t.Fatalf("normal owner Step: %v", stepErr)
	}
	if len(alerts) != 1 || alerts[0].Category != "tool" || alerts[0].Subject != "broken_mcp" || alerts[0].Count != 2 {
		t.Fatalf("normal owner turn after observation turn should fire tool alert, got %+v", alerts)
	}

	// 4. Subsequent turn after a FAILED observation turn in history is also NOT suppressed.
	failedObsHistory := []dialog.Message{
		dialog.TextMessage(dialog.User, "[notice]\n[observation: speech/transcribe] 1 operational failure(s)."),
		dialog.TextMessage(dialog.User, "[the turn of the message above failed before it produced an answer: timeout]"),
		dialog.TextMessage(dialog.User, "[channel: telegram, modality: text]\nпривет"),
	}
	speechTurnEng := col.WrapEngine("native", "m-def", "default", fakeEngine(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		if _, spErr := sp.Transcribe(ctx, []byte("a"), "audio/ogg"); spErr == nil {
			t.Error("expected speech error")
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok")}, nil
	}))
	if _, stepErr := speechTurnEng.Step(t.Context(), engine.Request{Messages: failedObsHistory}); stepErr != nil {
		t.Fatalf("post-failed-observation Step: %v", stepErr)
	}
	if len(alerts) != 2 || alerts[1].Category != "speech" || alerts[1].Subject != "transcribe" {
		t.Fatalf("turn after failed observation turn should fire speech alert, got %+v", alerts)
	}
}
