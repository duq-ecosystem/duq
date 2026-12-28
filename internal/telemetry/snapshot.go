package telemetry

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	sdkmetricdata "go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/duq-ecosystem/duq/internal/journal"
)

const (
	maxScanTurns     = 2000
	scanPageSize     = 100
	defaultSpanLimit = 30
	defaultFailLimit = 20
	maxSpanLimit     = 200
	maxFailLimit     = 100
)

// ErrInvalidWindow is returned when a telemetry window is not one of 1h, 24h, or 7d.
var ErrInvalidWindow = errors.New("telemetry: window must be one of 1h, 24h, 7d")

// TurnToolCall describes one tool invocation inside a journal turn.
type TurnToolCall struct {
	Name    string
	IsError bool
}

// TurnFailure describes one categorized failure inside a journal turn.
type TurnFailure struct {
	Category string
	Message  string
}

// TurnRecord is the journal-derived telemetry record of one turn.
type TurnRecord struct {
	Turn            int64
	At              time.Time
	Duration        time.Duration
	Kind            string
	Outcome         string
	Engine          string
	Level           string
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	Compactions     int64
	Tools           []TurnToolCall
	Failures        []TurnFailure
}

// Query bounds a telemetry Snapshot request.
type Query struct {
	Window       string
	ErrorsOnly   bool
	SpanLimit    int
	FailureLimit int
}

// TurnStats summarizes durable turn counts and latencies.
type TurnStats struct {
	Total         int64 `json:"total"`
	Answered      int64 `json:"answered"`
	Silent        int64 `json:"silent"`
	Failed        int64 `json:"failed"`
	Compactions   int64 `json:"compactions"`
	AvgDurationMs int64 `json:"avg_duration_ms"`
	P95DurationMs int64 `json:"p95_duration_ms"`
	MaxDurationMs int64 `json:"max_duration_ms"`
}

// TokenStats summarizes token consumption and prompt-cache reads.
type TokenStats struct {
	InputTokens     int64 `json:"input_tokens"`
	OutputTokens    int64 `json:"output_tokens"`
	CacheReadTokens int64 `json:"cache_read_tokens"`
}

// EngineStats combines journal engine usage with live OpenTelemetry step latency.
type EngineStats struct {
	Engine          string `json:"engine"`
	Level           string `json:"level"`
	Calls           int64  `json:"calls"`
	Errors          int64  `json:"errors"`
	InputTokens     int64  `json:"input_tokens"`
	OutputTokens    int64  `json:"output_tokens"`
	CacheReadTokens int64  `json:"cache_read_tokens"`
	AvgDurationMs   int64  `json:"avg_duration_ms"`
}

// ToolStats combines journal tool counts with live OpenTelemetry tool latency.
type ToolStats struct {
	Name          string `json:"name"`
	Calls         int64  `json:"calls"`
	Errors        int64  `json:"errors"`
	AvgDurationMs int64  `json:"avg_duration_ms"`
	MaxDurationMs int64  `json:"max_duration_ms"`
}

// FailureItem describes one recent categorized failure from the journal.
type FailureItem struct {
	Turn     int64  `json:"turn"`
	At       string `json:"at"`
	Kind     string `json:"kind"`
	Category string `json:"category"`
	Message  string `json:"message"`
}

// Snapshot is the dual-horizon operational telemetry payload shared by the telemetry tool and ClientService.
type Snapshot struct {
	Window        string        `json:"window"`
	GeneratedAt   string        `json:"generated_at"`
	UptimeSeconds int64         `json:"uptime_seconds"`
	Turns         TurnStats     `json:"turns"`
	Tokens        TokenStats    `json:"tokens"`
	Engines       []EngineStats `json:"engines"`
	Tools         []ToolStats   `json:"tools"`
	Failures      []FailureItem `json:"failures"`
	Spans         []SpanItem    `json:"spans"`
}

