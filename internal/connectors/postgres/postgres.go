// Package postgres keeps the connectors in the tables connectors and connector_tools of Postgres.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// selectConnector reads the columns of a connectorRow.
const selectConnector = `SELECT name, title, url, transport, headers, connected_at IS NOT NULL AS connected FROM connectors`

// selectTools reads the columns of a toolRow of the connector $1.
const selectTools = `SELECT position, name, description, input_schema, state FROM connector_tools WHERE connector = $1`

// connectorRow is a row of the table connectors.
type connectorRow struct {
	Name      string              `db:"name"`
	Title     string              `db:"title"`
	URL       string              `db:"url"`
	Transport string              `db:"transport"`
	Headers   []connectors.Header `db:"headers"`
	Connected bool                `db:"connected"`
}

func (r connectorRow) connector() connectors.Connector {
	return connectors.Connector{
		Name: r.Name, Title: r.Title, URL: r.URL, Transport: r.Transport, Headers: r.Headers, Connected: r.Connected,
	}
}

// toolRow is a row of the table connector_tools.
type toolRow struct {
	Position    int              `db:"position"`
	Name        string           `db:"name"`
	Description string           `db:"description"`
	InputSchema json.RawMessage  `db:"input_schema"`
	State       connectors.State `db:"state"`
}

// toolsOf returns the tools of the rows.
func toolsOf(rows []toolRow) []connectors.Tool {
	out := make([]connectors.Tool, 0, len(rows))
	for _, r := range rows {
		out = append(out, connectors.Tool{
			Position: r.Position, Name: r.Name, Description: r.Description, InputSchema: r.InputSchema, State: r.State,
		})
	}
	return out
}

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
	r, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[connectorRow])
	if errors.Is(err, pgx.ErrNoRows) {
		return connectors.Connector{}, connectors.ErrNotFound
	}
	return r.connector(), err
}

// List returns every connector, by name.
func (s *Store) List(ctx context.Context) ([]connectors.Connector, error) {
	rows, err := s.pool.Query(ctx, selectConnector+` ORDER BY name`)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[connectorRow])
	out := make([]connectors.Connector, 0, len(list))
	for _, r := range list {
		out = append(out, r.connector())
	}
	return out, err
}

// Remove deletes the connector name; its tools go with it by the foreign key.
func (s *Store) Remove(ctx context.Context, name string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM connectors WHERE name = $1`, name)
	return affected(tag.RowsAffected(), err)
}

// SetTools replaces the tools of the connector name, keeping the present state of every tool unchanged, and marks it
// connected, in one transaction.
func (s *Store) SetTools(ctx context.Context, name string, tools []connectors.Tool) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE connectors SET connected_at = now() WHERE name = $1`, name)
		if err := affected(tag.RowsAffected(), err); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, selectTools, name)
		if err != nil {
			return err
		}
		read, err := pgx.CollectRows(rows, pgx.RowToStructByName[toolRow])
		if err != nil {
			return err
		}
		present := toolsOf(read)
		if _, err := tx.Exec(ctx, `DELETE FROM connector_tools WHERE connector = $1`, name); err != nil {
			return err
		}
		for _, t := range tools {
			if j := slices.IndexFunc(present, t.Unchanged); j >= 0 {
				t.State = present[j].State
			}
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
	list, err := pgx.CollectRows(rows, pgx.RowToStructByName[toolRow])
	return toolsOf(list), err
}

// SetState sets the state of the tools of the connector name that tools names, in one transaction; it changes
// nothing and returns connectors.ErrNotFound when one of them is not kept.
func (s *Store) SetState(ctx context.Context, name string, tools []string, st connectors.State) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE connector_tools SET state = $3 WHERE connector = $1 AND name = ANY($2)`,
			name, tools, st)
		if err == nil && tag.RowsAffected() != int64(len(slices.Compact(slices.Sorted(slices.Values(tools))))) {
			return connectors.ErrNotFound
		}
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
