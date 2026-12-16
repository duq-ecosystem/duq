// Package postgres keeps what the sign-in of an engine hands to Duq in the table credentials of Postgres, one row per
// engine.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// Credentials keeps the secret of one engine.
type Credentials struct {
	pool   *pgxpool.Pool
	engine string
}

var _ engine.Credentials = (*Credentials)(nil)

// New returns the credentials of the engine named engine in the database of pool.
func New(pool *pgxpool.Pool, engine string) *Credentials {
	return &Credentials{pool: pool, engine: engine}
}

// Load returns the kept secret and whether there is one.
func (c *Credentials) Load(ctx context.Context) (string, bool, error) {
	var secret string
	err := c.pool.QueryRow(ctx, `SELECT secret FROM credentials WHERE engine = $1`, c.engine).Scan(&secret)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	return secret, true, nil
}

// Save keeps the secret in place of the one kept.
func (c *Credentials) Save(ctx context.Context, secret string) error {
	_, err := c.pool.Exec(ctx, `INSERT INTO credentials (engine, secret) VALUES ($1, $2)
		ON CONFLICT (engine) DO UPDATE SET secret = EXCLUDED.secret, saved_at = now()`, c.engine, secret)
	return err
}

// Remove removes the kept secret.
func (c *Credentials) Remove(ctx context.Context) error {
	_, err := c.pool.Exec(ctx, `DELETE FROM credentials WHERE engine = $1`, c.engine)
	return err
}