// ParseWindow validates raw and returns the normalized window label and duration.
func ParseWindow(raw string) (string, time.Duration, error) {
	switch raw {
	case "", "24h":
		return "24h", 24 * time.Hour, nil
	case "1h":
		return "1h", time.Hour, nil
	case "7d":
		return "7d", 7 * 24 * time.Hour, nil
	default:
		return "", 0, ErrInvalidWindow
	}
}

// Snapshot builds a dual-horizon telemetry snapshot for q.
func (c *Collector) Snapshot(ctx context.Context, q Query) (Snapshot, error) {
	window, dur, err := ParseWindow(q.Window)
	if err != nil {
		return Snapshot{}, err
	}
	now := c.now().UTC()
	since := now.Add(-dur)

	var rm sdkmetricdata.ResourceMetrics
	if err := c.reader.Collect(ctx, &rm); err != nil {
		return Snapshot{}, err
	}

	agg := newSnapshotAggregator(normalizeLimit(q.FailureLimit, defaultFailLimit, maxFailLimit))
	if err := c.foldJournal(ctx, since, agg); err != nil {
		return Snapshot{}, err
	}
	spanLimit := normalizeLimit(q.SpanLimit, defaultSpanLimit, maxSpanLimit)
	c.mu.Lock()
	engines := agg.buildEngines(c.engines)
	tools := agg.buildTools(c.tools)
	c.mu.Unlock()

	return Snapshot{
		Window:        window,
		GeneratedAt:   now.Format(time.RFC3339),
		UptimeSeconds: max(int64(now.Sub(c.startedAt).Seconds()), 0),
		Turns:         agg.turnStats(),
		Tokens:        agg.tokens,
		Engines:       engines,
		Tools:         tools,
		Failures:      agg.failures,
		Spans:         c.ring.Recent(spanLimit, q.ErrorsOnly),
	}, nil
}

func (c *Collector) foldJournal(ctx context.Context, since time.Time, agg *snapshotAggregator) error {
	if c.records == nil || c.inspect == nil {
		return nil
	}
	var cursor int64
	scanned := 0
	for scanned < maxScanTurns {
		turns, err := c.records.Turns(ctx, journal.Query{Before: cursor, Limit: scanPageSize})
		if err != nil {
			return err
		}
		if len(turns) == 0 {
			break
		}
		for _, t := range turns {
			scanned++
			rec := c.inspect(t)
			if !rec.At.IsZero() && rec.At.Before(since) {
				return nil
			}
			agg.add(rec)
		}
		if len(turns) < scanPageSize || len(turns[len(turns)-1].Events) == 0 {
			break
		}
		cursor = turns[len(turns)-1].Events[0].Seq
	}
	return nil
}

type snapshotAggregator struct {
	turns        TurnStats
	tokens       TokenStats
	durationsMs  []int64
	engines      map[engineKey]*EngineStats
	tools        map[string]*ToolStats
	failures     []FailureItem
	failureLimit int
}

func newSnapshotAggregator(failureLimit int) *snapshotAggregator {
	return &snapshotAggregator{
		engines:      make(map[engineKey]*EngineStats),
		tools:        make(map[string]*ToolStats),
		failures:     make([]FailureItem, 0),
		failureLimit: failureLimit,
	}
}

func (a *snapshotAggregator) add(rec TurnRecord) {
	a.turns.Total++
	a.turns.Compactions += rec.Compactions
	switch rec.Outcome {
	case "answered", "done":
		a.turns.Answered++
	case "silent":
		a.turns.Silent++
	}
	if len(rec.Failures) > 0 || rec.Outcome == "failed" || rec.Outcome == "send failed" {
		a.turns.Failed++
	}
	if rec.Duration > 0 {
		a.durationsMs = append(a.durationsMs, rec.Duration.Milliseconds())
	}
	a.tokens.InputTokens += rec.InputTokens
	a.tokens.OutputTokens += rec.OutputTokens
	a.tokens.CacheReadTokens += rec.CacheReadTokens
	a.addEngine(rec)
	a.addTools(rec.Tools)
	a.addFailures(rec)
}

