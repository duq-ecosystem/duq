// Package postgres keeps the connectors in the tables connectors and connector_tools of Postgres.
package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// selectConnector reads the columns of a connectors.Connector, in the order of its fields.
const selectConnector = `SELECT id, name, title, url, transport, headers, connected_at IS NOT NULL FROM connectors`

// Store keeps the connectors and their tools.
type Store struct {
	pool *pgxpool.Pool
}

var _ connectors.Store = (*Store)(nil)

// New returns the store in the database of pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Add keeps the connector, not connected, or returns connectors.ErrExists when its name is taken; a taken ID is the
// error of the constraint connectors_id_key.
func (s *Store) Add(ctx context.Context, c connectors.Connector) error {
	headers, err := json.Marshal(c.Headers)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO connectors (id, name, title, url, transport, headers)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (name) DO NOTHING`, c.ID, c.Name, c.Title, c.URL, c.Transport, headers)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return connectors.ErrExists
	}
	return nil
}

// Get returns the connector name, or connectors.ErrNotFound.
func (s *Store) Get(ctx context.Context, name string) (connectors.Connector, error) {
	rows, err := s.pool.Query(ctx, selectConnector+` WHERE name = $1`, name)
	if err != nil {
		return connectors.Connector{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[connectors.Connector])
	if errors.Is(err, pgx.ErrNoRows) {
		return connectors.Connector{}, connectors.ErrNotFound
	}
	return c, err
}

// List returns every connector, by name.
func (s *Store) List(ctx context.Context) ([]connectors.Connector, error) {
	rows, err := s.pool.Query(ctx, selectConnector+` ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[connectors.Connector])
}

// Remove deletes the connector name; its tools go with it by the foreign key.
func (s *Store) Remove(ctx context.Context, name string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM connectors WHERE name = $1`, name)
	return affected(tag.RowsAffected(), err)
}

// SetTools replaces the tools of the connector name with kept and marks it connected, in one transaction.
func (s *Store) SetTools(ctx context.Context, name string, kept []connectors.Tool) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE connectors SET connected_at = now() WHERE name = $1`, name)
		if err := affected(tag.RowsAffected(), err); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM connector_tools WHERE connector = $1`, name); err != nil {
			return err
		}
		for _, t := range kept {
			if _, err := tx.Exec(ctx, `INSERT INTO connector_tools (connector, position, name, description, input_schema, state)
				VALUES ($1, $2, $3, $4, $5, $6)`, name, t.Position, t.Name, t.Description, t.InputSchema, t.State); err != nil {
				return err
			}
		}
		return nil
	})
}

// Tools returns the tools of the connector name, by position, or connectors.ErrNotFound when there is no connector,
// read in one transaction of one snapshot.
func (s *Store) Tools(ctx context.Context, name string) ([]connectors.Tool, error) {
	var kept []connectors.Tool
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM connectors WHERE name = $1)`, name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return connectors.ErrNotFound
		}
		rows, err := tx.Query(ctx, `SELECT position, name, description, input_schema, state FROM connector_tools
			WHERE connector = $1 ORDER BY position`, name)
		if err != nil {
			return err
		}
		kept, err = pgx.CollectRows(rows, pgx.RowToStructByPos[connectors.Tool])
		return err
	})
	return kept, err
}

// SetState sets the state of the tools of the connector named, by their names, in one statement.
func (s *Store) SetState(ctx context.Context, connector string, names []string, st connectors.State) error {
	tag, err := s.pool.Exec(ctx, `UPDATE connector_tools SET state = $3 WHERE connector = $1 AND name = ANY($2)`,
		connector, names, st)
	return affected(tag.RowsAffected(), err)
}

// affected returns err, or connectors.ErrNotFound when the statement changed no row.
func affected(rows int64, err error) error {
	if err == nil && rows == 0 {
		return connectors.ErrNotFound
	}
	return err
}
