// Package postgres is the journal in the table events of Postgres.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/journal"
)

// appendLock is the key of the advisory lock every append takes. It makes the order of seq the order of commits, so a
// reader that asks for the events after N never misses one: without it a sequence value taken by a slower
// transaction could appear below N later.
const appendLock = 1

// uniqueViolation is the SQLSTATE of a duplicate key; the only unique column a caller sets is origin.
const uniqueViolation = "23505"

// Journal keeps the events in the table events.
type Journal struct {
	pool *pgxpool.Pool
}

// New returns the journal in the database of pool.
func New(pool *pgxpool.Pool) *Journal {
	return &Journal{pool: pool}
}

// Append adds the events in one transaction.
func (j *Journal) Append(ctx context.Context, events ...journal.Event) error {
	err := pgx.BeginFunc(ctx, j.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, appendLock); err != nil {
			return err
		}
		for _, e := range events {
			if _, err := tx.Exec(ctx, `INSERT INTO events (turn, type, origin, data) VALUES (NULLIF($1::bigint, 0), $2, NULLIF($3, ''), $4)`,
				e.Turn, e.Type, e.Origin, e.Data); err != nil {
				return err
			}
		}
		return nil
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return journal.ErrDuplicate
	}
	return err
}

// Read returns the events with seq above after, in order.
func (j *Journal) Read(ctx context.Context, after int64) ([]journal.Event, error) {
	rows, err := j.pool.Query(ctx, `SELECT seq, created_at, coalesce(turn, 0), type, coalesce(origin, ''), data
		FROM events WHERE seq > $1 ORDER BY seq`, after)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (journal.Event, error) {
		var e journal.Event
		err := row.Scan(&e.Seq, &e.Time, &e.Turn, &e.Type, &e.Origin, &e.Data)
		return e, err
	})
}
