package telemetry_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/telemetry"
)

// Pipeline: Rolling-window token watchdog emits exponential alerts without self-triggering loops and resets after window expiry
func TestPipelineRollingWindowTokenWatchdogEmitsExponentialAlertsAndResets(t *testing.T) {
	t.Parallel()

	if telemetry.DefaultTokenWarnThreshold != 200_000 || telemetry.DefaultTokenWarnWindow != 15*time.Minute {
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

	// Simulated Agent.Notify turn right before window end (window - 1ns) adding 999 tokens -> total 1999 (< 2x) -> NO self-loop alert!
	now = now.Add(window - time.Nanosecond)
	stepWith(900, 99, 0)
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
