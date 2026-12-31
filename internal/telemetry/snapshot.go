package telemetry

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/journal"
)

const (
	maxScanTurns          = 2000
	scanPageSize          = 100
	defaultSpanLimit      = 30
	defaultFailLimit      = 20
	maxSpanLimit          = 200
	maxFailLimit          = 100
	maxBoundaryTurnLookup = 32
)

var (
	// ErrInvalidWindow is returned when a telemetry window is not one of 1h, 24h, or 7d.
	ErrInvalidWindow = errors.New("telemetry: window must be one of 1h, 24h, or 7d")
	// ErrInvalidMode is returned when a telemetry tool mode is not summary, failures, or trace.
	ErrInvalidMode = errors.New("telemetry: mode must be one of summary, failures, or trace")
	// ErrInvalidTraceSelector is returned when mode="trace" lacks both trace_id and a positive turn.
	ErrInvalidTraceSelector = errors.New("telemetry: trace mode requires trace_id or a positive turn")
)

// TurnToolCall describes one tool invocation inside a journal turn.
type TurnToolCall struct {
	Name       string
	IsError    bool
	ApprovalID string
}

// TurnFailure describes one categorized failure inside a journal turn.
type TurnFailure struct {
	Category   string
	Message    string
	ApprovalID string
}

// ApprovalTool maps an approval.requested ID to its tool name within a turn.
type ApprovalTool struct {
	ID   string
	Tool string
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
	Approvals       []ApprovalTool
}

// Query bounds a telemetry Snapshot request.
type Query struct {
	Window       string
	ErrorsOnly   bool
	SpanLimit    int
	FailureLimit int
}

