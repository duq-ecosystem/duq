package telemetry

import (
	"cmp"
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const (
	defaultRetentionDays   = 14
	defaultQueueSize       = 1024
	defaultBatchSize       = 64
	defaultFlushInterval   = 2 * time.Second
	defaultPruneCooldown   = time.Hour
	defaultPruneBatchLimit = 1000
	defaultFlushTimeout    = 10 * time.Second
	maxPruneBatchesPerPass = 10
)

// SpanEventRecord represents a sanitized OpenTelemetry span event stored with a span.
type SpanEventRecord struct {
	Name       string            `json:"name"`
	Time       string            `json:"time"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// SpanRecord is one sanitized span persisted in telemetry_spans.
type SpanRecord struct {
	TraceID      string
	SpanID       string
	ParentSpanID string
	Service      string
	Name         string
	Kind         string
	Turn         int64
	StartedAt    time.Time
	DurationMs   int64
	Status       string
	Error        string
	Attributes   map[string]string
	Events       []SpanEventRecord
}

// UsageRecord is one model invocation usage row persisted in telemetry_usage.
type UsageRecord struct {
	At                  time.Time
	TraceID             string
	SpanID              string
	Turn                int64
	Task                string
	Engine              string
	Model               string
	Level               string
	InputTokens         int64
	OutputTokens        int64
	CacheReadTokens     int64
	CacheCreationTokens int64
	ReasoningTokens     int64
	UsageState          string
	DurationMs          int64
	Status              string
	Error               string
}

// UsageItem is the JSON-friendly view of one persisted usage record returned in trace results.
type UsageItem struct {
	At                  string `json:"at"`
	TraceID             string `json:"trace_id,omitempty"`
	SpanID              string `json:"span_id,omitempty"`
	Turn                int64  `json:"turn,omitempty"`
	Task                string `json:"task"`
	Engine              string `json:"engine"`
	Model               string `json:"model,omitempty"`
	Level               string `json:"level"`
	InputTokens         int64  `json:"input_tokens"`
	OutputTokens        int64  `json:"output_tokens"`
	CacheReadTokens     int64  `json:"cache_read_tokens"`
	CacheCreationTokens int64  `json:"cache_creation_tokens"`
	ReasoningTokens     int64  `json:"reasoning_tokens"`
	UsageState          string `json:"usage_state,omitempty"`
	DurationMs          int64  `json:"duration_ms"`
	Status              string `json:"status"`
	Error               string `json:"error,omitempty"`
}

// SpanQuery bounds a persistent span lookup.
type SpanQuery struct {
	Since      time.Time
	ErrorsOnly bool
	Limit      int
}

// TaskStats aggregates persistent token usage and latency statistics for one invocation task.
type TaskStats struct {
	Task                  string `json:"task"`
	Calls                 int64  `json:"calls"`
	Errors                int64  `json:"errors"`
	InputTokens           int64  `json:"input_tokens"`
	OutputTokens          int64  `json:"output_tokens"`
	CacheReadTokens       int64  `json:"cache_read_tokens"`
	CacheCreationTokens   int64  `json:"cache_creation_tokens"`
	ReasoningTokens       int64  `json:"reasoning_tokens"`
	UsageUnavailableCount int64  `json:"usage_unavailable_count"`
	AvgDurationMs         int64  `json:"avg_duration_ms"`
	P95DurationMs         int64  `json:"p95_duration_ms"`
	MaxDurationMs         int64  `json:"max_duration_ms"`
}

// UsageAggregate combines window-scoped totals, engine breakdowns, and task breakdowns from telemetry_usage.
type UsageAggregate struct {
	Tokens  TokenStats
	Engines []EngineStats
	Tasks   []TaskStats
}

// Writer persists batches of telemetry spans and usage records and prunes expired rows.
type Writer interface {
	WriteSpans(ctx context.Context, spans []SpanRecord) error
	WriteUsage(ctx context.Context, rows []UsageRecord) error
	PurgeBefore(ctx context.Context, cutoff time.Time, batchLimit int) (int64, error)
}

// Reader queries persisted telemetry spans, tool latency percentiles, usage aggregates, and full traces.
type Reader interface {
	Spans(ctx context.Context, q SpanQuery) ([]SpanItem, error)
	ToolStats(ctx context.Context, since time.Time) ([]ToolStats, error)
	UsageSummary(ctx context.Context, since time.Time) (UsageAggregate, error)
	Trace(ctx context.Context, traceID string, turn int64) ([]SpanItem, []UsageItem, error)
}

// BatchConfig configures a non-blocking BatchExporter.
type BatchConfig struct {
	Writer          Writer
	Now             func() time.Time
	QueueSize       int
	BatchSize       int
	FlushInterval   time.Duration
	Retention       time.Duration
	PruneCooldown   time.Duration
	PruneBatchLimit int
	OnDrop          func(kind string, count int64)
}

type flushRequest struct {
	deadline time.Time
	hasDL    bool
	done     chan error
}

// BatchExporter buffers spans and usage rows in bounded queues, flushes them asynchronously to a Writer, tracks drops,
// and triggers bounded opportunistic TTL pruning with a cooldown.
type BatchExporter struct {
	writer          Writer
	now             func() time.Time
	onDrop          func(kind string, count int64)
	batchSize       int
	flushInterval   time.Duration
	retention       time.Duration
	pruneCooldown   time.Duration
	pruneBatchLimit int

	spanCh  chan SpanRecord
	usageCh chan UsageRecord
	wakeCh  chan struct{}
	forceCh chan flushRequest
	stopCh  chan struct{}
	doneCh  chan struct{}

	droppedSpans atomic.Int64
	droppedUsage atomic.Int64

	drainCtx atomic.Pointer[context.Context]
	mu       sync.RWMutex
	closed   bool
	drainErr error

	lastPrune time.Time
	prunedAny bool
}

// NewBatchExporter starts a background BatchExporter writing to cfg.Writer.
func NewBatchExporter(cfg BatchConfig) (*BatchExporter, error) {
	if cfg.Writer == nil {
		return nil, errors.New("telemetry: nil writer")
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	queueSize := cfg.QueueSize
	if queueSize <= 0 {
		queueSize = defaultQueueSize
	}
	batchSize := cfg.BatchSize
	if batchSize <= 0 {
		batchSize = defaultBatchSize
	}
	flushInterval := cfg.FlushInterval
	if flushInterval <= 0 {
		flushInterval = defaultFlushInterval
	}
	pruneCooldown := cfg.PruneCooldown
	if pruneCooldown <= 0 {
		pruneCooldown = defaultPruneCooldown
	}
	pruneBatchLimit := cfg.PruneBatchLimit
	if pruneBatchLimit <= 0 {
		pruneBatchLimit = defaultPruneBatchLimit
	}
	b := &BatchExporter{
		writer:          cfg.Writer,
		now:             nowFn,
		onDrop:          cfg.OnDrop,
		batchSize:       batchSize,
		flushInterval:   flushInterval,
		retention:       cfg.Retention,
		pruneCooldown:   pruneCooldown,
		pruneBatchLimit: pruneBatchLimit,
		spanCh:          make(chan SpanRecord, queueSize),
		usageCh:         make(chan UsageRecord, queueSize),
		wakeCh:          make(chan struct{}, 1),
		forceCh:         make(chan flushRequest),
		stopCh:          make(chan struct{}),
		doneCh:          make(chan struct{}),
	}
	go b.run()
	return b, nil
}

// OnStart implements sdktrace.SpanProcessor.
func (b *BatchExporter) OnStart(context.Context, sdktrace.ReadWriteSpan) {}

// OnEnd enqueues a completed span without blocking.
func (b *BatchExporter) OnEnd(s sdktrace.ReadOnlySpan) {
	if b == nil || s == nil {
		return
	}
	b.EnqueueSpan(convertSpanRecord(s))
}

func (b *BatchExporter) addDroppedSpans(n int64) {
	b.droppedSpans.Add(n)
	if b.onDrop != nil {
		b.onDrop("spans", n)
	}
}

func (b *BatchExporter) addDroppedUsage(n int64) {
	b.droppedUsage.Add(n)
	if b.onDrop != nil {
		b.onDrop("usage", n)
	}
}

// EnqueueSpan queues rec for asynchronous batch export. Full or closed queues drop immediately and increment DroppedSpans.
func (b *BatchExporter) EnqueueSpan(rec SpanRecord) {
	if b == nil {
		return
	}
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		b.addDroppedSpans(1)
		return
	}
	select {
	case b.spanCh <- rec:
		if len(b.spanCh) >= b.batchSize {
			b.nudge()
		}
	default:
		b.addDroppedSpans(1)
	}
	b.mu.RUnlock()
}

// EnqueueUsage queues rec for asynchronous batch export. Full or closed queues drop immediately and increment DroppedUsage.
func (b *BatchExporter) EnqueueUsage(rec UsageRecord) {
	if b == nil {
		return
	}
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		b.addDroppedUsage(1)
		return
	}
	select {
	case b.usageCh <- rec:
		if len(b.usageCh) >= b.batchSize {
			b.nudge()
		}
	default:
		b.addDroppedUsage(1)
	}
	b.mu.RUnlock()
}

// DroppedSpans returns the total number of spans dropped due to a full or closed queue.
func (b *BatchExporter) DroppedSpans() int64 {
	if b == nil {
		return 0
	}
	return b.droppedSpans.Load()
}

// DroppedUsage returns the total number of usage records dropped due to a full or closed queue.
func (b *BatchExporter) DroppedUsage() int64 {
	if b == nil {
		return 0
	}
	return b.droppedUsage.Load()
}

// Flush synchronously drains all currently queued spans and usage rows to the Writer before returning or until ctx is done.
func (b *BatchExporter) Flush(ctx context.Context) error {
	if b == nil {
		return nil
	}
	b.mu.RLock()
	closed := b.closed
	b.mu.RUnlock()
	if closed {
		return b.waitDrain(ctx)
	}
	dl, hasDL := ctx.Deadline()
	req := flushRequest{deadline: dl, hasDL: hasDL, done: make(chan error, 1)}
	select {
	case b.forceCh <- req:
	case <-b.stopCh:
		return b.waitDrain(ctx)
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-req.done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ForceFlush drains all currently queued spans and usage rows to the Writer.
func (b *BatchExporter) ForceFlush(ctx context.Context) error {
	return b.Flush(ctx)
}

func (b *BatchExporter) waitDrain(ctx context.Context) error {
	select {
	case <-b.doneCh:
		b.mu.RLock()
		err := b.drainErr
		b.mu.RUnlock()
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Shutdown stops accepting new records and drains queued spans and usage rows within ctx.
func (b *BatchExporter) Shutdown(ctx context.Context) error {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	if !b.closed {
		b.closed = true
		dctx := ctx
		b.drainCtx.Store(&dctx)
		close(b.stopCh)
	}
	b.mu.Unlock()
	select {
	case <-b.doneCh:
		b.mu.RLock()
		err := b.drainErr
		b.mu.RUnlock()
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *BatchExporter) nudge() {
	select {
	case b.wakeCh <- struct{}{}:
	default:
	}
}

func (b *BatchExporter) run() {
	defer close(b.doneCh)
	stopCtx, stopCancel := context.WithCancel(context.Background())
	defer stopCancel()
	go func() {
		<-b.stopCh
		stopCancel()
	}()

	b.maybePrune(stopCtx)
	for {
		waitCtx, waitCancel := context.WithTimeout(stopCtx, b.flushInterval)
		select {
		case <-b.stopCh:
			waitCancel()
			dctx := context.Background()
			if p := b.drainCtx.Load(); p != nil && *p != nil {
				dctx = *p
			}
			err := b.flushAll(dctx, true)
			b.mu.Lock()
			b.drainErr = err
			b.mu.Unlock()
			return
		case req := <-b.forceCh:
			waitCancel()
			fctx, fcancel := contextFromDeadline(req.deadline, req.hasDL)
			req.done <- b.flushAll(fctx, false)
			fcancel()
		case <-b.wakeCh:
			waitCancel()
			b.flushTimed(stopCtx)
		case <-waitCtx.Done():
			waitCancel()
			if stopCtx.Err() == nil {
				b.flushTimed(stopCtx)
			}
		}
	}
}

func contextFromDeadline(dl time.Time, hasDL bool) (context.Context, context.CancelFunc) {
	if hasDL {
		return context.WithDeadline(context.Background(), dl)
	}
	return context.WithTimeout(context.Background(), defaultFlushTimeout)
}

func (b *BatchExporter) flushTimed(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, defaultFlushTimeout)
	defer cancel()
	_ = b.flushAll(ctx, false) //nolint:errcheck // failed batches are already counted in dropped_* and retried next flush.
	b.maybePrune(ctx)
}

func (b *BatchExporter) flushAll(ctx context.Context, dropOnTimeout bool) error {
	var errs []error
	for {
		if ctx.Err() != nil {
			if dropOnTimeout {
				b.dropRemaining()
			}
			errs = append(errs, ctx.Err())
			break
		}
		spans := b.drainSpans(b.batchSize)
		usage := b.drainUsage(b.batchSize)
		if len(spans) == 0 && len(usage) == 0 {
			break
		}
		if len(spans) > 0 {
			if err := b.writer.WriteSpans(ctx, spans); err != nil {
				b.addDroppedSpans(int64(len(spans)))
				errs = append(errs, err)
			}
		}
		if len(usage) > 0 {
			if err := b.writer.WriteUsage(ctx, usage); err != nil {
				b.addDroppedUsage(int64(len(usage)))
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (b *BatchExporter) dropRemaining() {
	for draining := true; draining; {
		select {
		case <-b.spanCh:
			b.addDroppedSpans(1)
		default:
			draining = false
		}
	}
	for draining := true; draining; {
		select {
		case <-b.usageCh:
			b.addDroppedUsage(1)
		default:
			draining = false
		}
	}
}

func (b *BatchExporter) drainSpans(limit int) []SpanRecord {
	var out []SpanRecord
	for range limit {
		select {
		case rec := <-b.spanCh:
			out = append(out, rec)
		default:
			return out
		}
	}
	return out
}

func (b *BatchExporter) drainUsage(limit int) []UsageRecord {
	var out []UsageRecord
	for range limit {
		select {
		case rec := <-b.usageCh:
			out = append(out, rec)
		default:
			return out
		}
	}
	return out
}

func (b *BatchExporter) maybePrune(ctx context.Context) {
	if b.retention <= 0 || ctx.Err() != nil {
		return
	}
	now := b.now().UTC()
	if b.prunedAny && now.Sub(b.lastPrune) < b.pruneCooldown {
		return
	}
	b.prunedAny = true
	b.lastPrune = now
	cutoff := now.Add(-b.retention)
	for range maxPruneBatchesPerPass {
		deleted, err := b.writer.PurgeBefore(ctx, cutoff, b.pruneBatchLimit)
		if err != nil || deleted < int64(b.pruneBatchLimit) || ctx.Err() != nil {
			return
		}
	}
}

func convertSpanRecord(s sdktrace.ReadOnlySpan) SpanRecord {
	item := convertSpan(s)
	service := "duq"
	if res := s.Resource(); res != nil {
		for _, a := range res.Attributes() {
			if a.Key == attribute.Key("service.name") && a.Value.AsString() != "" {
				service = a.Value.AsString()
				break
			}
		}
	}
	return SpanRecord{
		TraceID:      item.TraceID,
		SpanID:       item.SpanID,
		ParentSpanID: item.ParentSpanID,
		Service:      service,
		Name:         item.Name,
		Kind:         cmp.Or(item.Kind, s.SpanKind().String()),
		Turn:         item.Turn,
		StartedAt:    s.StartTime().UTC(),
		DurationMs:   item.DurationMs,
		Status:       item.Status,
		Error:        item.Error,
		Attributes:   item.Attributes,
		Events:       item.Events,
	}
}

func convertSpanEvents(in []sdktrace.Event) []SpanEventRecord {
	if len(in) == 0 {
		return nil
	}
	out := make([]SpanEventRecord, len(in))
	for i, ev := range in {
		var attrs map[string]string
		if len(ev.Attributes) > 0 {
			attrs = make(map[string]string, len(ev.Attributes))
			for _, a := range ev.Attributes {
				attrs[string(a.Key)] = a.Value.String()
			}
		}
		out[i] = SpanEventRecord{
			Name:       ev.Name,
			Time:       ev.Time.UTC().Format(time.RFC3339Nano),
			Attributes: attrs,
		}
	}
	return out
}

func parseTurnAttr(attrs map[string]string) int64 {
	raw, ok := attrs["duq.turn"]
	if !ok || raw == "" {
		return 0
	}
	turn, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || turn <= 0 {
		return 0
	}
	return turn
}

func spanStatus(s sdktrace.ReadOnlySpan) (status, errMsg string) {
	if st := s.Status(); st.Code == codes.Error {
		return "error", st.Description
	}
	return "ok", ""
}
