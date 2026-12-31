// Package telemetry instruments Duq with OpenTelemetry traces, optional OTLP export, log correlation (A-19),
// secret/media masking, persistent Postgres telemetry support, and operational snapshots.
package telemetry

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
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
	ServiceName           string
	Records               journal.Records
	Inspect               func(journal.Turn) TurnRecord
	Writer                Writer
	Reader                Reader
	ExternalSpanExporter  sdktrace.SpanExporter
	ExternalMeterProvider *sdkmetric.MeterProvider
	RetentionDays         int
	QueueSize             int
	BatchSize             int
	FlushInterval         time.Duration
	PruneCooldown         time.Duration
	PruneBatchLimit       int
	Now                   func() time.Time
	SpanCapacity          int
	ResultLimit           int
	TokenWarnThreshold    int64
	TokenWarnWindow       time.Duration
	OnTokenAlert          TokenAlertFunc
	FailureWarnWindow     time.Duration
	ToolFailureThreshold  int64
	OnFailureAlert        FailureAlertFunc
}

// Collector owns an isolated OpenTelemetry TracerProvider behind MaskingSpanProcessor, optional external OTLP
// span/metric providers, an optional non-blocking BatchExporter, a bounded span ring buffer, and live sub-step stats.
type Collector struct {
	records     journal.Records
	inspect     func(journal.Turn) TurnRecord
	reader      Reader
	batch       *BatchExporter
	now         func() time.Time
	startedAt   time.Time
	resultLimit int

	tp     *sdktrace.TracerProvider
	mp     *sdkmetric.MeterProvider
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
	telemetryDrops metric.Int64Counter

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
	p95DurationMs   int64
	maxDurationMs   int64
	durations       []int64
}

// New creates an isolated telemetry Collector with MaskingSpanProcessor ahead of every exporter and the ring buffer.
// No default ManualReader or MeterProvider is allocated unless ExternalMeterProvider is supplied.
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
	c := &Collector{
		records:        cfg.Records,
		inspect:        cfg.Inspect,
		reader:         cfg.Reader,
		now:            nowFn,
		startedAt:      nowFn().UTC(),
		resultLimit:    resultLimit,
		mp:             cfg.ExternalMeterProvider,
		ring:           ring,
		watchdog:       newTokenWatchdog(cfg.TokenWarnThreshold, cfg.TokenWarnWindow),
		onTokenAlert:   cfg.OnTokenAlert,
		failures:       newFailureWatchdog(cfg.ToolFailureThreshold, cfg.FailureWarnWindow),
		onFailureAlert: cfg.OnFailureAlert,
		engineSamples:  make([]engineSample, maxLiveSamples),
		toolSamples:    make([]toolSample, maxLiveSamples),
	}
	if c.mp != nil {
		if err := c.initMetrics(c.mp.Meter("duq")); err != nil {
			return nil, err
		}
	}
	batch, downstream, err := buildSpanProcessors(cfg, ring, nowFn, c.recordTelemetryDrop)
	if err != nil {
		return nil, err
	}
	res := resource.NewSchemaless(attribute.String("service.name", cmp.Or(cfg.ServiceName, "duq")))
	c.batch = batch
	c.tp = sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithSpanProcessor(NewMaskingSpanProcessor(downstream...)),
	)
	c.tracer = c.tp.Tracer("duq")
	return c, nil
}

func buildSpanProcessors(cfg Config, ring *spanRing, nowFn func() time.Time, onDrop func(string, int64)) (*BatchExporter, []sdktrace.SpanProcessor, error) {
	downstream := []sdktrace.SpanProcessor{ring}
	var batch *BatchExporter
	if cfg.Writer != nil {
		var err error
		batch, err = NewBatchExporter(BatchConfig{
			Writer:          cfg.Writer,
			Now:             nowFn,
			QueueSize:       cfg.QueueSize,
			BatchSize:       cfg.BatchSize,
			FlushInterval:   cfg.FlushInterval,
			Retention:       retentionDuration(cfg.RetentionDays),
			PruneCooldown:   cfg.PruneCooldown,
			PruneBatchLimit: cfg.PruneBatchLimit,
			OnDrop:          onDrop,
		})
		if err != nil {
			return nil, nil, err
		}
		downstream = append(downstream, batch)
	}
	if cfg.ExternalSpanExporter != nil {
		downstream = append(downstream, sdktrace.NewBatchSpanProcessor(cfg.ExternalSpanExporter))
	}
	return batch, downstream, nil
}

func retentionDuration(days int) time.Duration {
	if days < 0 {
		return 0
	}
	if days == 0 {
		days = defaultRetentionDays
	}
	return time.Duration(days) * 24 * time.Hour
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
	c.telemetryDrops = counter(m, "duq.telemetry.dropped", &errs)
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

func incCounter(ctx context.Context, inst metric.Int64Counter, opts ...metric.AddOption) {
	if inst != nil {
		inst.Add(ctx, 1, opts...)
	}
}

func recordHistogram(ctx context.Context, inst metric.Int64Histogram, val int64, opts ...metric.RecordOption) {
	if inst != nil {
		inst.Record(ctx, val, opts...)
	}
}

func (c *Collector) recordTelemetryDrop(kind string, count int64) {
	if c.telemetryDrops != nil {
		c.telemetryDrops.Add(context.Background(), count, metric.WithAttributes(attribute.String("duq.telemetry.kind", kind)))
	}
}

func (c *Collector) flushPending(ctx context.Context) {
	_ = c.batch.Flush(ctx) //nolint:errcheck // best-effort drain before read; failed writes update dropped_* counters.
}

// ForceFlush flushes pending spans and usage records to configured exporters.
func (c *Collector) ForceFlush(ctx context.Context) error {
	if c == nil {
		return nil
	}
	return c.tp.ForceFlush(ctx)
}

// Shutdown flushes and closes the underlying OpenTelemetry providers and batch exporter.
func (c *Collector) Shutdown(ctx context.Context) error {
	if c == nil {
		return nil
	}
	var mpErr error
	if c.mp != nil {
		mpErr = c.mp.Shutdown(ctx)
	}
	return errors.Join(c.tp.Shutdown(ctx), mpErr)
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
		st.durations = append(st.durations, s.durMs)
		if s.durMs > st.maxDurationMs {
			st.maxDurationMs = s.durMs
		}
		if s.isErr {
			st.errors++
		}
	}
	for _, st := range toolStats {
		st.p95DurationMs = percentile95(st.durations)
	}
	return engStats, toolStats
}

func percentile95(durations []int64) int64 {
	if len(durations) == 0 {
		return 0
	}
	slices.Sort(durations)
	idx := (95*len(durations) + 99) / 100
	if idx > len(durations) {
		idx = len(durations)
	}
	return durations[idx-1]
}

func (c *Collector) addTokensMetric(ctx context.Context, engineName, level string, input, output, cacheRead, cacheCreate, reasoning int64) {
	if c.engineTokens == nil {
		return
	}
	base := []attribute.KeyValue{
		attribute.String("gen_ai.system", engineName),
		attribute.String("duq.model.level", level),
	}
	for _, item := range []struct {
		typ string
		val int64
	}{
		{"input", input},
		{"output", output},
		{"cache_read", cacheRead},
		{"cache_creation", cacheCreate},
		{"reasoning", reasoning},
	} {
		if item.val > 0 {
			c.engineTokens.Add(ctx, item.val, metric.WithAttributes(append(slices.Clone(base), attribute.String("token.type", item.typ))...))
		}
	}
}
