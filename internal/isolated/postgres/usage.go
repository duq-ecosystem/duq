package postgres

import (
	"context"
	"time"

	"github.com/duq-ecosystem/duq/internal/isolated"
)

// RecordUsage appends one completed turn's token and latency metrics.
func (s *Store) RecordUsage(ctx context.Context, rec isolated.UsageRecord) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO isolated_usage (agent, branch, model, input_tokens, output_tokens, cache_read_tokens, latency_ms)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		rec.Agent, rec.Branch, rec.Model, rec.InputTokens, rec.OutputTokens, rec.CacheReadTokens, rec.LatencyMS,
	)
	return err
}

// QueryUsage returns aggregated usage for agent since the given timestamp.
func (s *Store) QueryUsage(ctx context.Context, agent string, since time.Time) (isolated.UsageReport, error) {
	var rep isolated.UsageReport
	err := s.pool.QueryRow(ctx,
		`SELECT
			COUNT(*)::bigint,
			COALESCE(SUM(input_tokens), 0)::bigint,
			COALESCE(SUM(output_tokens), 0)::bigint,
			COALESCE(SUM(cache_read_tokens), 0)::bigint,
			COALESCE(AVG(latency_ms), 0)::bigint
		 FROM isolated_usage
		 WHERE agent = $1 AND created_at >= $2`,
		agent, since,
	).Scan(&rep.Turns, &rep.InputTokens, &rep.OutputTokens, &rep.CacheReadTokens, &rep.AverageLatencyMS)
	return rep, err
}
