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
const selectConnector = `SELECT name, title, url, transport, headers, connected_at IS NOT NULL FROM connectors`

// Store keeps the connectors and their tools.
type Store struct {
	pool *pgxpool.Pool
}

var _ connectors.Store = (*Store)(nil)

// New returns the store in the database of pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Add keeps the connector, not connected, or returns connectors.ErrExists when its name is taken.
func (s *Store) Add(ctx context.Context, c connectors.Connector) error {
	headers, err := json.Marshal(c.Headers)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO connectors (name, title, url, transport, headers)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (name) DO NOTHING`, c.Name, c.Title, c.URL, c.Transport, headers)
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

// SetTools replaces the tools of the connector name and marks it connected, in one transaction. The rows of the tools
// kept are updated in place, so that a SetState waiting for one of them sets it under its name: an unchanged tool
// keeps its state, a changed one takes the given state unless it is off, a new one is inserted, and a gone one is
// deleted unless it is off, which stays after the new ones.
func (s *Store) SetTools(ctx context.Context, name string, tools []connectors.Tool) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE connectors SET connected_at = now() WHERE name = $1`, name)
		if err := affected(tag.RowsAffected(), err); err != nil {
			return err
		}
		names := make([]string, 0, len(tools))
		for _, t := range tools {
			names = append(names, t.Name)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM connector_tools WHERE connector = $1 AND NOT (name = ANY($2)) AND state <> 'off'`,
			name, names); err != nil {
			return err
		}
		// The positions move out of the way of the new ones, which the primary key holds unique.
		if _, err := tx.Exec(ctx, `UPDATE connector_tools SET position = -1 - position WHERE connector = $1`, name); err != nil {
			return err
		}
		for _, t := range tools {
			if err := setTool(ctx, tx, name, t); err != nil {
				return err
			}
		}
		// A tool that is off and not among the new ones stays, after them, in its order.
		_, err = tx.Exec(ctx, `UPDATE connector_tools SET position = $3 + kept.rank
			FROM (SELECT name, row_number() OVER (ORDER BY position DESC) - 1 AS rank FROM connector_tools
				WHERE connector = $1 AND NOT (name = ANY($2))) AS kept
			WHERE connector_tools.connector = $1 AND connector_tools.name = kept.name`, name, names, len(tools))
		return err
	})
}

// setTool updates the row of the tool t of the connector name in tx, keeping its state when it is off or its
// description and schema are unchanged, or inserts it.
func setTool(ctx context.Context, tx pgx.Tx, name string, t connectors.Tool) error {
	tag, err := tx.Exec(ctx, `UPDATE connector_tools SET position = $3,
		state = CASE WHEN state = 'off' OR description = $4 AND input_schema::text = $5 THEN state ELSE $6 END,
		description = $4, input_schema = $5::json
		WHERE connector = $1 AND name = $2`, name, t.Name, t.Position, t.Description, string(t.InputSchema), t.State)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO connector_tools (connector, position, name, description, input_schema, state)
		VALUES ($1, $2, $3, $4, $5, $6)`, name, t.Position, t.Name, t.Description, t.InputSchema, t.State)
	return err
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
	rows, err := s.pool.Query(ctx, `SELECT position, name, description, input_schema, state FROM connector_tools
		WHERE connector = $1 ORDER BY position`, name)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[connectors.Tool])
}

// SetState sets the state of the tools of the connector named, by their names, in one statement.
func (s *Store) SetState(ctx context.Context, connector string, tools []string, st connectors.State) error {
	tag, err := s.pool.Exec(ctx, `UPDATE connector_tools SET state = $3 WHERE connector = $1 AND name = ANY($2)`,
		connector, tools, st)
	return affected(tag.RowsAffected(), err)
}

// affected returns err, or connectors.ErrNotFound when the statement changed no row.
func affected(rows int64, err error) error {
	if err == nil && rows == 0 {
		return connectors.ErrNotFound
	}
	return err
}
