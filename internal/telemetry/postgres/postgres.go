// Package postgres stores and queries persistent telemetry spans and usage records in Postgres.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/telemetry"
)

const (
	defaultPurgeBatchLimit = 1000
	maxTraceRows           = 2000
)

// Store persists telemetry spans and usage rows in telemetry_spans and telemetry_usage.
type Store struct {
	pool *pgxpool.Pool
}

var (
	_ telemetry.Writer = (*Store)(nil)
	_ telemetry.Reader = (*Store)(nil)
)

// New returns a Postgres telemetry Store backed by pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// WriteSpans inserts spans idempotently using ON CONFLICT (trace_id, span_id) DO NOTHING.
func (s *Store) WriteSpans(ctx context.Context, spans []telemetry.SpanRecord) error {
	if len(spans) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, sp := range spans {
		attrsJSON, err := marshalAttrs(sp.Attributes)
		if err != nil {
			return fmt.Errorf("marshal span attributes: %w", err)
		}
		eventsJSON, err := marshalEvents(sp.Events)
		if err != nil {
			return fmt.Errorf("marshal span events: %w", err)
		}
		batch.Queue(`INSERT INTO telemetry_spans (
			trace_id, span_id, parent_span_id, service, name, kind, turn,
			started_at, duration_ms, status, error, attributes, events
		) VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7::bigint,0),$8,$9,$10,$11,$12::jsonb,$13::jsonb)
		ON CONFLICT (trace_id, span_id) DO NOTHING`,
			sp.TraceID, sp.SpanID, sp.ParentSpanID, sp.Service, sp.Name, sp.Kind, sp.Turn,
			sp.StartedAt.UTC(), sp.DurationMs, sp.Status, sp.Error, attrsJSON, eventsJSON,
		)
	}
	return execBatch(ctx, s.pool, batch, len(spans))
}

