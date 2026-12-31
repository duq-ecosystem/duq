package telemetry

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

const (
	// DefaultTokenWarnThreshold is the rolling-window effective token threshold (1x milestone) for Duq engine steps.
	DefaultTokenWarnThreshold int64 = 1_000_000
	// DefaultTokenWarnWindow is the rolling time window over which engine step tokens are accumulated.
	DefaultTokenWarnWindow time.Duration = 15 * time.Minute
	// DefaultFailureWarnWindow is the rolling time window over which operational failures are accumulated.
	DefaultFailureWarnWindow time.Duration = 15 * time.Minute
	// DefaultToolFailureThreshold is the rolling-window 1x failure threshold for operational tool/connector errors.
	DefaultToolFailureThreshold int64 = 3
	maxFailureErrorBytes        int   = 240
	maxFailureTokenBytes        int   = 120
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
		incCounter(ctx, c.tokenAlerts, metric.WithAttributes(
			attribute.String("gen_ai.system", engineName),
			attribute.String("duq.model.level", level),
		))
	}
	return alert, fn, fired
}

// FailureAlert describes an exponential rolling-window operational failure milestone detected by Collector.
type FailureAlert struct {
	Category      string `json:"category"`
	Subject       string `json:"subject"`
	Count         int64  `json:"count"`
	Threshold     int64  `json:"threshold"`
	Multiplier    int64  `json:"multiplier"`
	WindowSeconds int64  `json:"window_seconds"`
	LastError     string `json:"last_error"`
}

// FailureAlertFunc receives non-destructive operational failure alerts emitted by Collector.
type FailureAlertFunc func(ctx context.Context, alert FailureAlert)

// FormatNotice formats a single-line owner-facing observation notice suitable for Agent.Notify.
func (a FailureAlert) FormatNotice() string {
	cat := cleanFailureToken(a.Category)
	subj := cleanFailureToken(a.Subject)
	cleaned := cleanFailureError(a.LastError)
	if cleaned == "" {
		return fmt.Sprintf(
			"[observation: %s/%s] %d operational failure(s) (%dx threshold %d) in %ds.",
			cat, subj, a.Count, a.Multiplier, a.Threshold, a.WindowSeconds,
		)
	}
	return fmt.Sprintf(
		"[observation: %s/%s] %d operational failure(s) (%dx threshold %d) in %ds; latest error: %q.",
		cat, subj, a.Count, a.Multiplier, a.Threshold, a.WindowSeconds, cleaned,
	)
}

func cleanFailureToken(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case r == '[' || r == ']':
			b.WriteByte('_')
		case r < 0x20 || r == 0x7f:
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	s := strings.TrimSpace(b.String())
	if s == "" {
		return "unknown"
	}
	if len(s) > maxFailureTokenBytes {
		return strings.ToValidUTF8(s[:maxFailureTokenBytes], "") + "…"
	}
	return s
}

func cleanFailureError(msg string) string {
	s := strings.TrimSpace(msg)
	if len(s) <= maxFailureErrorBytes {
		return s
	}
	return strings.ToValidUTF8(s[:maxFailureErrorBytes], "") + "…"
}

type failureKey struct {
	category string
	subject  string
}

type failureBucket struct {
	windowStart time.Time
	nextMult    int64
	count       int64
}

type failureWatchdog struct {
	toolThreshold int64
	window        time.Duration
	buckets       map[failureKey]*failureBucket
}

func newFailureWatchdog(toolThreshold int64, window time.Duration) failureWatchdog {
	if toolThreshold <= 0 {
		toolThreshold = DefaultToolFailureThreshold
	}
	if window <= 0 {
		window = DefaultFailureWarnWindow
	}
	return failureWatchdog{
		toolThreshold: toolThreshold,
		window:        window,
		buckets:       make(map[failureKey]*failureBucket),
	}
}

