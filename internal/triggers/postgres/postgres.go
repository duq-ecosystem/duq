// Package postgres persists triggers in the triggers table of Postgres.
package postgres

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/triggers"
)

const columns = `id::text, name, prompt, kind, channel, address, schedule, timezone, connector, uri, match_text, window_seconds, once, enabled, next_run_at, last_run_at, created_at`

// Store implements triggers.Store on Postgres.
type Store struct {
	pool *pgxpool.Pool
}

var _ triggers.Store = (*Store)(nil)

// New returns a Store backed by pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Create inserts t into triggers and returns the persisted row.
func (s *Store) Create(ctx context.Context, t triggers.Trigger) (triggers.Trigger, error) {
	var createdAt *time.Time
	if !t.CreatedAt.IsZero() {
		u := t.CreatedAt.UTC()
		createdAt = &u
	}
	row := s.pool.QueryRow(ctx, `INSERT INTO triggers (
			id, name, prompt, kind, channel, address, schedule, timezone, connector, uri, match_text, window_seconds, once, enabled, next_run_at, last_run_at, created_at
		) VALUES (
			COALESCE(NULLIF($1, '')::uuid, uuidv7()), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, COALESCE($17, now())
		) RETURNING `+columns,
		strings.TrimSpace(t.ID), t.Name, t.Prompt, string(t.Kind), t.Channel, t.Address, t.Schedule, t.Timezone,
		t.Connector, t.URI, t.Match, t.WindowSeconds, t.Once, t.Enabled,
		utcPtr(t.NextRunAt), utcPtr(t.LastRunAt), createdAt,
	)
	return scanTrigger(row)
}

// List returns all triggers ordered by created_at, id.
func (s *Store) List(ctx context.Context) ([]triggers.Trigger, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM triggers ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	return collectTriggers(rows)
}

// Update locks id FOR UPDATE, runs fn, and writes the updated trigger.
func (s *Store) Update(ctx context.Context, id string, fn func(triggers.Trigger) (triggers.Trigger, error)) (triggers.Trigger, error) {
	if !isUUID(id) {
		return triggers.Trigger{}, triggers.ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return triggers.Trigger{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // Rollback after Commit is a no-op.

	cur, err := scanTrigger(tx.QueryRow(ctx, `SELECT `+columns+` FROM triggers WHERE id = $1::uuid FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return triggers.Trigger{}, triggers.ErrNotFound
	}
	if err != nil {
		return triggers.Trigger{}, err
	}
	updated, err := fn(cur)
	if err != nil {
		return triggers.Trigger{}, err
	}
	saved, err := scanTrigger(tx.QueryRow(ctx, `UPDATE triggers SET
			name = $2, prompt = $3, kind = $4, channel = $5, address = $6, schedule = $7, timezone = $8,
			connector = $9, uri = $10, match_text = $11, window_seconds = $12,
			once = $13, enabled = $14, next_run_at = $15, last_run_at = $16
		WHERE id = $1::uuid RETURNING `+columns,
		id, updated.Name, updated.Prompt, string(updated.Kind), updated.Channel, updated.Address, updated.Schedule, updated.Timezone,
		updated.Connector, updated.URI, updated.Match, updated.WindowSeconds,
		updated.Once, updated.Enabled, utcPtr(updated.NextRunAt), utcPtr(updated.LastRunAt),
	))
	if err != nil {
		return triggers.Trigger{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return triggers.Trigger{}, err
	}
	return saved, nil
}

// Delete removes id and reports whether a row was deleted.
func (s *Store) Delete(ctx context.Context, id string) (bool, error) {
	if !isUUID(id) {
		return false, nil
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM triggers WHERE id = $1::uuid`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ClaimDue locks due triggers FOR UPDATE SKIP LOCKED ordered by next_run_at, id, updates their next_run_at,
// last_run_at, and enabled columns via advance, and returns the claimed triggers with their original DueAt timestamps.
func (s *Store) ClaimDue(ctx context.Context, now time.Time, advance func(triggers.Trigger, time.Time) (*time.Time, bool)) ([]triggers.Claimed, error) {
	nowUTC := now.UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // Rollback after Commit is a no-op.

	rows, err := tx.Query(ctx, `SELECT `+columns+` FROM triggers
		WHERE enabled AND next_run_at IS NOT NULL AND next_run_at <= $1
		ORDER BY next_run_at, id FOR UPDATE SKIP LOCKED`, nowUTC)
	if err != nil {
		return nil, err
	}
	due, err := collectTriggers(rows)
	if err != nil {
		return nil, err
	}
	claimed := make([]triggers.Claimed, 0, len(due))
	for _, cur := range due {
		dueAt := cur.NextRunAt.UTC()
		nextRun, enabled := advance(cur, nowUTC)
		saved, err := scanTrigger(tx.QueryRow(ctx, `UPDATE triggers
			SET next_run_at = $2, last_run_at = $3, enabled = $4
			WHERE id = $1::uuid RETURNING `+columns,
			cur.ID, utcPtr(nextRun), nowUTC, enabled,
		))
		if err != nil {
			return nil, err
		}
		claimed = append(claimed, triggers.Claimed{Trigger: saved, DueAt: dueAt})
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return claimed, nil
}

func collectTriggers(rows pgx.Rows) ([]triggers.Trigger, error) {
	defer rows.Close()
	var out []triggers.Trigger
	for rows.Next() {
		item, err := scanTrigger(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanTrigger(row pgx.Row) (triggers.Trigger, error) {
	var t triggers.Trigger
	var rawKind string
	var nextRun, lastRun *time.Time
	err := row.Scan(
		&t.ID, &t.Name, &t.Prompt, &rawKind, &t.Channel, &t.Address, &t.Schedule, &t.Timezone,
		&t.Connector, &t.URI, &t.Match, &t.WindowSeconds, &t.Once, &t.Enabled,
		&nextRun, &lastRun, &t.CreatedAt,
	)
	if err != nil {
		return triggers.Trigger{}, err
	}
	t.Kind = triggers.Kind(rawKind)
	t.NextRunAt = utcPtr(nextRun)
	t.LastRunAt = utcPtr(lastRun)
	t.CreatedAt = t.CreatedAt.UTC()
	return t, nil
}

func utcPtr(p *time.Time) *time.Time {
	if p == nil {
		return nil
	}
	u := p.UTC()
	return &u
}

func isUUID(s string) bool {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return false
	}
	compact := s[:8] + s[9:13] + s[14:18] + s[19:23] + s[24:]
	_, err := hex.DecodeString(compact)
	return err == nil
}
