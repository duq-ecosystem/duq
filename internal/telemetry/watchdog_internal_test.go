package telemetry

import (
	"testing"
	"time"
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
