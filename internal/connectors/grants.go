package connectors

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// grants keeps the sign-in of each connector, its grant, in the secret grantName of the connector.
type grants struct {
	secrets secrets.Store
}

// kept returns the kept grant of the connector name, or nil when none is kept.
func (g grants) kept(ctx context.Context, name string) (*mcp.Grant, error) {
	value, err := g.secrets.Get(ctx, grantName(name))
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	}
	var kept mcp.Grant
	if err := json.Unmarshal([]byte(value), &kept); err != nil {
		return nil, err
	}
	return &kept, nil
}

// put keeps the grant of the connector name.
func (g grants) put(ctx context.Context, name string, grant mcp.Grant) error {
	value, err := json.Marshal(grant) //nolint:gosec // G117: the grant goes into the store of secrets, sealed.
	if err != nil {
		return err
	}
	return g.secrets.Put(ctx, grantName(name), string(value))
}

// delete deletes the grant of the connector name.
func (g grants) delete(ctx context.Context, name string) error {
	return g.secrets.Delete(ctx, grantName(name))
}

// grantName returns the name of the secret of the sign-in of the connector name in the store of secrets.
func grantName(name string) string {
	return "oauth/" + name
}

// grantOf is the grant of the sign-in of one connector of the manager, changed under the connector's lock.
type grantOf struct {
	manager *Manager
	name    string
}

// Update changes the kept grant of the connector under its lock. A grant of a connector that is removed is not kept:
// the store's ErrNotFound is the error.
func (o grantOf) Update(ctx context.Context, change func(kept *mcp.Grant) (*mcp.Grant, error)) error {
	m := o.manager
	return m.locks.under(o.name, func() error {
		kept, err := m.grants.kept(ctx, o.name)
		if err != nil {
			return err
		}
		next, err := change(kept)
		if err != nil || next == nil {
			return err
		}
		if _, err := m.store.Get(ctx, o.name); err != nil {
			return err
		}
		return m.grants.put(ctx, o.name, *next)
	})
}
