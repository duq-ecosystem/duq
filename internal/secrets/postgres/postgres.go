package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Store keeps the secrets sealed in the table secrets, each of a connector with a reference to its connector.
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

// foreignKeyViolation is the SQLSTATE of a row whose reference names no row: here, a secret of a connector that is
// not kept.
const foreignKeyViolation = "23503"

// Put keeps value sealed as the secret name, replacing an older one, with the connector it is a secret of, in one
// statement: the reference refuses the secret of a connector that is not kept, which is secrets.ErrNoConnector.
func (s *Store) Put(ctx context.Context, name secrets.Name, value string) error {
	var connector *string
	if id, ok := name.Of(); ok {
		connector = &id
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO secrets (name, sealed, connector) VALUES ($1, $2, $3)
		ON CONFLICT (name) DO UPDATE SET sealed = EXCLUDED.sealed`, name.String(), s.sealer.Seal(name.String(), value), connector)
	var refused *pgconn.PgError
	if errors.As(err, &refused) && refused.Code == foreignKeyViolation {
		return secrets.ErrNoConnector
	}
	return err
}

// Delete removes the secret name.
func (s *Store) Delete(ctx context.Context, name secrets.Name) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM secrets WHERE name = $1`, name.String())
	return err
}
