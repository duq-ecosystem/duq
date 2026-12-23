// Package postgres is the journal in the table events of Postgres.
package postgres

import (
	"context"
	"errors"
	"time"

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
		var batchTurn int64
		for _, e := range events {
			turn := e.Turn
			if turn == 0 && e.Type != "input.received" && batchTurn != 0 {
				turn = batchTurn
			}
			var seq int64
			if err := tx.QueryRow(ctx, `INSERT INTO events (turn, type, origin, data) VALUES (NULLIF($1::bigint, 0), $2, NULLIF($3, ''), $4) RETURNING seq`,
				turn, e.Type, e.Origin, e.Data).Scan(&seq); err != nil {
				return err
			}
			if e.Type == "input.received" {
				batchTurn = seq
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
	rows, err := j.pool.Query(ctx, `SELECT seq, coalesce(turn, 0), type, coalesce(origin, ''), data
		FROM events WHERE seq > $1 ORDER BY seq`, after)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (journal.Event, error) {
		var e journal.Event
		err := row.Scan(&e.Seq, &e.Turn, &e.Type, &e.Origin, &e.Data)
		return e, err
	})
}

var _ journal.Records = (*Journal)(nil)

// Turns returns the turns matching q, newest first, each with its events in seq order.
func (j *Journal) Turns(ctx context.Context, q journal.Query) ([]journal.Turn, error) {
	var (
		rows pgx.Rows
		err  error
	)
	switch {
	case q.Turn < 0:
		return nil, nil
	case q.Turn > 0:
		rows, err = j.pool.Query(ctx, `WITH roots AS (
				SELECT seq FROM events
				WHERE seq = $1 AND turn IS NULL AND type = 'input.received'
			)
			SELECT e.seq, coalesce(e.turn, 0), e.type, coalesce(e.origin, ''), e.data, e.created_at
			FROM events e
			JOIN roots r ON e.seq = r.seq OR e.turn = r.seq
			ORDER BY r.seq DESC, e.seq ASC`, q.Turn)
	case q.Limit <= 0:
		return nil, nil
	default:
		var until *time.Time
		if !q.Until.IsZero() {
			u := q.Until.UTC()
			until = &u
		}
		rows, err = j.pool.Query(ctx, `WITH roots AS (
				SELECT seq FROM events
				WHERE turn IS NULL AND type = 'input.received'
				  AND ($1::bigint = 0 OR seq < $1)
				  AND ($2::timestamptz IS NULL OR created_at <= $2)
				ORDER BY seq DESC
				LIMIT $3
			)
			SELECT e.seq, coalesce(e.turn, 0), e.type, coalesce(e.origin, ''), e.data, e.created_at
			FROM events e
			JOIN roots r ON e.seq = r.seq OR e.turn = r.seq
			ORDER BY r.seq DESC, e.seq ASC`, q.Before, until, q.Limit)
	}
	if err != nil {
		return nil, err
	}
	recorded, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (journal.Recorded, error) {
		var r journal.Recorded
		err := row.Scan(&r.Seq, &r.Turn, &r.Type, &r.Origin, &r.Data, &r.At)
		r.At = r.At.UTC()
		return r, err
	})
	if err != nil {
		return nil, err
	}
	return groupTurns(recorded), nil
}

// groupTurns groups recorded events ordered by root seq descending, then event seq ascending, into turns.
func groupTurns(recorded []journal.Recorded) []journal.Turn {
	var turns []journal.Turn
	for _, r := range recorded {
		root := r.Turn
		if root == 0 {
			root = r.Seq
		}
		if len(turns) == 0 || turns[len(turns)-1].Events[0].Seq != root {
			turns = append(turns, journal.Turn{Events: []journal.Recorded{r}})
			continue
		}
		turns[len(turns)-1].Events = append(turns[len(turns)-1].Events, r)
	}
	return turns
}
