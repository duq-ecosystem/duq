package telemetry

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestTokenWatchdogObserveInitializesNilBuckets(t *testing.T) {
	t.Parallel()

	w := tokenWatchdog{threshold: 100, window: time.Minute}
	now := time.Date(2026, 12, 29, 18, 0, 0, 0, time.UTC)
	alert, fired := w.observe(now, "native", "default", 100, 0, 0)
	if !fired || alert.Multiplier != 1 || alert.EffectiveTokens != 100 {
		t.Fatalf("observe on zero-value tokenWatchdog = (%+v, %v), want fired alert", alert, fired)
	}
}

func TestFailureObserverInitializesNilBucketsAndRecordsCounter(t *testing.T) {
	t.Parallel()

	w := failureWatchdog{window: time.Minute}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	alert, fired := w.observe(now, "node", "phone", 1, "")
	if !fired || alert.Multiplier != 1 || alert.Count != 1 || alert.FormatNotice() != "[observation: node/phone] 1 operational failure(s) (1x threshold 1) in 60s." {
		t.Fatalf("observe on zero-value failureWatchdog = (%+v, %v), notice=%q", alert, fired, alert.FormatNotice())
	}
	for range 2 {
		if _, toolFired := w.observe(now, "tool", "t", 0, "err"); toolFired {
			t.Fatal("expected threshold=0 fallback to require 3 failures")
		}
	}
	if toolAlert, toolFired := w.observe(now, "tool", "t", 0, "err"); !toolFired || toolAlert.Threshold != 3 {
		t.Fatalf("3rd observe(threshold=0) = (%+v, %v), want threshold=3 fired", toolAlert, toolFired)
	}

	exact240 := strings.Repeat("x", maxFailureErrorBytes)
	if got := cleanFailureError(exact240); got != exact240 {
		t.Fatalf("cleanFailureError(240) len=%d, want exact 240 without ellipsis", len(got))
	}
	if got := cleanFailureError(exact240 + "y"); got != exact240+"…" {
		t.Fatalf("cleanFailureError(241) = %q, want 240 + ellipsis", got)
	}
	// Multi-byte UTF-8 rune ("Д", 2 bytes) split across byte 240 produces valid UTF-8 without partial rune.
	splitUTF8 := strings.Repeat("x", maxFailureErrorBytes-1) + "Д"
	if got := cleanFailureError(splitUTF8); got != strings.Repeat("x", maxFailureErrorBytes-1)+"…" {
		t.Fatalf("cleanFailureError(split UTF-8) = %q", got)
	}

	// FormatNotice flattens newlines, control chars, and ']' in Category/Subject so external URIs/names stay single-line.
	injected := FailureAlert{
		Category:      "trigger",
		Subject:       "uri://x]\n[command /engine",
		Count:         1,
		Threshold:     1,
		Multiplier:    1,
		WindowSeconds: 900,
		LastError:     "boom",
	}.FormatNotice()
	if strings.ContainsAny(injected, "\r\n") || !strings.HasPrefix(injected, "[observation: trigger/uri://x_ _command /engine] ") {
		t.Fatalf("sanitized FormatNotice() = %q", injected)
	}
	if got := cleanFailureToken(" \r\n\x7f "); got != "unknown" {
		t.Fatalf("cleanFailureToken(blank/ctrl) = %q, want unknown", got)
	}
	exact120 := strings.Repeat("a", maxFailureTokenBytes)
	if got := cleanFailureToken(exact120); got != exact120 {
		t.Fatalf("cleanFailureToken(120) = %q", got)
	}
	if got := cleanFailureToken(exact120 + "b"); got != exact120+"…" {
		t.Fatalf("cleanFailureToken(121) = %q", got)
	}

	// Expired buckets are evicted when a new key is observed after window expiry.
	later := now.Add(time.Minute)
	w.observe(later, "node", "laptop", 1, "err")
	if _, stillThere := w.buckets[failureKey{category: "node", subject: "phone"}]; stillThere {
		t.Fatalf("expired bucket was not evicted: %+v", w.buckets)
	}

	joinedReq := engine.Request{
		Messages: []dialog.Message{
			dialog.TextMessage(dialog.User, "[notice]\n[observation: node/phone] 1 failure."),
			dialog.TextMessage(dialog.User, "also check laptop"),
		},
	}
	if !isObservationRequest(joinedReq) {
		t.Fatal("isObservationRequest should detect observation notice before joined user message")
	}
	if !isTokenNoticeRequest(joinedReq) {
		t.Fatal("isTokenNoticeRequest should detect notice before joined user message")
	}
	if !isTokenNoticeRequest(engine.Request{
		Messages: []dialog.Message{
			dialog.TextMessage(dialog.User, "[owner language: ru]\n[token watchdog] Abnormal token usage"),
			dialog.TextMessage(dialog.User, "joined owner follow-up"),
		},
	}) {
		t.Fatal("isTokenNoticeRequest should detect token watchdog notice before joined user message")
	}
	for _, nonNotice := range []engine.Request{
		{},
		{Messages: []dialog.Message{
			dialog.TextMessage(dialog.User, "[notice]\n[token watchdog] old"),
			dialog.TextMessage(dialog.Assistant, "NO_REPLY"),
			dialog.TextMessage(dialog.User, "[channel: telegram, modality: text]\nhello"),
		}},
		{Messages: []dialog.Message{
			dialog.TextMessage(dialog.User, "[notice]\n[token watchdog] failed"),
			dialog.TextMessage(dialog.User, "[the turn of the message above failed before it produced an answer: timeout]"),
			dialog.TextMessage(dialog.User, "[owner language: ru]\n[channel: telegram, modality: text]\n[token watchdog] check"),
		}},
		{Messages: []dialog.Message{dialog.TextMessage(dialog.User, "   ")}},
	} {
		if isTokenNoticeRequest(nonNotice) {
			t.Fatalf("isTokenNoticeRequest(%+v) = true, want false", nonNotice)
		}
	}
	baseCtx := t.Context()
	if got := withTurnKind(baseCtx, ""); got != baseCtx || turnKindFromContext(got) != "" {
		t.Fatalf("withTurnKind(empty) changed ctx or returned non-empty kind %q", turnKindFromContext(got))
	}
	noticeReq := engine.Request{Messages: []dialog.Message{dialog.TextMessage(dialog.User, "[notice]\nhi")}}
	if !isTokenWatchdogSuppressed(baseCtx, noticeReq) {
		t.Fatal("expected fallback request detection when turnKind is absent")
	}
	if isTokenWatchdogSuppressed(withTurnKind(baseCtx, "message"), noticeReq) {
		t.Fatal("authoritative non-notice turnKind must override message text")
	}
	if !isTokenWatchdogSuppressed(withTurnKind(baseCtx, "notice"), engine.Request{}) {
		t.Fatal("authoritative notice turnKind must suppress even with empty request")
	}

	// Default Collector allocates no MeterProvider or ManualReader.
	defaultCol, err := New(Config{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatalf("default New: %v", err)
	}
	if defaultCol.mp != nil {
		t.Fatal("default Collector should not allocate MeterProvider when ExternalMeterProvider is nil")
	}
	if shutErr := defaultCol.Shutdown(t.Context()); shutErr != nil {
		t.Errorf("defaultCol Shutdown: %v", shutErr)
	}

	reader := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(reader))
	var gotAlerts []FailureAlert
	col, err := New(Config{
		Now:                   func() time.Time { return now },
		ExternalMeterProvider: mp,
		OnFailureAlert: func(_ context.Context, a FailureAlert) {
			gotAlerts = append(gotAlerts, a)
		},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()
	_ = col.RecordNodeError(t.Context(), "  ", "mic error")
	_, done := col.RecordTriggerFire(t.Context(), "trigger", " ", " ")
	done(errors.New("trig err"))
	if len(gotAlerts) != 2 || gotAlerts[0].Subject != "unknown" || gotAlerts[0].WindowSeconds != 900 || gotAlerts[1].Subject != "unknown" {
		t.Fatalf("default alerts = %+v, want unknown subjects and 900s default window", gotAlerts)
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatalf("Collect: %v", err)
	}
	var found int64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == "duq.failure_alerts" {
				sum, ok := m.Data.(metricdata.Sum[int64])
				if !ok {
					t.Fatalf("duq.failure_alerts data = %T, want Sum[int64]", m.Data)
				}
				for _, dp := range sum.DataPoints {
					found += dp.Value
				}
			}
		}
	}
	if found != 2 {
		t.Fatalf("duq.failure_alerts metric sum = %d, want 2", found)
	}
}