// FailuresQuery bounds a Collector.Failures request.
type FailuresQuery struct {
	Window string
	Limit  int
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

// TokenStats summarizes token consumption, prompt-cache reads/writes, reasoning tokens, and unmeasured calls.
type TokenStats struct {
	InputTokens           int64 `json:"input_tokens"`
	OutputTokens          int64 `json:"output_tokens"`
	CacheReadTokens       int64 `json:"cache_read_tokens"`
	CacheCreationTokens   int64 `json:"cache_creation_tokens"`
	ReasoningTokens       int64 `json:"reasoning_tokens"`
	UsageUnavailableCount int64 `json:"usage_unavailable_count"`
}

// EngineStats combines engine usage with persistent or live step latency.
type EngineStats struct {
	Engine                string `json:"engine"`
	Level                 string `json:"level"`
	Calls                 int64  `json:"calls"`
	Errors                int64  `json:"errors"`
	InputTokens           int64  `json:"input_tokens"`
	OutputTokens          int64  `json:"output_tokens"`
	CacheReadTokens       int64  `json:"cache_read_tokens"`
	CacheCreationTokens   int64  `json:"cache_creation_tokens"`
	ReasoningTokens       int64  `json:"reasoning_tokens"`
	UsageUnavailableCount int64  `json:"usage_unavailable_count"`
	AvgDurationMs         int64  `json:"avg_duration_ms"`
}

// ToolStats combines tool call counts and error counts with persistent or live latencies.
type ToolStats struct {
	Name          string `json:"name"`
	Calls         int64  `json:"calls"`
	Errors        int64  `json:"errors"`
	AvgDurationMs int64  `json:"avg_duration_ms"`
	P95DurationMs int64  `json:"p95_duration_ms"`
	MaxDurationMs int64  `json:"max_duration_ms"`
}

// FailureItem describes one recent categorized failure from the journal.
type FailureItem struct {
	Turn       int64  `json:"turn"`
	At         string `json:"at"`
	Kind       string `json:"kind"`
	Category   string `json:"category"`
	Message    string `json:"message"`
	approvalID string
}

// OmittedCounts records how many trailing entries progressive JSON compaction dropped to fit ResultLimit.
type OmittedCounts struct {
	Spans      int `json:"spans,omitempty"`
	ErrorSpans int `json:"error_spans,omitempty"`
	Failures   int `json:"failures,omitempty"`
	Usage      int `json:"usage,omitempty"`
	Tools      int `json:"tools,omitempty"`
	Tasks      int `json:"tasks,omitempty"`
	Engines    int `json:"engines,omitempty"`
}

// Snapshot is the dual-horizon operational telemetry payload shared by the telemetry tool and ClientService.
type Snapshot struct {
	Window        string         `json:"window"`
	GeneratedAt   string         `json:"generated_at"`
	UptimeSeconds int64          `json:"uptime_seconds"`
	Turns         TurnStats      `json:"turns"`
	Tokens        TokenStats     `json:"tokens"`
	Tasks         []TaskStats    `json:"tasks,omitempty"`
	Engines       []EngineStats  `json:"engines"`
	Tools         []ToolStats    `json:"tools"`
	DroppedSpans  int64          `json:"dropped_spans"`
	DroppedUsage  int64          `json:"dropped_usage"`
	Failures      []FailureItem  `json:"failures"`
	Spans         []SpanItem     `json:"spans"`
	Truncated     bool           `json:"truncated,omitempty"`
	OmittedCounts *OmittedCounts `json:"omitted_counts,omitempty"`
}

// FailuresResult holds recent error spans alongside categorized journal failures within a window.
type FailuresResult struct {
	Window        string         `json:"window"`
	GeneratedAt   string         `json:"generated_at"`
	ErrorSpans    []SpanItem     `json:"error_spans"`
	Failures      []FailureItem  `json:"failures"`
	DroppedSpans  int64          `json:"dropped_spans"`
	DroppedUsage  int64          `json:"dropped_usage"`
	Truncated     bool           `json:"truncated,omitempty"`
	OmittedCounts *OmittedCounts `json:"omitted_counts,omitempty"`
}

// TraceResult holds ordered spans and matching usage rows for one trace_id or turn.
type TraceResult struct {
	Found         bool           `json:"found"`
	TraceID       string         `json:"trace_id,omitempty"`
	Turn          int64          `json:"turn,omitempty"`
	Spans         []SpanItem     `json:"spans"`
	Usage         []UsageItem    `json:"usage"`
	Truncated     bool           `json:"truncated,omitempty"`
	OmittedCounts *OmittedCounts `json:"omitted_counts,omitempty"`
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

// Snapshot builds a dual-horizon telemetry snapshot for q using persistent storage when Reader is configured and
// falling back to journal + in-process ring only when Reader is nil.
func (c *Collector) Snapshot(ctx context.Context, q Query) (Snapshot, error) {
	window, dur, err := ParseWindow(q.Window)
	if err != nil {
		return Snapshot{}, err
	}
	c.flushPending(ctx)
	now := c.now().UTC()
	since := now.Add(-dur)
	spanLimit := normalizeLimit(q.SpanLimit, defaultSpanLimit, maxSpanLimit)
	failLimit := normalizeLimit(q.FailureLimit, defaultFailLimit, maxFailLimit)

	agg, err := c.buildJournalAgg(ctx, since, failLimit)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{
		Window:        window,
		GeneratedAt:   now.Format(time.RFC3339),
		UptimeSeconds: max(int64(now.Sub(c.startedAt).Seconds()), 0),
		Turns:         agg.turnStats(),
		DroppedSpans:  c.batch.DroppedSpans(),
		DroppedUsage:  c.batch.DroppedUsage(),
		Failures:      agg.failures,
	}
	hasJournal := c.records != nil && c.inspect != nil
	if c.reader == nil {
		liveEngines, liveTools := c.liveWindowStats(since)
		snap.Tokens = agg.tokens
		snap.Engines = agg.buildEngines(liveEngines, hasJournal)
		snap.Tools = agg.buildTools(liveTools, hasJournal)
		snap.Spans = c.ring.Recent(spanLimit, q.ErrorsOnly)
		return snap, nil
	}
	if err := c.populateFromReader(ctx, since, spanLimit, q.ErrorsOnly, agg, &snap); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

func (c *Collector) populateFromReader(ctx context.Context, since time.Time, spanLimit int, errorsOnly bool, agg *snapshotAggregator, snap *Snapshot) error {
	spans, err := c.reader.Spans(ctx, SpanQuery{Since: since, ErrorsOnly: errorsOnly, Limit: spanLimit})
	if err != nil {
		return err
	}
	usageAgg, err := c.reader.UsageSummary(ctx, since)
	if err != nil {
		return err
	}
	pgTools, err := c.reader.ToolStats(ctx, since)
	if err != nil {
		return err
	}
	if spans == nil {
		spans = []SpanItem{}
	}
	snap.Spans = spans
	if hasUsageAggregate(usageAgg) {
		snap.Tokens = usageAgg.Tokens
		snap.Engines = usageAgg.Engines
		snap.Tasks = usageAgg.Tasks
	} else {
		snap.Tokens = agg.tokens
		snap.Engines = agg.buildEngines(nil, c.records != nil && c.inspect != nil)
	}
	if snap.Engines == nil {
		snap.Engines = []EngineStats{}
	}
	snap.Tools = mergePersistentTools(agg.tools, pgTools)
	return nil
}

func hasUsageAggregate(u UsageAggregate) bool {
	return len(u.Engines) > 0 || len(u.Tasks) > 0 ||
		u.Tokens.InputTokens > 0 || u.Tokens.OutputTokens > 0 ||
		u.Tokens.CacheReadTokens > 0 || u.Tokens.CacheCreationTokens > 0 ||
		u.Tokens.ReasoningTokens > 0 || u.Tokens.UsageUnavailableCount > 0
}

func mergePersistentTools(journalTools map[string]*ToolStats, pgTools []ToolStats) []ToolStats {
	merged := make(map[string]ToolStats, len(journalTools)+len(pgTools))
	for name, st := range journalTools {
		merged[name] = *st
	}
	for _, st := range pgTools {
		merged[st.Name] = st
	}
	out := make([]ToolStats, 0, len(merged))
	for _, st := range merged {
		out = append(out, st)
	}
	slices.SortFunc(out, sortToolStats)
	return out
}

// Failures returns recent error spans and categorized journal failures within q.Window.
func (c *Collector) Failures(ctx context.Context, q FailuresQuery) (FailuresResult, error) {
	window, dur, err := ParseWindow(q.Window)
	if err != nil {
		return FailuresResult{}, err
	}
	c.flushPending(ctx)
	now := c.now().UTC()
	since := now.Add(-dur)
	limit := normalizeLimit(q.Limit, defaultSpanLimit, maxSpanLimit)

	agg, err := c.buildJournalAgg(ctx, since, limit)
	if err != nil {
		return FailuresResult{}, err
	}
	var errSpans []SpanItem
	if c.reader != nil {
		errSpans, err = c.reader.Spans(ctx, SpanQuery{Since: since, ErrorsOnly: true, Limit: limit})
		if err != nil {
			return FailuresResult{}, err
		}
	} else {
		errSpans = c.ring.Recent(limit, true)
	}
	if errSpans == nil {
		errSpans = []SpanItem{}
	}
	return FailuresResult{
		Window:       window,
		GeneratedAt:  now.Format(time.RFC3339),
		ErrorSpans:   errSpans,
		Failures:     agg.failures,
		DroppedSpans: c.batch.DroppedSpans(),
		DroppedUsage: c.batch.DroppedUsage(),
	}, nil
}

// Trace returns the ordered span list and matching usage rows for traceID or turn. Unknown selectors return Found=false
// with empty non-nil spans and usage slices.
func (c *Collector) Trace(ctx context.Context, traceID string, turn int64, limit int) (TraceResult, error) {
	traceID = strings.TrimSpace(traceID)
	if traceID == "" && turn <= 0 {
		return TraceResult{}, ErrInvalidTraceSelector
	}
	c.flushPending(ctx)
	capLimit := normalizeLimit(limit, defaultSpanLimit, maxSpanLimit)
	var (
		spans []SpanItem
		usage []UsageItem
		err   error
	)
	if c.reader != nil {
		spans, usage, err = c.reader.Trace(ctx, traceID, turn)
		if err != nil {
			return TraceResult{}, err
		}
	} else {
		spans = c.ring.Trace(traceID, turn)
		usage = []UsageItem{}
	}
	if spans == nil {
		spans = []SpanItem{}
	}
	if usage == nil {
		usage = []UsageItem{}
	}
	res := TraceResult{
		Found:   len(spans) > 0 || len(usage) > 0,
		TraceID: traceID,
		Turn:    turn,
		Spans:   spans,
		Usage:   usage,
	}
	if len(res.Spans) > capLimit {
		omitted := len(res.Spans) - capLimit
		res.Spans = res.Spans[:capLimit]
		res.OmittedCounts = &OmittedCounts{Spans: omitted}
		res.Truncated = true
	}
	return res, nil
}

func (c *Collector) buildJournalAgg(ctx context.Context, since time.Time, failLimit int) (*snapshotAggregator, error) {
	agg := newSnapshotAggregator(failLimit)
	if err := c.foldJournal(ctx, since, agg); err != nil {
		return nil, err
	}
	c.resolveBoundaryApprovals(ctx, agg)
	agg.finalizeToolsAndFailures()
	return agg, nil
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

func (c *Collector) resolveBoundaryApprovals(ctx context.Context, agg *snapshotAggregator) {
	if c.records == nil || c.inspect == nil {
		return
	}
	missing := agg.missingApprovalTurns()
	if len(missing) > maxBoundaryTurnLookup {
		missing = missing[:maxBoundaryTurnLookup]
	}
	for _, turnSeq := range missing {
		turns, err := c.records.Turns(ctx, journal.Query{Turn: turnSeq})
		if err != nil || len(turns) == 0 {
			continue
		}
		rec := c.inspect(turns[0])
		for _, ap := range rec.Approvals {
			agg.approvalNames[ap.ID] = ap.Tool
		}
	}
}

type snapshotAggregator struct {
	turns         TurnStats
	tokens        TokenStats
	durationsMs   []int64
	engines       map[engineKey]*EngineStats
	tools         map[string]*ToolStats
	approvalNames map[string]string
	rawTools      []TurnToolCall
	failures      []FailureItem
	failureLimit  int
}

func newSnapshotAggregator(failureLimit int) *snapshotAggregator {
	return &snapshotAggregator{
		engines:       make(map[engineKey]*EngineStats),
		tools:         make(map[string]*ToolStats),
		approvalNames: make(map[string]string),
		failures:      make([]FailureItem, 0),
		failureLimit:  failureLimit,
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
	for _, ap := range rec.Approvals {
		a.approvalNames[ap.ID] = ap.Tool
	}
	a.addEngine(rec)
	a.rawTools = append(a.rawTools, rec.Tools...)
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
	for _, f := range rec.Failures {
		if f.Category == "engine" {
			st.Errors++
			break
		}
	}
}

func (a *snapshotAggregator) addFailures(rec TurnRecord) {
	for _, f := range rec.Failures {
		if len(a.failures) >= a.failureLimit {
			return
		}
		a.failures = append(a.failures, FailureItem{
			Turn:       rec.Turn,
			At:         rec.At.UTC().Format(time.RFC3339),
			Kind:       rec.Kind,
			Category:   f.Category,
			Message:    f.Message,
			approvalID: f.ApprovalID,
		})
	}
}

func (a *snapshotAggregator) missingApprovalTurns() []int64 {
	seen := make(map[int64]struct{})
	var out []int64
	collect := func(id string) {
		if id == "" || a.approvalNames[id] != "" {
			return
		}
		prefix, _, _ := strings.Cut(id, "-")
		seq, err := strconv.ParseInt(prefix, 10, 64)
		if err != nil || seq <= 0 {
			return
		}
		if _, ok := seen[seq]; !ok {
			seen[seq] = struct{}{}
			out = append(out, seq)
		}
	}
	for _, tc := range a.rawTools {
		collect(tc.ApprovalID)
	}
	for _, f := range a.failures {
		collect(f.approvalID)
	}
	return out
}

func (a *snapshotAggregator) finalizeToolsAndFailures() {
	for _, tc := range a.rawTools {
		name := tc.Name
		if tc.ApprovalID != "" {
			name = cmp.Or(a.approvalNames[tc.ApprovalID], tc.Name, "approved_tool")
		}
		st := a.tools[name]
		if st == nil {
			st = &ToolStats{Name: name}
			a.tools[name] = st
		}
		st.Calls++
		if tc.IsError {
			st.Errors++
		}
	}
	for i := range a.failures {
		if a.failures[i].approvalID == "" {
			continue
		}
		if name := a.approvalNames[a.failures[i].approvalID]; name != "" {
			if a.failures[i].Message != "" {
				a.failures[i].Message = name + ": " + a.failures[i].Message
			} else {
				a.failures[i].Message = name
			}
		}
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
	out.P95DurationMs = percentile95(a.durationsMs)
	return out
}

func (a *snapshotAggregator) buildEngines(live map[engineKey]*liveEngineStat, hasJournal bool) []EngineStats {
	for k, lv := range live {
		st := a.engines[k]
		if st == nil {
			if hasJournal {
				continue
			}
			st = &EngineStats{Engine: k.engine, Level: k.level, Calls: lv.calls, Errors: lv.errors}
			a.engines[k] = st
		}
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

func (a *snapshotAggregator) buildTools(live map[string]*liveToolStat, hasJournal bool) []ToolStats {
	for name, lv := range live {
		st := a.tools[name]
		if st == nil {
			if hasJournal {
				continue
			}
			st = &ToolStats{Name: name, Calls: lv.calls, Errors: lv.errors}
			a.tools[name] = st
		}
		if lv.calls > 0 {
			st.AvgDurationMs = lv.totalDurationMs / lv.calls
		}
		st.P95DurationMs = lv.p95DurationMs
		st.MaxDurationMs = lv.maxDurationMs
	}
	out := make([]ToolStats, 0, len(a.tools))
	for _, st := range a.tools {
		out = append(out, *st)
	}
	slices.SortFunc(out, sortToolStats)
	return out
}

func sortToolStats(x, y ToolStats) int {
	return cmp.Or(cmp.Compare(y.Errors, x.Errors), cmp.Compare(y.Calls, x.Calls), cmp.Compare(x.Name, y.Name))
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