// WriteUsage inserts a batch of exact model usage rows into telemetry_usage.
func (s *Store) WriteUsage(ctx context.Context, rows []telemetry.UsageRecord) error {
	if len(rows) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, r := range rows {
		batch.Queue(`INSERT INTO telemetry_usage (
			at, trace_id, span_id, turn, task, engine, model, level,
			input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, reasoning_tokens,
			usage_state, duration_ms, status, error
		) VALUES ($1,$2,$3,NULLIF($4::bigint,0),$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
			r.At.UTC(), r.TraceID, r.SpanID, r.Turn, r.Task, r.Engine, r.Model, r.Level,
			r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheCreationTokens, r.ReasoningTokens,
			r.UsageState, r.DurationMs, r.Status, r.Error,
		)
	}
	return execBatch(ctx, s.pool, batch, len(rows))
}

func execBatch(ctx context.Context, pool *pgxpool.Pool, batch *pgx.Batch, count int) error {
	br := pool.SendBatch(ctx, batch)
	var errs []error
	for range count {
		if _, err := br.Exec(); err != nil {
			errs = append(errs, err)
		}
	}
	errs = append(errs, br.Close())
	return errors.Join(errs...)
}

// PurgeBefore deletes up to batchLimit expired rows from each telemetry table older than cutoff.
func (s *Store) PurgeBefore(ctx context.Context, cutoff time.Time, batchLimit int) (int64, error) {
	if batchLimit <= 0 {
		batchLimit = defaultPurgeBatchLimit
	}
	cut := cutoff.UTC()
	spanTag, err := s.pool.Exec(ctx, `DELETE FROM telemetry_spans
		WHERE ctid IN (SELECT ctid FROM telemetry_spans WHERE started_at < $1 LIMIT $2)`, cut, batchLimit)
	if err != nil {
		return 0, err
	}
	usageTag, err := s.pool.Exec(ctx, `DELETE FROM telemetry_usage
		WHERE ctid IN (SELECT ctid FROM telemetry_usage WHERE at < $1 LIMIT $2)`, cut, batchLimit)
	if err != nil {
		return spanTag.RowsAffected(), err
	}
	return spanTag.RowsAffected() + usageTag.RowsAffected(), nil
}

// Spans returns recent spans within q.Since ordered newest first.
func (s *Store) Spans(ctx context.Context, q telemetry.SpanQuery) ([]telemetry.SpanItem, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `SELECT
			trace_id, span_id, parent_span_id, name, kind, COALESCE(turn, 0),
			started_at, duration_ms, status, error, attributes, events
		FROM telemetry_spans
		WHERE started_at >= $1
		  AND ($2::bool = false OR (status = 'error' AND COALESCE(attributes->>'duq.discovery_wrapper', '') <> 'true'))
		ORDER BY started_at DESC, span_id DESC
		LIMIT $3`, q.Since.UTC(), q.ErrorsOnly, limit)
	if err != nil {
		return nil, err
	}
	return collectSpanItems(rows)
}

// ToolStats aggregates tool call counts, errors, avg, percentile_cont(0.95), and max duration from duq.tool.call spans.
func (s *Store) ToolStats(ctx context.Context, since time.Time) ([]telemetry.ToolStats, error) {
	rows, err := s.pool.Query(ctx, `SELECT
			COALESCE(NULLIF(attributes->>'gen_ai.tool.name', ''), 'unknown') AS name,
			COUNT(*)::bigint AS calls,
			COUNT(*) FILTER (WHERE status = 'error')::bigint AS errors,
			COALESCE(ROUND(AVG(duration_ms)), 0)::bigint AS avg_duration_ms,
			COALESCE(ROUND(percentile_cont(0.95) WITHIN GROUP (ORDER BY duration_ms)), 0)::bigint AS p95_duration_ms,
			COALESCE(MAX(duration_ms), 0)::bigint AS max_duration_ms
		FROM telemetry_spans
		WHERE name = 'duq.tool.call'
		  AND started_at >= $1
		  AND COALESCE(attributes->>'duq.discovery_wrapper', '') <> 'true'
		GROUP BY 1
		ORDER BY errors DESC, calls DESC, name ASC`, since.UTC())
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (telemetry.ToolStats, error) {
		var st telemetry.ToolStats
		err := row.Scan(&st.Name, &st.Calls, &st.Errors, &st.AvgDurationMs, &st.P95DurationMs, &st.MaxDurationMs)
		return st, err
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		return []telemetry.ToolStats{}, nil
	}
	return out, nil
}

// UsageSummary aggregates exact token totals, engine breakdowns, and task breakdowns (with p95 latency) since since.
func (s *Store) UsageSummary(ctx context.Context, since time.Time) (telemetry.UsageAggregate, error) {
	t := since.UTC()
	var agg telemetry.UsageAggregate
	err := s.pool.QueryRow(ctx, `SELECT
			COALESCE(SUM(input_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(output_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(cache_read_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(cache_creation_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(reasoning_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COUNT(*) FILTER (WHERE usage_state = 'unavailable')::bigint
		FROM telemetry_usage
		WHERE at >= $1`, t).Scan(
		&agg.Tokens.InputTokens,
		&agg.Tokens.OutputTokens,
		&agg.Tokens.CacheReadTokens,
		&agg.Tokens.CacheCreationTokens,
		&agg.Tokens.ReasoningTokens,
		&agg.Tokens.UsageUnavailableCount,
	)
	if err != nil {
		return telemetry.UsageAggregate{}, err
	}
	engines, err := s.engineSummary(ctx, t)
	if err != nil {
		return telemetry.UsageAggregate{}, err
	}
	tasks, err := s.taskSummary(ctx, t)
	if err != nil {
		return telemetry.UsageAggregate{}, err
	}
	agg.Engines = engines
	agg.Tasks = tasks
	return agg, nil
}

func (s *Store) engineSummary(ctx context.Context, since time.Time) ([]telemetry.EngineStats, error) {
	rows, err := s.pool.Query(ctx, `SELECT
			engine,
			level,
			COUNT(*)::bigint AS calls,
			COUNT(*) FILTER (WHERE status = 'error')::bigint AS errors,
			COALESCE(SUM(input_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(output_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(cache_read_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(cache_creation_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(reasoning_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COUNT(*) FILTER (WHERE usage_state = 'unavailable')::bigint,
			COALESCE(ROUND(AVG(duration_ms)), 0)::bigint
		FROM telemetry_usage
		WHERE at >= $1
		GROUP BY engine, level
		ORDER BY calls DESC, engine ASC, level ASC`, since)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (telemetry.EngineStats, error) {
		var st telemetry.EngineStats
		err := row.Scan(
			&st.Engine, &st.Level, &st.Calls, &st.Errors,
			&st.InputTokens, &st.OutputTokens, &st.CacheReadTokens,
			&st.CacheCreationTokens, &st.ReasoningTokens, &st.UsageUnavailableCount,
			&st.AvgDurationMs,
		)
		return st, err
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		return []telemetry.EngineStats{}, nil
	}
	return out, nil
}

func (s *Store) taskSummary(ctx context.Context, since time.Time) ([]telemetry.TaskStats, error) {
	rows, err := s.pool.Query(ctx, `SELECT
			task,
			COUNT(*)::bigint AS calls,
			COUNT(*) FILTER (WHERE status = 'error')::bigint AS errors,
			COALESCE(SUM(input_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(output_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(cache_read_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(cache_creation_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COALESCE(SUM(reasoning_tokens) FILTER (WHERE usage_state <> 'unavailable'), 0)::bigint,
			COUNT(*) FILTER (WHERE usage_state = 'unavailable')::bigint,
			COALESCE(ROUND(AVG(duration_ms)), 0)::bigint,
			COALESCE(ROUND(percentile_cont(0.95) WITHIN GROUP (ORDER BY duration_ms)), 0)::bigint,
			COALESCE(MAX(duration_ms), 0)::bigint
		FROM telemetry_usage
		WHERE at >= $1
		GROUP BY task
		ORDER BY calls DESC, task ASC`, since)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (telemetry.TaskStats, error) {
		var st telemetry.TaskStats
		err := row.Scan(
			&st.Task, &st.Calls, &st.Errors,
			&st.InputTokens, &st.OutputTokens, &st.CacheReadTokens,
			&st.CacheCreationTokens, &st.ReasoningTokens, &st.UsageUnavailableCount,
			&st.AvgDurationMs, &st.P95DurationMs, &st.MaxDurationMs,
		)
		return st, err
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		return []telemetry.TaskStats{}, nil
	}
	return out, nil
}

// Trace returns ordered spans and matching usage rows for traceID and/or turn.
func (s *Store) Trace(ctx context.Context, traceID string, turn int64) ([]telemetry.SpanItem, []telemetry.UsageItem, error) {
	if traceID == "" && turn <= 0 {
		return []telemetry.SpanItem{}, []telemetry.UsageItem{}, nil
	}
	spanRows, err := s.pool.Query(ctx, `SELECT
			trace_id, span_id, parent_span_id, name, kind, COALESCE(turn, 0),
			started_at, duration_ms, status, error, attributes, events
		FROM telemetry_spans
		WHERE ($1 = '' OR trace_id = $1)
		  AND ($2::bigint <= 0 OR turn = $2)
		ORDER BY started_at ASC, span_id ASC
		LIMIT $3`, traceID, turn, maxTraceRows)
	if err != nil {
		return nil, nil, err
	}
	spans, err := collectSpanItems(spanRows)
	if err != nil {
		return nil, nil, err
	}
	usageRows, err := s.pool.Query(ctx, `SELECT
			at, trace_id, span_id, COALESCE(turn, 0), task, engine, model, level,
			input_tokens, output_tokens, cache_read_tokens, cache_creation_tokens, reasoning_tokens,
			usage_state, duration_ms, status, error
		FROM telemetry_usage
		WHERE ($1 = '' OR trace_id = $1)
		  AND ($2::bigint <= 0 OR turn = $2)
		ORDER BY at ASC, id ASC
		LIMIT $3`, traceID, turn, maxTraceRows)
	if err != nil {
		return nil, nil, err
	}
	usage, err := collectUsageItems(usageRows)
	if err != nil {
		return nil, nil, err
	}
	return spans, usage, nil
}

func collectSpanItems(rows pgx.Rows) ([]telemetry.SpanItem, error) {
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (telemetry.SpanItem, error) {
		var (
			sp         telemetry.SpanItem
			startedAt  time.Time
			attrsBytes []byte
			evBytes    []byte
		)
		if err := row.Scan(
			&sp.TraceID, &sp.SpanID, &sp.ParentSpanID, &sp.Name, &sp.Kind, &sp.Turn,
			&startedAt, &sp.DurationMs, &sp.Status, &sp.Error, &attrsBytes, &evBytes,
		); err != nil {
			return telemetry.SpanItem{}, err
		}
		sp.StartedAt = startedAt.UTC().Format(time.RFC3339Nano)
		if len(attrsBytes) > 0 {
			var attrs map[string]string
			if err := json.Unmarshal(attrsBytes, &attrs); err != nil {
				return telemetry.SpanItem{}, err
			}
			if len(attrs) > 0 {
				sp.Attributes = attrs
			}
		}
		if len(evBytes) > 0 {
			var evs []telemetry.SpanEventRecord
			if err := json.Unmarshal(evBytes, &evs); err != nil {
				return telemetry.SpanItem{}, err
			}
			if len(evs) > 0 {
				sp.Events = evs
			}
		}
		return sp, nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		return []telemetry.SpanItem{}, nil
	}
	return out, nil
}

func collectUsageItems(rows pgx.Rows) ([]telemetry.UsageItem, error) {
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (telemetry.UsageItem, error) {
		var (
			u  telemetry.UsageItem
			at time.Time
		)
		if err := row.Scan(
			&at, &u.TraceID, &u.SpanID, &u.Turn, &u.Task, &u.Engine, &u.Model, &u.Level,
			&u.InputTokens, &u.OutputTokens, &u.CacheReadTokens, &u.CacheCreationTokens, &u.ReasoningTokens,
			&u.UsageState, &u.DurationMs, &u.Status, &u.Error,
		); err != nil {
			return telemetry.UsageItem{}, err
		}
		u.At = at.UTC().Format(time.RFC3339Nano)
		return u, nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		return []telemetry.UsageItem{}, nil
	}
	return out, nil
}

func marshalAttrs(attrs map[string]string) ([]byte, error) {
	if len(attrs) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(attrs)
}

func marshalEvents(events []telemetry.SpanEventRecord) ([]byte, error) {
	if len(events) == 0 {
		return []byte("[]"), nil
	}
	return json.Marshal(events)
}