func (a *snapshotAggregator) addEngine(rec TurnRecord) {
	if rec.Engine == "" && rec.InputTokens == 0 && rec.OutputTokens == 0 {
		return
	}
	k := engineKey{engine: cmp.Or(rec.Engine, "unknown"), level: cmp.Or(rec.Level, "default")}
	st := a.engines[k]
	if st == nil {
		st = &EngineStats{Engine: k.engine, Level: k.level}
		a.engines[k] = st
	}
	st.Calls++
	st.InputTokens += rec.InputTokens
	st.OutputTokens += rec.OutputTokens
	st.CacheReadTokens += rec.CacheReadTokens
}

func (a *snapshotAggregator) addTools(calls []TurnToolCall) {
	for _, tc := range calls {
		st := a.tools[tc.Name]
		if st == nil {
			st = &ToolStats{Name: tc.Name}
			a.tools[tc.Name] = st
		}
		st.Calls++
		if tc.IsError {
			st.Errors++
		}
	}
}

func (a *snapshotAggregator) addFailures(rec TurnRecord) {
	for _, f := range rec.Failures {
		if len(a.failures) >= a.failureLimit {
			return
		}
		a.failures = append(a.failures, FailureItem{
			Turn:     rec.Turn,
			At:       rec.At.UTC().Format(time.RFC3339),
			Kind:     rec.Kind,
			Category: f.Category,
			Message:  f.Message,
		})
	}
}

func (a *snapshotAggregator) turnStats() TurnStats {
	out := a.turns
	if len(a.durationsMs) == 0 {
		return out
	}
	slices.Sort(a.durationsMs)
	var sum int64
	for _, d := range a.durationsMs {
		sum += d
	}
	out.AvgDurationMs = sum / int64(len(a.durationsMs))
	out.MaxDurationMs = a.durationsMs[len(a.durationsMs)-1]
	p95Idx := (95*len(a.durationsMs) + 99) / 100
	if p95Idx > len(a.durationsMs) {
		p95Idx = len(a.durationsMs)
	}
	out.P95DurationMs = a.durationsMs[p95Idx-1]
	return out
}

func (a *snapshotAggregator) buildEngines(live map[engineKey]*liveEngineStat) []EngineStats {
	for k, lv := range live {
		st := a.engines[k]
		if st == nil {
			st = &EngineStats{Engine: k.engine, Level: k.level, Calls: lv.calls}
			a.engines[k] = st
		}
		if lv.calls > st.Calls {
			st.Calls = lv.calls
		}
		st.Errors += lv.errors
		if lv.calls > 0 {
			st.AvgDurationMs = lv.totalDurationMs / lv.calls
		}
	}
	out := make([]EngineStats, 0, len(a.engines))
	for _, st := range a.engines {
		out = append(out, *st)
	}
	slices.SortFunc(out, func(x, y EngineStats) int {
		return cmp.Or(cmp.Compare(y.Calls, x.Calls), cmp.Compare(x.Engine, y.Engine), cmp.Compare(x.Level, y.Level))
	})
	return out
}

func (a *snapshotAggregator) buildTools(live map[string]*liveToolStat) []ToolStats {
	for name, lv := range live {
		st := a.tools[name]
		if st == nil {
			st = &ToolStats{Name: name, Calls: lv.calls, Errors: lv.errors}
			a.tools[name] = st
		}
		if lv.calls > st.Calls {
			st.Calls = lv.calls
		}
		if lv.errors > st.Errors {
			st.Errors = lv.errors
		}
		if lv.calls > 0 {
			st.AvgDurationMs = lv.totalDurationMs / lv.calls
		}
		st.MaxDurationMs = lv.maxDurationMs
	}
	out := make([]ToolStats, 0, len(a.tools))
	for _, st := range a.tools {
		out = append(out, *st)
	}
	slices.SortFunc(out, func(x, y ToolStats) int {
		return cmp.Or(cmp.Compare(y.Errors, x.Errors), cmp.Compare(y.Calls, x.Calls), cmp.Compare(x.Name, y.Name))
	})
	return out
}

func normalizeLimit(v, def, maxVal int) int {
	if v <= 0 {
		return def
	}
	if v > maxVal {
		return maxVal
	}
	return v
}
