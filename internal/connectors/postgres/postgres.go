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

// selectConnector reads the columns of a connectors.Connector by the names of its fields.
const selectConnector = `SELECT name, title, url, transport, headers, connected_at IS NOT NULL AS connected, sign_in FROM connectors`

// selectTools reads the columns of the connectors.Tool values of the connector $1 by the names of their fields.
const selectTools = `SELECT position, name, description, input_schema, state FROM connector_tools WHERE connector = $1`

// Store keeps the connectors and their tools.
type Store struct {
	pool *pgxpool.Pool
}

var (
	_ connectors.Store     = (*Store)(nil)
	_ connectors.ToolStore = (*Store)(nil)
)

// New returns the store in the database of pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Add keeps the connector, not connected and with no sign-in under way, unless one of its name is kept.
func (s *Store) Add(ctx context.Context, c connectors.Connector) error {
	headers, err := json.Marshal(c.Headers)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO connectors (name, title, url, transport, headers)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (name) DO NOTHING`, c.Name, c.Title, c.URL, c.Transport, headers)
	return err
}

// Get returns the connector name, or connectors.ErrNotFound.
func (s *Store) Get(ctx context.Context, name string) (connectors.Connector, error) {
	rows, err := s.pool.Query(ctx, selectConnector+` WHERE name = $1`, name)
	if err != nil {
		return connectors.Connector{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[connectors.Connector])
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
	return pgx.CollectRows(rows, pgx.RowToStructByName[connectors.Connector])
}

// Remove deletes the connector name; its tools go with it by the foreign key.
func (s *Store) Remove(ctx context.Context, name string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM connectors WHERE name = $1`, name)
	return affected(tag.RowsAffected(), err)
}

// setSignIn keeps the link $2 of the connector $1 unless the connector holds one, or, $2 empty, that there is none,
// and returns the link the connector then holds.
const setSignIn = `UPDATE connectors SET sign_in = CASE WHEN $2 = '' OR sign_in = '' THEN $2 ELSE sign_in END
	WHERE name = $1 RETURNING sign_in`

// SetSignIn keeps link as the link of the sign-in under way to the connector name, unless it holds one, or that
// there is none, and returns the link it then holds, in one statement.
func (s *Store) SetSignIn(ctx context.Context, name, link string) (string, error) {
	var held string
	err := s.pool.QueryRow(ctx, setSignIn, name, link).Scan(&held)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", connectors.ErrNotFound
	}
	return held, err
}

// ReplaceTools gives replace the tools of the connector name and keeps those it returns, marks it connected and ends
// its sign-in, in one transaction that holds the connector's row locked, as SetState does.
func (s *Store) ReplaceTools(ctx context.Context, name string, replace func(present []connectors.Tool) []connectors.Tool) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE connectors SET connected_at = now(), sign_in = '' WHERE name = $1`, name)
		if err := affected(tag.RowsAffected(), err); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectTools, name)
		if err != nil {
			return err
		}
		present, err := pgx.CollectRows(rows, pgx.RowToStructByName[connectors.Tool])
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM connector_tools WHERE connector = $1`, name); err != nil {
			return err
		}
		for _, t := range replace(present) {
			if _, err := tx.Exec(ctx, `INSERT INTO connector_tools (connector, position, name, description, input_schema, state)
				VALUES ($1, $2, $3, $4, $5, $6)`, name, t.Position, t.Name, t.Description, t.InputSchema, t.State); err != nil {
				return err
			}
		}
		return nil
	})
}

// Tools returns the tools of the connector name, by position, or connectors.ErrNotFound when there is no connector.
func (s *Store) Tools(ctx context.Context, name string) ([]connectors.Tool, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM connectors WHERE name = $1)`, name).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, connectors.ErrNotFound
	}
	rows, err := s.pool.Query(ctx, selectTools+` ORDER BY position`, name)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[connectors.Tool])
}

// SetState sets the state of the kept tools of the connector name that tools names, in one transaction that holds
// the connector's row locked, so that it lands before or after a replacement of the tools.
func (s *Store) SetState(ctx context.Context, name string, tools []string, st connectors.State) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `SELECT FROM connectors WHERE name = $1 FOR UPDATE`, name)
		if err := affected(tag.RowsAffected(), err); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE connector_tools SET state = $3 WHERE connector = $1 AND name = ANY($2)`,
			name, tools, st)
		return err
	})
}

// affected returns err, or connectors.ErrNotFound when the statement changed no row.
func affected(rows int64, err error) error {
	if err == nil && rows == 0 {
		return connectors.ErrNotFound
	}
	return err
}
