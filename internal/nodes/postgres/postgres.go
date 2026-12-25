// Package postgres persists paired node metadata and audio capabilities in Postgres.
package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

// Store keeps paired nodes in the nodes table.
type Store struct {
	pool *pgxpool.Pool
}

var (
	_ nodes.Store       = (*Store)(nil)
	_ nodes.InviteStore = (*Store)(nil)
)

// New returns a Store backed by pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Upsert inserts or updates a node's capabilities, version, and last_seen_at.
// It sets title from EXCLUDED.title only when nodes.title is currently empty, preserving owner renames.
func (s *Store) Upsert(ctx context.Context, r nodes.Record) error {
	var seen *time.Time
	if !r.LastSeenAt.IsZero() {
		t := r.LastSeenAt.UTC()
		seen = &t
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO nodes (name, title, audio_in, audio_out, wake_word, version, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (name) DO UPDATE SET
			title = CASE WHEN nodes.title = '' THEN EXCLUDED.title ELSE nodes.title END,
			audio_in = EXCLUDED.audio_in,
			audio_out = EXCLUDED.audio_out,
			wake_word = EXCLUDED.wake_word,
			version = EXCLUDED.version,
			last_seen_at = COALESCE(EXCLUDED.last_seen_at, nodes.last_seen_at)`,
		r.Name.String(), strings.TrimSpace(r.Title), r.AudioIn, r.AudioOut, r.WakeWord, r.Version, seen)
	return err
}

// SetTitle sets or updates the user-defined display title for a paired node.
func (s *Store) SetTitle(ctx context.Context, name nodes.Name, title string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO nodes (name, title) VALUES ($1, $2)
		ON CONFLICT (name) DO UPDATE SET title = EXCLUDED.title`,
		name.String(), strings.TrimSpace(title))
	return err
}

// Touch updates last_seen_at for a paired node.
func (s *Store) Touch(ctx context.Context, name nodes.Name, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE nodes SET last_seen_at = $2 WHERE name = $1`, name.String(), at.UTC())
	return err
}

// List returns all paired nodes ordered by name.
func (s *Store) List(ctx context.Context) ([]nodes.Record, error) {
	rows, err := s.pool.Query(ctx, `SELECT name, title, audio_in, audio_out, wake_word, version, paired_at, last_seen_at FROM nodes ORDER BY name`)
	if err != nil {
		return nil, err
	}
	var out []nodes.Record
	var rawName, title, version string
	var audioIn, audioOut, wakeWord bool
	var pairedAt time.Time
	var lastSeen *time.Time
	_, err = pgx.ForEachRow(rows, []any{&rawName, &title, &audioIn, &audioOut, &wakeWord, &version, &pairedAt, &lastSeen}, func() error {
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
			Title:      title,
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

// Delete removes the paired node row for name.
func (s *Store) Delete(ctx context.Context, name nodes.Name) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM nodes WHERE name = $1`, name.String())
	return err
}

// PutInvite stores a one-time hashed node invite, replacing any previous invite for the same node and pruning expired rows.
func (s *Store) PutInvite(ctx context.Context, inv nodes.Invite) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // Rollback after Commit is a no-op.
	if _, err := tx.Exec(ctx, `DELETE FROM node_invites WHERE expires_at <= now() OR name = $1`, inv.Name.String()); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO node_invites (token_hash, name, title, expires_at) VALUES ($1, $2, $3, $4)`,
		inv.TokenHash, inv.Name.String(), strings.TrimSpace(inv.Title), inv.ExpiresAt.UTC()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// GetInvite reads an unexpired invite by its token hash without consuming it.
func (s *Store) GetInvite(ctx context.Context, tokenHash string, now time.Time) (nodes.Invite, bool, error) {
	var rawName, title string
	var exp time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT name, title, expires_at FROM node_invites WHERE token_hash = $1 AND expires_at > $2`,
		tokenHash, now.UTC(),
	).Scan(&rawName, &title, &exp)
	if errors.Is(err, pgx.ErrNoRows) {
		return nodes.Invite{}, false, nil
	}
	if err != nil {
		return nodes.Invite{}, false, err
	}
	name, err := nodes.ParseName(rawName)
	if err != nil {
		return nodes.Invite{}, false, err
	}
	return nodes.Invite{TokenHash: tokenHash, Name: name, Title: title, ExpiresAt: exp}, true, nil
}

// ClaimInvite atomically deletes and returns an unexpired invite by its token hash.
func (s *Store) ClaimInvite(ctx context.Context, tokenHash string, now time.Time) (nodes.Invite, bool, error) {
	var rawName, title string
	var exp time.Time
	err := s.pool.QueryRow(ctx,
		`DELETE FROM node_invites WHERE token_hash = $1 AND expires_at > $2 RETURNING name, title, expires_at`,
		tokenHash, now.UTC(),
	).Scan(&rawName, &title, &exp)
	if errors.Is(err, pgx.ErrNoRows) {
		return nodes.Invite{}, false, nil
	}
	if err != nil {
		return nodes.Invite{}, false, err
	}
	name, err := nodes.ParseName(rawName)
	if err != nil {
		return nodes.Invite{}, false, err
	}
	return nodes.Invite{TokenHash: tokenHash, Name: name, Title: title, ExpiresAt: exp}, true, nil
}
