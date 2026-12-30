// Package telemetry instruments Duq with OpenTelemetry traces, metrics, and log correlation (A-19)
// and aggregates dual-horizon operational snapshots from the journal and live process state.
package telemetry

import (
	"context"
	"errors"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/duq-ecosystem/duq/internal/journal"
)

const (
	defaultSpanCapacity = 200
	defaultResultLimit  = 16384
	maxLiveSamples      = 2048
)

// Config configures a telemetry Collector.
type Config struct {
	Records              journal.Records
	Inspect              func(journal.Turn) TurnRecord
	Now                  func() time.Time
	SpanCapacity         int
	ResultLimit          int
	TokenWarnThreshold   int64
	TokenWarnWindow      time.Duration
	OnTokenAlert         TokenAlertFunc
	FailureWarnWindow    time.Duration
	ToolFailureThreshold int64
	OnFailureAlert       FailureAlertFunc
}

// Collector owns isolated OpenTelemetry trace and metric providers, a bounded span ring buffer,
// and live sub-step execution statistics.
type Collector struct {
	records     journal.Records
	inspect     func(journal.Turn) TurnRecord
	now         func() time.Time
	startedAt   time.Time
	resultLimit int

	tp     *sdktrace.TracerProvider
	mp     *sdkmetric.MeterProvider
	reader *sdkmetric.ManualReader
	ring   *spanRing
	tracer trace.Tracer

	engineSteps    metric.Int64Counter
	engineErrors   metric.Int64Counter
	engineDuration metric.Int64Histogram
	engineTokens   metric.Int64Counter
	toolCalls      metric.Int64Counter
	toolErrors     metric.Int64Counter
	toolDuration   metric.Int64Histogram
	speechCalls    metric.Int64Counter
	speechErrors   metric.Int64Counter
	speechDuration metric.Int64Histogram
	triggerFires   metric.Int64Counter
	clientRPCs     metric.Int64Counter
	clientErrors   metric.Int64Counter
	clientDuration metric.Int64Histogram
	nodeErrors     metric.Int64Counter
	tokenAlerts    metric.Int64Counter
	failureAlerts  metric.Int64Counter

	mu             sync.Mutex
	watchdog       tokenWatchdog
	onTokenAlert   TokenAlertFunc
	failures       failureWatchdog
	onFailureAlert FailureAlertFunc
	engineSamples  []engineSample
	engineHead     int
	engineCount    int
	toolSamples    []toolSample
	toolHead       int
	toolCount      int
}

type engineKey struct {
	engine string
	level  string
}

type engineSample struct {
	at    time.Time
	key   engineKey
	durMs int64
	isErr bool
}

type toolSample struct {
	at    time.Time
	name  string
	durMs int64
	isErr bool
}

type liveEngineStat struct {
	calls           int64
	errors          int64
	totalDurationMs int64
}

type liveToolStat struct {
	calls           int64
	errors          int64
	totalDurationMs int64
	maxDurationMs   int64
}

// New creates an isolated telemetry Collector with its own TracerProvider and MeterProvider.
func New(cfg Config) (*Collector, error) {
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	spanCap := cfg.SpanCapacity
	if spanCap <= 0 {
		spanCap = defaultSpanCapacity
	}
	resultLimit := cfg.ResultLimit
	if resultLimit <= 0 {
		resultLimit = defaultResultLimit
	}
	ring := newSpanRing(spanCap)
	reader := sdkmetric.NewManualReader()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(ring))
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	c := &Collector{
		records:        cfg.Records,
		inspect:        cfg.Inspect,
		now:            nowFn,
		startedAt:      nowFn().UTC(),
		resultLimit:    resultLimit,
		tp:             tp,
		mp:             mp,
		reader:         reader,
		ring:           ring,
		tracer:         tp.Tracer("duq"),
		watchdog:       newTokenWatchdog(cfg.TokenWarnThreshold, cfg.TokenWarnWindow),
		onTokenAlert:   cfg.OnTokenAlert,
		failures:       newFailureWatchdog(cfg.ToolFailureThreshold, cfg.FailureWarnWindow),
		onFailureAlert: cfg.OnFailureAlert,
		engineSamples:  make([]engineSample, maxLiveSamples),
		toolSamples:    make([]toolSample, maxLiveSamples),
	}
	if err := c.initMetrics(mp.Meter("duq")); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Collector) initMetrics(m metric.Meter) error {
	var errs []error
	c.engineSteps = counter(m, "duq.engine.steps", &errs)
	c.engineErrors = counter(m, "duq.engine.errors", &errs)
	c.engineDuration = histogram(m, "duq.engine.step.duration_ms", &errs)
	c.engineTokens = counter(m, "duq.engine.tokens", &errs)
	c.toolCalls = counter(m, "duq.tool.calls", &errs)
	c.toolErrors = counter(m, "duq.tool.errors", &errs)
	c.toolDuration = histogram(m, "duq.tool.call.duration_ms", &errs)
	c.speechCalls = counter(m, "duq.speech.calls", &errs)
	c.speechErrors = counter(m, "duq.speech.errors", &errs)
	c.speechDuration = histogram(m, "duq.speech.duration_ms", &errs)
	c.triggerFires = counter(m, "duq.trigger.fires", &errs)
	c.clientRPCs = counter(m, "duq.client.rpcs", &errs)
	c.clientErrors = counter(m, "duq.client.errors", &errs)
	c.clientDuration = histogram(m, "duq.client.rpc.duration_ms", &errs)
	c.nodeErrors = counter(m, "duq.node.errors", &errs)
	c.tokenAlerts = counter(m, "duq.engine.token_alerts", &errs)
	c.failureAlerts = counter(m, "duq.failure_alerts", &errs)
	return errors.Join(errs...)
}

