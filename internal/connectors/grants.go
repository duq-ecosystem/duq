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

// of returns the kept grant of the connector c when it was given for the address of c, or nil: a grant given for
// another address, or kept without one by an earlier version of Duq, is not the connector's, and c is signed out.
func (g grants) of(ctx context.Context, c Connector) (*mcp.Grant, error) {
	kept, err := g.kept(ctx, c.Name)
	if err != nil || kept == nil || kept.Address != c.URL {
		return nil, err
	}
	return kept, nil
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

// errNotKept is the error of a renewal of a grant that is no longer the one kept.
var errNotKept = errors.New("the sign-in is no longer kept")

// grantOf is the grant of the sign-in of one connector of the manager. It is read and written under the connector's
// lock, and the lock is never held across a request: a renewal reads under it, asks the token endpoint outside it,
// and writes under it again.
type grantOf struct {
	manager *Manager
	name    string
}

// Keep keeps the grant a sign-in was given; a connector that is removed, or kept at another address than the one the
// grant was given for, keeps none: the store's ErrNotFound is the error.
func (o grantOf) Keep(ctx context.Context, g mcp.Grant) error {
	m := o.manager
	return m.locks.under(ctx, o.name, func() error {
		c, err := m.store.Get(ctx, o.name)
		switch {
		case err != nil:
			return err
		case c.URL != g.Address:
			return ErrNotFound
		}
		return m.grants.put(ctx, o.name, g)
	})
}

// Renew returns the kept grant, renewed by renew when its token is not valid. The renewal is a flight of its own,
// joined by every call while it is in flight, so that one request renews it: it runs in a context that keeps the
// values of ctx, the HTTP client of the sign-in among them, outlives ctx, and ends within the time of a step of a
// sign-in; a call waits for it within ctx. A grant renewed is kept even when the call that started it has ended.
func (o grantOf) Renew(ctx context.Context, renew func(context.Context, mcp.Grant) (mcp.Grant, error)) (mcp.Grant, error) {
	m := o.manager
	fl := m.renewals.fly(o.name, func() (mcp.Grant, error) {
		flying, cancel := context.WithTimeout(context.WithoutCancel(ctx), m.signIns.config.Step)
		defer cancel()
		return o.renewed(flying, renew)
	})
	select {
	case <-fl.done:
		return fl.grant, fl.err
	case <-ctx.Done():
		return mcp.Grant{}, ctx.Err()
	}
}

// renewed returns the kept grant, renewed by renew outside the connector's lock when its token is not valid, and
// keeps it when the connector and its grant are still the ones read. A renewed grant of a connector removed, moved
// or signed in to again meanwhile is not kept.
func (o grantOf) renewed(ctx context.Context, renew func(context.Context, mcp.Grant) (mcp.Grant, error)) (mcp.Grant, error) {
	c, kept, err := o.read(ctx)
	switch {
	case err != nil:
		return mcp.Grant{}, err
	case kept.Token.Valid():
		return kept, nil
	}
	next, err := renew(ctx, kept)
	if err != nil {
		return mcp.Grant{}, err
	}
	m := o.manager
	return next, m.locks.under(ctx, o.name, func() error {
		now, still, err := o.current(ctx)
		switch {
		case err != nil:
			return err
		case now.URL != c.URL || still.Token.RefreshToken != kept.Token.RefreshToken:
			return errNotKept
		}
		return m.grants.put(ctx, o.name, next)
	})
}

// read returns the connector and its kept grant, read under its lock.
func (o grantOf) read(ctx context.Context) (Connector, mcp.Grant, error) {
	var c Connector
	var g mcp.Grant
	err := o.manager.locks.under(ctx, o.name, func() error {
		var err error
		c, g, err = o.current(ctx)
		return err
	})
	return c, g, err
}

// current returns the connector and its grant, read under a lock its caller holds; a connector removed is the
// store's ErrNotFound, and one without a grant of its address errNotKept.
func (o grantOf) current(ctx context.Context) (Connector, mcp.Grant, error) {
	m := o.manager
	c, err := m.store.Get(ctx, o.name)
	if err != nil {
		return Connector{}, mcp.Grant{}, err
	}
	g, err := m.grants.of(ctx, c)
	switch {
	case err != nil:
		return Connector{}, mcp.Grant{}, err
	case g == nil:
		return Connector{}, mcp.Grant{}, errNotKept
	}
	return c, *g, nil
}
