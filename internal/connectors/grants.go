package connectors

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// grants keeps the sign-in of each connector, its grant, in the secret grantName of the connector's ID.
type grants struct {
	secrets secrets.Store
}

// of returns the kept grant of the connector c when it was given for the address of c, or nil: a grant kept without
// an address by a version of Duq before the connector's ID, which may have been given for another server of its
// name, is not the connector's, and c is signed out.
func (g grants) of(ctx context.Context, c Connector) (*mcp.Grant, error) {
	value, err := g.secrets.Get(ctx, grantName(c.ID))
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
	if kept.Address != c.URL {
		return nil, nil
	}
	return &kept, nil
}

// signedIn returns the kept grant of the connector c; one without a grant of its address is errNotKept.
func (g grants) signedIn(ctx context.Context, c Connector) (mcp.Grant, error) {
	kept, err := g.of(ctx, c)
	switch {
	case err != nil:
		return mcp.Grant{}, err
	case kept == nil:
		return mcp.Grant{}, errNotKept
	}
	return *kept, nil
}

// put keeps the grant of the connector c.
func (g grants) put(ctx context.Context, c Connector, grant mcp.Grant) error {
	value, err := json.Marshal(grant) //nolint:gosec // G117: the grant goes into the store of secrets, sealed.
	if err != nil {
		return err
	}
	return g.secrets.Put(ctx, grantName(c.ID), string(value))
}

// delete deletes the grant of the connector c.
func (g grants) delete(ctx context.Context, c Connector) error {
	return g.secrets.Delete(ctx, grantName(c.ID))
}

// grantName returns the name of the secret of the sign-in of the connector of the ID in the store of secrets.
func grantName(id string) string {
	return "oauth/" + id
}

// errNotKept is the error of a renewal of a grant that is no longer the one kept.
var errNotKept = errors.New("the sign-in is no longer kept")

// grantOf is the grant of the sign-in of one connector of the manager, the one of its ID: a connector kept later under
// its name is not it. It is read and written under the connector's lock, and the lock is never held across a request:
// a renewal reads under it, asks the token endpoint outside it, and writes under it again.
type grantOf struct {
	manager   *Manager
	connector Connector
}

// Keep keeps the grant a sign-in was given; a connector that is no longer kept keeps none: the store's ErrNotFound is
// the error.
func (o grantOf) Keep(ctx context.Context, g mcp.Grant) error {
	m := o.manager
	return m.under(ctx, o.connector, func(c Connector) error {
		return m.grants.put(ctx, c, g)
	})
}

// Renew returns the kept grant, renewed by renew when its token is not valid. The renewal is a flight of its own,
// joined by every call while it is in flight, so that one request renews it: it runs in a context that keeps the
// values of ctx, the HTTP client of the sign-in among them, outlives ctx, and ends within the time of a step of a
// sign-in; a call waits for it within ctx. A grant renewed is kept even when the call that started it has ended.
func (o grantOf) Renew(ctx context.Context, renew func(context.Context, mcp.Grant) (mcp.Grant, error)) (mcp.Grant, error) {
	m := o.manager
	fl := m.renewals.fly(o.connector.ID, func() (mcp.Grant, error) {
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
// keeps it when the connector is still kept and its grant is still the one read. A renewed grant of a connector
// removed or signed in to again meanwhile is not kept.
func (o grantOf) renewed(ctx context.Context, renew func(context.Context, mcp.Grant) (mcp.Grant, error)) (mcp.Grant, error) {
	m := o.manager
	var kept mcp.Grant
	err := m.under(ctx, o.connector, func(c Connector) error {
		var err error
		kept, err = m.grants.signedIn(ctx, c)
		return err
	})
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
	return next, m.under(ctx, o.connector, func(c Connector) error {
		still, err := m.grants.signedIn(ctx, c)
		switch {
		case err != nil:
			return err
		case still.Token.RefreshToken != kept.Token.RefreshToken:
			return errNotKept
		}
		return m.grants.put(ctx, c, next)
	})
}
