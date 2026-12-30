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
const columns = `id, name, title, description, url, transport, headers, connected_at IS NOT NULL AS connected, sign_in, package, oauth`

// selectListed reads every connector with the decisions about its tools, by the connector's name: one row per
// decision, and one row without a decision for a connector that has none.
const selectListed = `SELECT c.id, c.name, c.title, c.description, c.url, c.transport, c.headers, c.connected_at IS NOT NULL, c.sign_in, c.package, c.oauth,
	t.connector IS NOT NULL, COALESCE(t.name, ''), COALESCE(t.state, '')
	FROM connectors c LEFT JOIN connector_tools t ON t.connector = c.id ORDER BY c.name`

// Store keeps the connectors and the owner's decisions about their tools.
type Store struct {
	pool *pgxpool.Pool
}

var (
	_ connectors.Store     = (*Store)(nil)
	_ connectors.Decisions = (*Store)(nil)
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
	rows, err := s.pool.Query(ctx, `INSERT INTO connectors (name, title, description, url, transport, headers, package, oauth)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
		RETURNING `+columns, c.Name, c.Title, c.Description, c.URL, c.Transport, headers, c.Package, c.OAuth)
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

// List returns every connector, by name, each with its decisions, in one statement.
func (s *Store) List(ctx context.Context) ([]connectors.Listed, error) {
	rows, err := s.pool.Query(ctx, selectListed)
	if err != nil {
		return nil, err
	}
	var list []connectors.Listed
	var c connectors.Connector
	var decided bool
	var tool string
	var state connectors.State
	_, err = pgx.ForEachRow(rows, []any{
		&c.ID, &c.Name, &c.Title, &c.Description, &c.URL, &c.Transport, &c.Headers, &c.Connected, &c.SignIn, &c.Package, &c.OAuth, &decided, &tool, &state,
	}, func() error {
		if len(list) == 0 || list[len(list)-1].Connector.ID != c.ID {
			list = append(list, connectors.Listed{Connector: c, States: map[string]connectors.State{}})
		}
		if decided {
			list[len(list)-1].States[tool] = state
		}
		c.Headers, c.Package, c.OAuth = nil, nil, nil
		return nil
	})
	return list, err
}

// Remove deletes the connector c; its decisions and its secrets go with it by their foreign keys, in the one
// statement.
func (s *Store) Remove(ctx context.Context, c connectors.Connector) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM connectors WHERE id = $1`, c.ID)
	return err
}

// SetAddress keeps the address of the connector c and its transport, in one statement.
func (s *Store) SetAddress(ctx context.Context, c connectors.Connector, address, transport string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE connectors SET url = $2, transport = $3 WHERE id = $1`, c.ID, address, transport)
	if err == nil && tag.RowsAffected() == 0 {
		return connectors.ErrNotFound
	}
	return err
}

// SetName keeps the name and the title of the connector c, in one statement.
func (s *Store) SetName(ctx context.Context, c connectors.Connector, name, title string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE connectors SET name = $2, title = $3 WHERE id = $1`, c.ID, name, title)
	if err == nil && tag.RowsAffected() == 0 {
		return connectors.ErrNotFound
	}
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

// SetConnected marks the connector c connected and ends its sign-in, in one statement.
func (s *Store) SetConnected(ctx context.Context, c connectors.Connector) error {
	tag, err := s.pool.Exec(ctx, `UPDATE connectors SET connected_at = now(), sign_in = '' WHERE id = $1`, c.ID)
	if err == nil && tag.RowsAffected() == 0 {
		return connectors.ErrNotFound
	}
	return err
}

// SetState keeps st as the decision about every tool of the connector c that tools names, in one statement that holds
// the connector's row, taken by its identity, locked: a connector removed meanwhile is not kept, and none of its
// decisions is written.
func (s *Store) SetState(ctx context.Context, c connectors.Connector, tools []string, st connectors.State) error {
	var kept bool
	err := s.pool.QueryRow(ctx, `WITH kept AS (SELECT id FROM connectors WHERE id = $1 FOR UPDATE), decided AS (
			INSERT INTO connector_tools (connector, name, state)
			SELECT kept.id, t.name, $3 FROM kept, unnest($2::text[]) AS t (name)
			ON CONFLICT (connector, name) DO UPDATE SET state = EXCLUDED.state)
		SELECT EXISTS (SELECT FROM kept)`, c.ID, tools, st).Scan(&kept)
	if err == nil && !kept {
		return connectors.ErrNotFound
	}
	return err
}
