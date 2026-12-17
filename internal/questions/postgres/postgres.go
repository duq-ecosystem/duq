// Package postgres keeps the questions sign-ins asked the owner in the table sign_in_questions of Postgres.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// Questions keeps the questions of sign-ins.
type Questions struct {
	pool *pgxpool.Pool
}

var _ engine.Questions = (*Questions)(nil)

// New returns the questions in the database of pool.
func New(pool *pgxpool.Pool) *Questions {
	return &Questions{pool: pool}
}

// Open records a question asked now.
func (q *Questions) Open(ctx context.Context) (engine.Question, error) {
	var question engine.Question
	err := q.pool.QueryRow(ctx, `INSERT INTO sign_in_questions DEFAULT VALUES RETURNING id, asked_at`).
		Scan(&question.ID, &question.Asked)
	return question, err
}

// Answer records that the answer of the question was taken now.
func (q *Questions) Answer(ctx context.Context, id int64) error {
	tag, err := q.pool.Exec(ctx, `UPDATE sign_in_questions SET answered_at = now() WHERE id = $1 AND answered_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("sign-in question %d is not waiting for an answer", id)
	}
	return nil
}

// CloseOpen records that every question without an answer was answered now.
func (q *Questions) CloseOpen(ctx context.Context) error {
	_, err := q.pool.Exec(ctx, `UPDATE sign_in_questions SET answered_at = now() WHERE answered_at IS NULL`)
	return err
}

// Covers reports whether a message sent at t, a time in whole seconds, was sent while a question waited for its
// answer. The times of the questions are compared in whole seconds too.
func (q *Questions) Covers(ctx context.Context, t time.Time) (bool, error) {
	var covered bool
	err := q.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sign_in_questions
		WHERE date_trunc('second', asked_at) <= $1 AND (answered_at IS NULL OR $1 <= answered_at))`, t).Scan(&covered)
	return covered, err
}
