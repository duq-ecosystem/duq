package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Store keeps the secrets sealed in the table secrets.
type Store struct {
	pool   *pgxpool.Pool
	sealer *Sealer
}

var _ secrets.Store = (*Store)(nil)

// New returns the store in the database of pool, sealed by sealer.
func New(pool *pgxpool.Pool, sealer *Sealer) *Store {
	return &Store{pool: pool, sealer: sealer}
}

// Get returns the opened value of the secret name, or secrets.ErrNotFound.
func (s *Store) Get(ctx context.Context, name secrets.Name) (string, error) {
	var sealed []byte
	err := s.pool.QueryRow(ctx, `SELECT sealed FROM secrets WHERE name = $1`, name.String()).Scan(&sealed)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", secrets.ErrNotFound
	case err != nil:
		return "", err
	}
	return s.sealer.Open(name.String(), sealed)
}

// Put keeps value sealed as the secret name, replacing an older one.
func (s *Store) Put(ctx context.Context, name secrets.Name, value string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO secrets (name, sealed) VALUES ($1, $2)
		ON CONFLICT (name) DO UPDATE SET sealed = EXCLUDED.sealed`, name.String(), s.sealer.Seal(name.String(), value))
	return err
}

// Delete removes the secret name.
func (s *Store) Delete(ctx context.Context, name secrets.Name) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM secrets WHERE name = $1`, name.String())
	return err
}
