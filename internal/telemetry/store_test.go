package telemetry_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/telemetry"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type memStore struct {
	mu           sync.Mutex
	spans        []telemetry.SpanRecord
	usage        []telemetry.UsageRecord
	purgeCalls   int
	purgeReturns []int64
	purgeReturn  int64
	purgeCutoff  time.Time
	writeErr     error
	blockCh      chan struct{}
	readSpans    []telemetry.SpanItem
	readUsage    telemetry.UsageAggregate
	readTools    []telemetry.ToolStats
	traceSpans   []telemetry.SpanItem
	traceUsage   []telemetry.UsageItem
	lastQuery    telemetry.SpanQuery
	readErr      error
}

func (m *memStore) WriteSpans(_ context.Context, spans []telemetry.SpanRecord) error {
	if m.blockCh != nil {
		<-m.blockCh
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.writeErr != nil {
		return m.writeErr
	}
	m.spans = append(m.spans, spans...)
	return nil
}

func (m *memStore) WriteUsage(_ context.Context, rows []telemetry.UsageRecord) error {
	if m.blockCh != nil {
		<-m.blockCh
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.writeErr != nil {
		return m.writeErr
	}
	m.usage = append(m.usage, rows...)
	return nil
}

func (m *memStore) PurgeBefore(_ context.Context, cutoff time.Time, _ int) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.purgeCalls
	m.purgeCalls++
	m.purgeCutoff = cutoff
	if idx < len(m.purgeReturns) {
		return m.purgeReturns[idx], nil
	}
	return m.purgeReturn, nil
}

func (m *memStore) Spans(_ context.Context, q telemetry.SpanQuery) ([]telemetry.SpanItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastQuery = q
	if m.readErr != nil {
		return nil, m.readErr
	}
	return m.readSpans, nil
}

func (m *memStore) ToolStats(context.Context, time.Time) ([]telemetry.ToolStats, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.readErr != nil {
		return nil, m.readErr
	}
	return m.readTools, nil
}

func (m *memStore) UsageSummary(context.Context, time.Time) (telemetry.UsageAggregate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.readErr != nil {
		return telemetry.UsageAggregate{}, m.readErr
	}
	return m.readUsage, nil
}

func (m *memStore) Trace(context.Context, string, int64) ([]telemetry.SpanItem, []telemetry.UsageItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.readErr != nil {
		return nil, nil, m.readErr
	}
	return m.traceSpans, m.traceUsage, nil
}

func TestBatchExporterQueueDropsFlushCooldownPruneAndShutdown(t *testing.T) {
	t.Parallel()
	if _, err := telemetry.NewBatchExporter(telemetry.BatchConfig{}); err == nil {
		t.Fatal("expected error for nil writer")
	}
	var nilExp *telemetry.BatchExporter
	nilExp.EnqueueSpan(telemetry.SpanRecord{})
	nilExp.EnqueueUsage(telemetry.UsageRecord{})
	if nilExp.DroppedSpans() != 0 || nilExp.DroppedUsage() != 0 || nilExp.ForceFlush(t.Context()) != nil || nilExp.Shutdown(t.Context()) != nil {
		t.Fatal("nil BatchExporter guards failed")
	}

	now := time.Date(2026, 12, 31, 5, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	curNow := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	store := &memStore{blockCh: make(chan struct{}), purgeReturns: []int64{2, 2, 1}}
	exp, err := telemetry.NewBatchExporter(telemetry.BatchConfig{
		Writer:          store,
		Now:             curNow,
		QueueSize:       2,
		BatchSize:       1,
		FlushInterval:   50 * time.Millisecond,
		Retention:       14 * 24 * time.Hour,
		PruneCooldown:   time.Hour,
		PruneBatchLimit: 2,
	})
	if err != nil {
		t.Fatalf("NewBatchExporter: %v", err)
	}

	// Fill queues while writer is blocked; overflow must return immediately and increment drop counters.
	for i := range 5 {
		exp.EnqueueSpan(telemetry.SpanRecord{TraceID: "t", SpanID: string(rune('a' + i))})
		exp.EnqueueUsage(telemetry.UsageRecord{Task: "turn"})
	}
	if exp.DroppedSpans() == 0 || exp.DroppedUsage() == 0 {
		t.Fatalf("expected non-zero drops under overflow, got spans=%d usage=%d", exp.DroppedSpans(), exp.DroppedUsage())
	}

	// Unblock writer and flush; startup prune loops while deleted >= pruneBatchLimit (2, 2, 1 -> 3 calls).
	close(store.blockCh)
	if err := exp.ForceFlush(t.Context()); err != nil {
		t.Fatalf("ForceFlush: %v", err)
	}
	store.mu.Lock()
	gotSpans := len(store.spans)
	gotUsage := len(store.usage)
	initialPrunes := store.purgeCalls
	store.mu.Unlock()
	if gotSpans == 0 || gotUsage == 0 || initialPrunes != 3 {
		t.Fatalf("after flush: spans=%d usage=%d prunes=%d (want 3)", gotSpans, gotUsage, initialPrunes)
	}

	// Cooldown prevents re-pruning within 1h; advancing 1h triggers next prune on flush.
	if err := exp.ForceFlush(t.Context()); err != nil {
		t.Fatalf("second ForceFlush: %v", err)
	}
	store.mu.Lock()
	if store.purgeCalls != 3 {
		t.Fatalf("prune ran inside cooldown: %d", store.purgeCalls)
	}
	store.mu.Unlock()

	mu.Lock()
	now = now.Add(time.Hour)
	mu.Unlock()
	exp.EnqueueSpan(telemetry.SpanRecord{TraceID: "t", SpanID: "after-cooldown"})
	if err := exp.ForceFlush(t.Context()); err != nil {
		t.Fatalf("post-cooldown ForceFlush: %v", err)
	}
	store.mu.Lock()
	if store.purgeCalls != 4 {
		t.Fatalf("expected 4th prune after cooldown, got %d", store.purgeCalls)
	}
	store.mu.Unlock()

	// Write errors increment dropped_* and return the error from ForceFlush/Shutdown.
	errStore := &memStore{writeErr: errors.New("pg down")}
	errExp, err := telemetry.NewBatchExporter(telemetry.BatchConfig{
		Writer:        errStore,
		Now:           curNow,
		QueueSize:     8,
		BatchSize:     10,
		FlushInterval: time.Hour,
	})
	if err != nil {
		t.Fatalf("NewBatchExporter(errExp): %v", err)
	}
	errExp.EnqueueSpan(telemetry.SpanRecord{TraceID: "t", SpanID: "fail-span"})
	errExp.EnqueueUsage(telemetry.UsageRecord{Task: "fail-usage"})
	if err := errExp.ForceFlush(t.Context()); !errors.Is(err, errStore.writeErr) {
		t.Fatalf("ForceFlush writeErr = %v, want %v", err, errStore.writeErr)
	}
	if errExp.DroppedSpans() != 1 || errExp.DroppedUsage() != 1 {
		t.Fatalf("expected writeErr dropped counters 1/1, got %d/%d",
			errExp.DroppedSpans(), errExp.DroppedUsage())
	}

	// Concurrent Shutdown with failing drain records drainErr and propagates it to closed ForceFlush.
	errExp.EnqueueSpan(telemetry.SpanRecord{TraceID: "t", SpanID: "drain-fail"})
	if err := errExp.Shutdown(t.Context()); !errors.Is(err, errStore.writeErr) {
		t.Fatalf("Shutdown drainErr = %v, want %v", err, errStore.writeErr)
	}
	if err := errExp.ForceFlush(t.Context()); !errors.Is(err, errStore.writeErr) {
		t.Fatalf("post-shutdown ForceFlush = %v, want drainErr %v", err, errStore.writeErr)
	}

	// EnqueueSpan and EnqueueUsage after Shutdown drop cleanly without panicking.
	spDrop := errExp.DroppedSpans()
	usDrop := errExp.DroppedUsage()
	errExp.EnqueueSpan(telemetry.SpanRecord{TraceID: "t", SpanID: "late"})
	errExp.EnqueueUsage(telemetry.UsageRecord{Task: "late"})
	if errExp.DroppedSpans() != spDrop+1 || errExp.DroppedUsage() != usDrop+1 {
		t.Fatalf("post-shutdown drops did not increment")
	}
	if err := exp.Shutdown(t.Context()); err != nil {
		t.Fatalf("exp.Shutdown: %v", err)
	}
}

func TestBatchExporterShutdownWithExpiredContextCountsRemainingAsDropped(t *testing.T) {
	t.Parallel()
	store := &memStore{}
	exp, err := telemetry.NewBatchExporter(telemetry.BatchConfig{
		Writer:        store,
		QueueSize:     8,
		BatchSize:     10,
		FlushInterval: time.Hour,
	})
	if err != nil {
		t.Fatalf("NewBatchExporter: %v", err)
	}
	for i := range 3 {
		exp.EnqueueSpan(telemetry.SpanRecord{TraceID: "t", SpanID: string(rune('a' + i))})
		exp.EnqueueUsage(telemetry.UsageRecord{Task: "turn"})
	}
	expiredCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := exp.Shutdown(expiredCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Shutdown(expired) = %v, want context.Canceled", err)
	}
	// ForceFlush with an already-expired context must return ctx.Err() WITHOUT dropping queued items.
	keepStore := &memStore{}
	keepExp, err := telemetry.NewBatchExporter(telemetry.BatchConfig{
		Writer:        keepStore,
		QueueSize:     8,
		BatchSize:     10,
		FlushInterval: time.Hour,
	})
	if err != nil {
		t.Fatalf("NewBatchExporter(keepExp): %v", err)
	}
	keepExp.EnqueueSpan(telemetry.SpanRecord{TraceID: "t", SpanID: "keep-1"})
	keepExp.EnqueueUsage(telemetry.UsageRecord{Task: "turn"})
	expiredFlush, cancelFlush := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancelFlush()
	if err := keepExp.ForceFlush(expiredFlush); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ForceFlush(expired) = %v, want context.DeadlineExceeded", err)
	}
	if keepExp.DroppedSpans() != 0 || keepExp.DroppedUsage() != 0 {
		t.Fatalf("expired ForceFlush dropped queued items: spans=%d usage=%d", keepExp.DroppedSpans(), keepExp.DroppedUsage())
	}
	if err := keepExp.ForceFlush(t.Context()); err != nil {
		t.Fatalf("follow-up ForceFlush: %v", err)
	}
	if err := keepExp.Shutdown(t.Context()); err != nil {
		t.Fatalf("keepExp.Shutdown: %v", err)
	}
	keepStore.mu.Lock()
	if len(keepStore.spans) != 1 || len(keepStore.usage) != 1 {
		t.Fatalf("follow-up flush persisted spans=%d usage=%d, want 1/1", len(keepStore.spans), len(keepStore.usage))
	}
	keepStore.mu.Unlock()

	// Wait for the background worker to finish draining the expired Shutdown.
	if err := exp.ForceFlush(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatalf("post-expired-shutdown ForceFlush = %v, want context.Canceled", err)
	}
	if exp.DroppedSpans() != 3 || exp.DroppedUsage() != 3 {
		t.Fatalf("dropped after expired Shutdown = spans:%d usage:%d, want 3/3", exp.DroppedSpans(), exp.DroppedUsage())
	}
}

func TestWrapEngineUsageRecordingTaskTurnTraceparentAndDiscoveryTool(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 31, 5, 0, 0, 0, time.UTC)
	store := &memStore{}
	var alerts []telemetry.FailureAlert
	col, err := telemetry.New(telemetry.Config{
		ServiceName:          "duq-core",
		Writer:               store,
		Now:                  func() time.Time { return now },
		FlushInterval:        time.Second,
		RetentionDays:        0, // defaults to 14 days
		ToolFailureThreshold: 1,
		OnFailureAlert: func(_ context.Context, a telemetry.FailureAlert) {
			alerts = append(alerts, a)
		},
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}

	turnCtx, endTurn := col.StartTurn(t.Context(), 77, "message", "telegram")
	tp := telemetry.TraceparentFromContext(turnCtx)
	if tp == "" {
		t.Fatal("expected non-empty W3C traceparent from active turn")
	}
	extracted := telemetry.ContextWithTraceparent(t.Context(), tp)
	if got := telemetry.TraceparentFromContext(extracted); got != tp {
		t.Fatalf("traceparent round-trip = %q, want %q", got, tp)
	}
	if telemetry.TraceparentFromContext(telemetry.ContextWithTraceparent(t.Context(), "  ")) != "" {
		t.Fatal("blank traceparent should leave context unchanged")
	}

	// 1. Successful step with full extended usage and custom task.
	engOK := col.WrapEngine("claude", "sonnet", "default", fakeEngine(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "done"),
			Usage: dialog.Usage{
				InputTokens:              1000,
				OutputTokens:             200,
				CacheReadInputTokens:     400,
				CacheCreationInputTokens: 150,
				ReasoningOutputTokens:    80,
			},
		}, nil
	}))
	if _, err := engOK.Step(telemetry.WithTask(turnCtx, "compaction"), engine.Request{}); err != nil {
		t.Fatalf("engOK.Step: %v", err)
	}

	// 2. Failed step with zero usage -> recorded as UsageUnavailable with scrubbed error.
	engFail := col.WrapEngine("native", "gemini-3", "cheap", fakeEngine(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{}, errors.New("401 Bearer secret-value")
	}))
	if _, err := engFail.Step(telemetry.WithTask(turnCtx, "ui_task"), engine.Request{}); err == nil {
		t.Fatal("expected engFail error")
	}

	// 3. Unavailable usage carrying non-zero counters MUST be zeroed before enqueueing.
	engUnavail := col.WrapEngine("native", "gemini-3", "default", fakeEngine(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "ok"),
			Usage:   dialog.Usage{InputTokens: 99, OutputTokens: 11, UsageState: dialog.UsageUnavailable},
		}, nil
	}))
	if _, err := engUnavail.Step(turnCtx, engine.Request{}); err != nil {
		t.Fatalf("engUnavail.Step: %v", err)
	}

	// 4. Canceled step -> recorded with status="canceled" and UsageUnavailable.
	canceledCtx, cancel := context.WithCancel(turnCtx)
	cancel()
	engCancel := col.WrapEngine("native", "gemini-3", "default", fakeEngine(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		return engine.Reply{}, ctx.Err()
	}))
	if _, err := engCancel.Step(canceledCtx, engine.Request{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("engCancel err = %v", err)
	}

	// 5. Shell exit_code parsing on bash, ignored on read_file, suppressed alerts on WrapDiscoveryTool.
	src := col.WrapSource(fakeSource{list: []tools.Tool{
		{
			Name: "bash",
			Call: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "exit_code=2\nstderr:\nboom", IsError: true}, nil
			},
		},
		{
			Name: "read_file",
			Call: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "exit_code=7\nfile contents"}, nil
			},
		},
	}})
	listed, err := src.List(t.Context())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if _, err := listed[0].Call(turnCtx, json.RawMessage(`{}`)); err != nil {
		t.Fatalf("bash Call: %v", err)
	}
	if _, err := listed[1].Call(turnCtx, json.RawMessage(`{}`)); err != nil {
		t.Fatalf("read_file Call: %v", err)
	}
	alertCountAfterBash := len(alerts)

	wrappedDisc := col.WrapDiscoveryTool("tool_call", tools.Tool{
		Name: "tool_call",
		Call: func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "exit_code=1\nfailed", IsError: true}, nil
		},
	})
	if _, err := wrappedDisc.Call(turnCtx, json.RawMessage(`{}`)); err != nil {
		t.Fatalf("tool_call Call: %v", err)
	}
	if len(alerts) != alertCountAfterBash {
		t.Fatalf("WrapDiscoveryTool emitted duplicate failure alert: before=%d after=%d", alertCountAfterBash, len(alerts))
	}

	endTurn(nil)
	if err := col.Shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	if got := now.Add(-14 * 24 * time.Hour); store.purgeCalls == 0 || !store.purgeCutoff.Equal(got) {
		t.Fatalf("default 14d retention cutoff = %v (calls=%d), want %v", store.purgeCutoff, store.purgeCalls, got)
	}
	if len(store.usage) != 4 {
		t.Fatalf("len(usage) = %d, want 4: %+v", len(store.usage), store.usage)
	}
	if store.usage[0].Task != "compaction" || store.usage[0].Turn != 77 || store.usage[0].CacheCreationTokens != 150 || store.usage[0].ReasoningTokens != 80 || store.usage[0].Status != "ok" {
		t.Fatalf("usage[0] = %+v", store.usage[0])
	}
	if store.usage[1].Task != "ui_task" || store.usage[1].UsageState != dialog.UsageUnavailable || store.usage[1].Status != "error" || store.usage[1].Error != "401 Bearer [redacted]" {
		t.Fatalf("usage[1] = %+v", store.usage[1])
	}
	if store.usage[2].Task != "turn" || store.usage[2].UsageState != dialog.UsageUnavailable || store.usage[2].InputTokens != 0 || store.usage[2].OutputTokens != 0 {
		t.Fatalf("usage[2] should zero unavailable counters: %+v", store.usage[2])
	}
	if store.usage[3].Status != "canceled" || store.usage[3].UsageState != dialog.UsageUnavailable {
		t.Fatalf("usage[3] = %+v", store.usage[3])
	}

	var sawTurn, sawBashExit2, sawReadFileNoExit, sawDiscoveryErr, sawCleanUnavailSpan bool
	for _, sp := range store.spans {
		if sp.Service != "duq-core" {
			t.Fatalf("span.Service = %q, want duq-core", sp.Service)
		}
		if sp.Name == "duq.engine.step" && sp.Attributes["duq.usage.state"] == "unavailable" && sp.Attributes["duq.task"] == "turn" && sp.Status == "ok" {
			if _, hasIn := sp.Attributes["gen_ai.usage.input_tokens"]; hasIn {
				t.Fatalf("unavailable engine span leaked token attributes: %+v", sp.Attributes)
			}
			sawCleanUnavailSpan = true
		}
		if sp.Name == "duq.turn" && sp.Attributes["gen_ai.operation.name"] == "invoke_agent" && sp.Turn == 77 {
			sawTurn = true
		}
		if sp.Name == "duq.tool.call" && sp.Attributes["gen_ai.tool.name"] == "bash" && sp.Attributes["duq.tool.exit_code"] == "2" && sp.Attributes["gen_ai.operation.name"] == "execute_tool" {
			sawBashExit2 = true
		}
		if sp.Name == "duq.tool.call" && sp.Attributes["gen_ai.tool.name"] == "read_file" {
			if _, hasExit := sp.Attributes["duq.tool.exit_code"]; hasExit {
				t.Fatalf("read_file should not carry duq.tool.exit_code: %+v", sp.Attributes)
			}
			sawReadFileNoExit = true
		}
		if sp.Name == "duq.tool.call" && sp.Attributes["gen_ai.tool.name"] == "tool_call" &&
			sp.Status == "error" && sp.Attributes["duq.discovery_wrapper"] == "true" {
			if _, hasExit := sp.Attributes["duq.tool.exit_code"]; hasExit {
				t.Fatalf("tool_call discovery wrapper should not parse exit_code: %+v", sp.Attributes)
			}
			sawDiscoveryErr = true
		}
	}
	if !sawTurn || !sawBashExit2 || !sawReadFileNoExit || !sawDiscoveryErr || !sawCleanUnavailSpan {
		t.Fatalf("missing expected spans: turn=%v bash=%v read_file=%v discovery=%v unavail=%v", sawTurn, sawBashExit2, sawReadFileNoExit, sawDiscoveryErr, sawCleanUnavailSpan)
	}
}
