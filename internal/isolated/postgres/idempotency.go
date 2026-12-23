package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/duq-ecosystem/duq/internal/isolated"
)

// Claim atomically claims (agent, requestID) or reports its existing done/in-flight state.
func (s *Store) Claim(ctx context.Context, agent, requestID string, expiresAt time.Time) (res isolated.ClaimResult, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return isolated.ClaimResult{}, err
	}
	defer func() {
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			err = errors.Join(err, rbErr)
		}
	}()

	if _, err := tx.Exec(ctx,
		`DELETE FROM isolated_idempotency WHERE agent = $1 AND request_id = $2 AND expires_at <= now()`,
		agent, requestID,
	); err != nil {
		return isolated.ClaimResult{}, err
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO isolated_idempotency (agent, request_id, status, expires_at)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (agent, request_id) DO NOTHING`,
		agent, requestID, isolated.IdempotencyInFlight, expiresAt,
	)
	if err != nil {
		return isolated.ClaimResult{}, err
	}
	if tag.RowsAffected() == 1 {
		if err := tx.Commit(ctx); err != nil {
			return isolated.ClaimResult{}, err
		}
		return isolated.ClaimResult{State: isolated.IdempotencyClaimed}, nil
	}

	var status string
	var resp []byte
	err = tx.QueryRow(ctx,
		`SELECT status, response FROM isolated_idempotency WHERE agent = $1 AND request_id = $2`,
		agent, requestID,
	).Scan(&status, &resp)
	if errors.Is(err, pgx.ErrNoRows) {
		return isolated.ClaimResult{}, nil
	}
	if err != nil {
		return isolated.ClaimResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return isolated.ClaimResult{}, err
	}
	return isolated.ClaimResult{State: status, Response: resp}, nil
}

// Complete stores the final response for (agent, requestID).
func (s *Store) Complete(ctx context.Context, agent, requestID string, response json.RawMessage) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE isolated_idempotency SET status = $3, response = $4 WHERE agent = $1 AND request_id = $2`,
		agent, requestID, isolated.IdempotencyDone, []byte(response),
	)
	return err
}

// Release removes an in-flight claim after a failed turn so retries run fresh.
func (s *Store) Release(ctx context.Context, agent, requestID string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM isolated_idempotency WHERE agent = $1 AND request_id = $2 AND status = $3`,
		agent, requestID, isolated.IdempotencyInFlight,
	)
	return err
}