func counter(m metric.Meter, name string, errs *[]error) metric.Int64Counter {
	inst, err := m.Int64Counter(name)
	if err != nil {
		*errs = append(*errs, err)
	}
	return inst
}

func histogram(m metric.Meter, name string, errs *[]error) metric.Int64Histogram {
	inst, err := m.Int64Histogram(name)
	if err != nil {
		*errs = append(*errs, err)
	}
	return inst
}

// Shutdown flushes and closes the underlying OpenTelemetry providers.
func (c *Collector) Shutdown(ctx context.Context) error {
	if c == nil {
		return nil
	}
	return errors.Join(c.tp.Shutdown(ctx), c.mp.Shutdown(ctx))
}

func (c *Collector) recordEngineLive(engineName, level string, durMs int64, isErr bool) {
	s := engineSample{
		at:    c.now().UTC(),
		key:   engineKey{engine: engineName, level: level},
		durMs: durMs,
		isErr: isErr,
	}
	c.mu.Lock()
	c.engineSamples[c.engineHead] = s
	c.engineHead = (c.engineHead + 1) % maxLiveSamples
	if c.engineCount < maxLiveSamples {
		c.engineCount++
	}
	c.mu.Unlock()
}

func (c *Collector) recordToolLive(name string, durMs int64, isErr bool) {
	s := toolSample{
		at:    c.now().UTC(),
		name:  name,
		durMs: durMs,
		isErr: isErr,
	}
	c.mu.Lock()
	c.toolSamples[c.toolHead] = s
	c.toolHead = (c.toolHead + 1) % maxLiveSamples
	if c.toolCount < maxLiveSamples {
		c.toolCount++
	}
	c.mu.Unlock()
}

func (c *Collector) liveWindowStats(since time.Time) (map[engineKey]*liveEngineStat, map[string]*liveToolStat) {
	c.mu.Lock()
	defer c.mu.Unlock()
	engStats := make(map[engineKey]*liveEngineStat)
	for i := range c.engineCount {
		s := c.engineSamples[i]
		if s.at.Before(since) {
			continue
		}
		st := engStats[s.key]
		if st == nil {
			st = &liveEngineStat{}
			engStats[s.key] = st
		}
		st.calls++
		st.totalDurationMs += s.durMs
		if s.isErr {
			st.errors++
		}
	}
	toolStats := make(map[string]*liveToolStat)
	for i := range c.toolCount {
		s := c.toolSamples[i]
		if s.at.Before(since) {
			continue
		}
		st := toolStats[s.name]
		if st == nil {
			st = &liveToolStat{}
			toolStats[s.name] = st
		}
		st.calls++
		st.totalDurationMs += s.durMs
		if s.durMs > st.maxDurationMs {
			st.maxDurationMs = s.durMs
		}
		if s.isErr {
			st.errors++
		}
	}
	return engStats, toolStats
}

func (c *Collector) addTokensMetric(ctx context.Context, engineName, level string, input, output, cache int64) {
	base := []attribute.KeyValue{
		attribute.String("gen_ai.system", engineName),
		attribute.String("duq.model.level", level),
	}
	if input > 0 {
		c.engineTokens.Add(ctx, input, metric.WithAttributes(append(base, attribute.String("token.type", "input"))...))
	}
	if output > 0 {
		c.engineTokens.Add(ctx, output, metric.WithAttributes(append(base, attribute.String("token.type", "output"))...))
	}
	if cache > 0 {
		c.engineTokens.Add(ctx, cache, metric.WithAttributes(append(base, attribute.String("token.type", "cache_read"))...))
	}
}
