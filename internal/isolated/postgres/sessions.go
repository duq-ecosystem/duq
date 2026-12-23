// Package postgres implements isolated-agent persistence in Postgres.
package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// Store implements SessionStore, IdempotencyStore, and UsageStore on Postgres.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a Postgres-backed isolated store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// GetSession returns the stored messages for (agent, branch, sessionID), or nil when none exist.
func (s *Store) GetSession(ctx context.Context, agent, branch, sessionID string) ([]dialog.Message, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx,
		`SELECT messages FROM isolated_sessions WHERE agent = $1 AND branch = $2 AND session_id = $3`,
		agent, branch, sessionID,
	).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var msgs []dialog.Message
	if err := json.Unmarshal(raw, &msgs); err != nil {
		return nil, err
	}
	return msgs, nil
}

// SaveSession upserts the bounded session history for (agent, branch, sessionID).
func (s *Store) SaveSession(ctx context.Context, agent, branch, sessionID string, messages []dialog.Message, tokensIn int64) error {
	raw, err := json.Marshal(messages)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO isolated_sessions (agent, branch, session_id, messages, tokens_in, updated_at)
		 VALUES ($1, $2, $3, $4, $5, now())
		 ON CONFLICT (agent, branch, session_id)
		 DO UPDATE SET messages = EXCLUDED.messages, tokens_in = EXCLUDED.tokens_in, updated_at = now()`,
		agent, branch, sessionID, raw, tokensIn,
	)
	return err
}

// DeleteSession removes the stored session history for (agent, branch, sessionID).
func (s *Store) DeleteSession(ctx context.Context, agent, branch, sessionID string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM isolated_sessions WHERE agent = $1 AND branch = $2 AND session_id = $3`,
		agent, branch, sessionID,
	)
	return err
}