func (w *failureWatchdog) observe(now time.Time, category, subject string, threshold int64, lastErr string) (FailureAlert, bool) {
	if threshold <= 0 {
		threshold = w.toolThreshold
		if threshold <= 0 {
			threshold = DefaultToolFailureThreshold
		}
	}
	if w.buckets == nil {
		w.buckets = make(map[failureKey]*failureBucket)
	}
	key := failureKey{category: category, subject: subject}
	b, ok := w.buckets[key]
	if !ok {
		for k, existing := range w.buckets {
			if now.Sub(existing.windowStart) >= w.window {
				delete(w.buckets, k)
			}
		}
		b = &failureBucket{nextMult: 1}
		w.buckets[key] = b
	}
	if b.count == 0 || now.Sub(b.windowStart) >= w.window {
		b.windowStart = now
		b.nextMult = 1
		b.count = 0
	}
	b.count++
	if b.count < threshold*b.nextMult {
		return FailureAlert{}, false
	}
	mult := b.nextMult
	b.nextMult = mult * 2
	return FailureAlert{
		Category:      category,
		Subject:       subject,
		Count:         b.count,
		Threshold:     threshold,
		Multiplier:    mult,
		WindowSeconds: int64(w.window / time.Second),
		LastError:     lastErr,
	}, true
}

// SetFailureAlert registers or replaces the non-destructive operational failure alert callback.
func (c *Collector) SetFailureAlert(fn FailureAlertFunc) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.onFailureAlert = fn
	c.mu.Unlock()
}

func (c *Collector) emitFailureAlert(ctx context.Context, span trace.Span, category, subject string, threshold int64, lastErr string) {
	if ctx.Err() != nil || isObservationSuppressed(ctx) {
		return
	}
	now := c.now().UTC()
	c.mu.Lock()
	alert, fired := c.failures.observe(now, category, subject, threshold, lastErr)
	fn := c.onFailureAlert
	c.mu.Unlock()
	if !fired {
		return
	}
	incCounter(ctx, c.failureAlerts, metric.WithAttributes(
		attribute.String("duq.failure.category", category),
		attribute.String("duq.failure.subject", subject),
	))
	span.SetAttributes(attribute.Int64("duq.failure_alert.multiplier", alert.Multiplier))
	if fn != nil {
		fn(ctx, alert)
	}
}

type observationSuppressedKey struct{}

func withObservationSuppressed(ctx context.Context) context.Context {
	return context.WithValue(ctx, observationSuppressedKey{}, true)
}

func isObservationSuppressed(ctx context.Context) bool {
	v, ok := ctx.Value(observationSuppressedKey{}).(bool)
	return ok && v
}

func isObservationRequest(req engine.Request) bool {
	for i := len(req.Messages) - 1; i >= 0; i-- {
		m := req.Messages[i]
		if m.Role != dialog.User {
			return false
		}
		txt := m.Text()
		if strings.HasPrefix(txt, "[the turn of the message above failed ") {
			return false
		}
		if isObservationNoticeText(txt) {
			return true
		}
	}
	return false
}

func isObservationNoticeText(txt string) bool {
	rest := strings.TrimSpace(txt)
	for rest != "" {
		line, after, _ := strings.Cut(rest, "\n")
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "[observation: "):
			return true
		case line == "[notice]", strings.HasPrefix(line, "[owner language: "):
			rest = after
		default:
			return false
		}
	}
	return false
}

func isTokenWatchdogSuppressed(ctx context.Context, req engine.Request) bool {
	if kind := turnKindFromContext(ctx); kind != "" {
		return kind == "notice"
	}
	return isTokenNoticeRequest(req)
}

func isTokenNoticeRequest(req engine.Request) bool {
	for i := len(req.Messages) - 1; i >= 0; i-- {
		m := req.Messages[i]
		if m.Role != dialog.User {
			return false
		}
		txt := m.Text()
		if strings.HasPrefix(txt, "[the turn of the message above failed ") {
			return false
		}
		if isTokenNoticeText(txt) {
			return true
		}
	}
	return false
}

func isTokenNoticeText(txt string) bool {
	rest := strings.TrimSpace(txt)
	for rest != "" {
		line, after, _ := strings.Cut(rest, "\n")
		line = strings.TrimSpace(line)
		switch {
		case line == "[notice]",
			strings.HasPrefix(line, "[token watchdog] "),
			strings.HasPrefix(line, "[observation: "):
			return true
		case strings.HasPrefix(line, "[owner language: "):
			rest = after
		default:
			return false
		}
	}
	return false
}
