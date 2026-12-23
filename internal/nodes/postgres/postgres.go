// Package postgres persists paired node metadata and audio capabilities in Postgres.
package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

// Store keeps paired nodes in the nodes table.
type Store struct {
	pool *pgxpool.Pool
}

var _ nodes.Store = (*Store)(nil)

// New returns a Store backed by pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Upsert inserts or updates a node's capabilities, version, and last_seen_at.
func (s *Store) Upsert(ctx context.Context, r nodes.Record) error {
	var seen *time.Time
	if !r.LastSeenAt.IsZero() {
		t := r.LastSeenAt.UTC()
		seen = &t
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO nodes (name, audio_in, audio_out, wake_word, version, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (name) DO UPDATE SET
			audio_in = EXCLUDED.audio_in,
			audio_out = EXCLUDED.audio_out,
			wake_word = EXCLUDED.wake_word,
			version = EXCLUDED.version,
			last_seen_at = COALESCE(EXCLUDED.last_seen_at, nodes.last_seen_at)`,
		r.Name.String(), r.AudioIn, r.AudioOut, r.WakeWord, r.Version, seen)
	return err
}

// Touch updates last_seen_at for a paired node.
func (s *Store) Touch(ctx context.Context, name nodes.Name, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE nodes SET last_seen_at = $2 WHERE name = $1`, name.String(), at.UTC())
	return err
}

// List returns all paired nodes ordered by name.
func (s *Store) List(ctx context.Context) ([]nodes.Record, error) {
	rows, err := s.pool.Query(ctx, `SELECT name, audio_in, audio_out, wake_word, version, paired_at, last_seen_at FROM nodes ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var out []nodes.Record
	var rawName, version string
	var audioIn, audioOut, wakeWord bool
	var pairedAt time.Time
	var lastSeen *time.Time
	_, err = pgx.ForEachRow(rows, []any{&rawName, &audioIn, &audioOut, &wakeWord, &version, &pairedAt, &lastSeen}, func() error {
		name, err := nodes.ParseName(rawName)
		if err != nil {
			return err
		}
		var seen time.Time
		if lastSeen != nil {
			seen = *lastSeen
		}
		out = append(out, nodes.Record{
			Name:       name,
			AudioIn:    audioIn,
			AudioOut:   audioOut,
			WakeWord:   wakeWord,
			Version:    version,
			PairedAt:   pairedAt,
			LastSeenAt: seen,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
