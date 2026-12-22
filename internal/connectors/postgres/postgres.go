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

// columns are the columns of a connectors.Connector, by the names of its fields.
const columns = `id, name, title, url, transport, headers, connected_at IS NOT NULL AS connected, sign_in`

// selectListed reads every connector with its tools, by the connector's name and the tool's position: one row per
// tool, and one row without a tool for a connector that has none.
const selectListed = `SELECT c.id, c.name, c.title, c.url, c.transport, c.headers, c.connected_at IS NOT NULL, c.sign_in,
	t.connector IS NOT NULL, COALESCE(t.position, 0), COALESCE(t.name, ''), COALESCE(t.description, ''),
	COALESCE(t.input_schema, 'null'), COALESCE(t.state, '')
	FROM connectors c LEFT JOIN connector_tools t ON t.connector = c.name`

// byPosition orders the rows of selectListed.
const byPosition = ` ORDER BY c.name, t.position`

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

// Add keeps the connector, not connected and with no sign-in under way, unless one of its name is kept, and returns
// the connector kept under the name, in one statement: the update of a kept name changes nothing and returns its row.
func (s *Store) Add(ctx context.Context, c connectors.Connector) (connectors.Connector, error) {
	headers, err := json.Marshal(c.Headers)
	if err != nil {
		return connectors.Connector{}, err
	}
	rows, err := s.pool.Query(ctx, `INSERT INTO connectors (name, title, url, transport, headers)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		RETURNING `+columns, c.Name, c.Title, c.URL, c.Transport, headers)
	if err != nil {
		return connectors.Connector{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[connectors.Connector])
}

// Get returns the connector name, or connectors.ErrNotFound.
func (s *Store) Get(ctx context.Context, name string) (connectors.Connector, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+` FROM connectors WHERE name = $1`, name)
	if err != nil {
		return connectors.Connector{}, err
	}
	c, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[connectors.Connector])
	if errors.Is(err, pgx.ErrNoRows) {
		return connectors.Connector{}, connectors.ErrNotFound
	}
	return c, err
}

// List returns every connector, by name, each with its tools, by position, in one statement.
func (s *Store) List(ctx context.Context) ([]connectors.Listed, error) {
	return s.listed(ctx, selectListed+byPosition)
}

// listed returns the connectors the statement of selectListed reads, each with its tools.
func (s *Store) listed(ctx context.Context, statement string, arguments ...any) ([]connectors.Listed, error) {
	rows, err := s.pool.Query(ctx, statement, arguments...)
	if err != nil {
		return nil, err
	}
	var list []connectors.Listed
	var c connectors.Connector
	var t connectors.Tool
	var has bool
	_, err = pgx.ForEachRow(rows, []any{
		&c.ID, &c.Name, &c.Title, &c.URL, &c.Transport, &c.Headers, &c.Connected, &c.SignIn,
		&has, &t.Position, &t.Name, &t.Description, &t.InputSchema, &t.State,
	}, func() error {
		if len(list) == 0 || list[len(list)-1].Connector.ID != c.ID {
			list = append(list, connectors.Listed{Connector: c})
		}
		if has {
			list[len(list)-1].Tools = append(list[len(list)-1].Tools, t)
		}
		c.Headers, t.InputSchema = nil, nil
		return nil
	})
	return list, err
}

// Remove deletes the connector c; its tools go with it by the foreign key.
func (s *Store) Remove(ctx context.Context, c connectors.Connector) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM connectors WHERE id = $1`, c.ID)
	return err
}

// setSignIn keeps the link $2 of the connector $1 unless the connector holds one, or, $2 empty, that there is none,
// and returns the link the connector then holds.
const setSignIn = `UPDATE connectors SET sign_in = CASE WHEN $2 = '' OR sign_in = '' THEN $2 ELSE sign_in END
	WHERE id = $1 RETURNING sign_in`

// SetSignIn keeps link as the link of the sign-in under way to the connector c, unless it holds one, or that
// there is none, and returns the link it then holds, in one statement.
func (s *Store) SetSignIn(ctx context.Context, c connectors.Connector, link string) (string, error) {
	var held string
	err := s.pool.QueryRow(ctx, setSignIn, c.ID, link).Scan(&held)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", connectors.ErrNotFound
	}
	return held, err
}

// ReplaceTools gives replace the tools of the connector c and keeps those it returns, marks it connected and ends
// its sign-in, in one transaction that holds the connector's row, taken by its identity, locked, as SetState does:
// the name of that row is the name of c until the transaction ends.
func (s *Store) ReplaceTools(ctx context.Context, c connectors.Connector, replace func(present []connectors.Tool) []connectors.Tool) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE connectors SET connected_at = now(), sign_in = '' WHERE id = $1`, c.ID)
		if err := affected(tag.RowsAffected(), err); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT position, name, description, input_schema, state FROM connector_tools WHERE connector = $1`, c.Name)
		if err != nil {
			return err
		}
		present, err := pgx.CollectRows(rows, pgx.RowToStructByName[connectors.Tool])
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM connector_tools WHERE connector = $1`, c.Name); err != nil {
			return err
		}
		for _, t := range replace(present) {
			if _, err := tx.Exec(ctx, `INSERT INTO connector_tools (connector, position, name, description, input_schema, state)
				VALUES ($1, $2, $3, $4, $5, $6)`, c.Name, t.Position, t.Name, t.Description, t.InputSchema, t.State); err != nil {
				return err
			}
		}
		return nil
	})
}

// Tools returns the tools of the connector c, by position, or connectors.ErrNotFound when it is not kept, in one
// statement.
func (s *Store) Tools(ctx context.Context, c connectors.Connector) ([]connectors.Tool, error) {
	list, err := s.listed(ctx, selectListed+` WHERE c.id = $1`+byPosition, c.ID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, connectors.ErrNotFound
	}
	return list[0].Tools, nil
}

// SetState sets the state of the kept tools of the connector c that tools names, in one transaction that holds the
// connector's row, taken by its identity, locked, so that it lands before or after a replacement of the tools.
func (s *Store) SetState(ctx context.Context, c connectors.Connector, tools []string, st connectors.State) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `SELECT FROM connectors WHERE id = $1 FOR UPDATE`, c.ID)
		if err := affected(tag.RowsAffected(), err); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE connector_tools SET state = $3 WHERE connector = $1 AND name = ANY($2)`,
			c.Name, tools, st)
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
