package telemetry

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	// DefaultTokenWarnThreshold is the rolling-window effective token threshold (1x milestone) for Duq engine steps.
	DefaultTokenWarnThreshold int64 = 200_000
	// DefaultTokenWarnWindow is the rolling time window over which engine step tokens are accumulated.
	DefaultTokenWarnWindow = 15 * time.Minute
)

// TokenAlert describes an exponential rolling-window token burn anomaly detected across Duq engine steps.
type TokenAlert struct {
	Engine          string `json:"engine"`
	Level           string `json:"level"`
	EffectiveTokens int64  `json:"effective_tokens"`
	Threshold       int64  `json:"threshold"`
	Multiplier      int64  `json:"multiplier"`
	InputTokens     int64  `json:"input_tokens"`
	OutputTokens    int64  `json:"output_tokens"`
	CacheReadTokens int64  `json:"cache_read_tokens"`
	Steps           int64  `json:"steps"`
	WindowSeconds   int64  `json:"window_seconds"`
}

// TokenAlertFunc receives non-destructive token anomaly alerts emitted by Collector.
type TokenAlertFunc func(ctx context.Context, alert TokenAlert)

// FormatNotice formats a concise owner-facing notice suitable for Agent.Notify.
func (a TokenAlert) FormatNotice() string {
	return fmt.Sprintf(
		"[token watchdog] Abnormal token usage on engine %s (%s): %d effective tokens (%dx threshold %d) across %d steps in %ds (input=%d, output=%d, cache_read=%d).",
		a.Engine, a.Level, a.EffectiveTokens, a.Multiplier, a.Threshold, a.Steps, a.WindowSeconds,
		a.InputTokens, a.OutputTokens, a.CacheReadTokens,
	)
}

// EffectiveStepTokens computes effective quota tokens where input includes cache-read tokens:
// max(input-cache, 0) + output + cache/10.
func EffectiveStepTokens(input, output, cache int64) int64 {
	uncached := input - cache
	if uncached < 0 {
		uncached = 0
	}
	return uncached + output + cache/10
}

type watchdogKey struct {
	engine string
	level  string
}

type tokenBucket struct {
	windowStart time.Time
	nextMult    int64
	effective   int64
	input       int64
	output      int64
	cache       int64
	steps       int64
}

type tokenWatchdog struct {
	threshold int64
	window    time.Duration
	buckets   map[watchdogKey]*tokenBucket
}

func newTokenWatchdog(threshold int64, window time.Duration) tokenWatchdog {
	if threshold <= 0 {
		threshold = DefaultTokenWarnThreshold
	}
	if window <= 0 {
		window = DefaultTokenWarnWindow
	}
	return tokenWatchdog{
		threshold: threshold,
		window:    window,
		buckets:   make(map[watchdogKey]*tokenBucket),
	}
}

func (w *tokenWatchdog) observe(now time.Time, engineName, level string, in, out, cache int64) (TokenAlert, bool) {
	eff := EffectiveStepTokens(in, out, cache)
	if eff <= 0 {
		return TokenAlert{}, false
	}
	if w.buckets == nil {
		w.buckets = make(map[watchdogKey]*tokenBucket)
	}
	key := watchdogKey{engine: engineName, level: level}
	b, ok := w.buckets[key]
	if !ok {
		b = &tokenBucket{nextMult: 1}
		w.buckets[key] = b
	}
	if b.steps == 0 || now.Sub(b.windowStart) >= w.window {
		b.windowStart = now
		b.nextMult = 1
		b.effective = 0
		b.input = 0
		b.output = 0
		b.cache = 0
		b.steps = 0
	}
	b.effective += eff
	b.input += in
	b.output += out
	b.cache += cache
	b.steps++
	if b.effective < w.threshold*b.nextMult {
		return TokenAlert{}, false
	}
	mult := b.nextMult
	for b.effective >= w.threshold*(mult*2) {
		mult *= 2
	}
	b.nextMult = mult * 2
	return TokenAlert{
		Engine:          engineName,
		Level:           level,
		EffectiveTokens: b.effective,
		Threshold:       w.threshold,
		Multiplier:      mult,
		InputTokens:     b.input,
		OutputTokens:    b.output,
		CacheReadTokens: b.cache,
		Steps:           b.steps,
		WindowSeconds:   int64(w.window / time.Second),
	}, true
}

// SetTokenAlert registers or replaces the non-destructive token anomaly alert callback.
func (c *Collector) SetTokenAlert(fn TokenAlertFunc) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.onTokenAlert = fn
	c.mu.Unlock()
}

func (c *Collector) observeStepTokens(ctx context.Context, engineName, level string, in, out, cache int64) (TokenAlert, TokenAlertFunc, bool) {
	now := c.now().UTC()
	c.mu.Lock()
	alert, fired := c.watchdog.observe(now, engineName, level, in, out, cache)
	fn := c.onTokenAlert
	c.mu.Unlock()
	if fired {
		c.tokenAlerts.Add(ctx, 1, metric.WithAttributes(
			attribute.String("gen_ai.system", engineName),
			attribute.String("duq.model.level", level),
		))
	}
	return alert, fn, fired
}
