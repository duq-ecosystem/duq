package manager

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// vault is what Duq keeps of a connected server in the store of secrets, and how the server is reached with it.
type vault struct {
	secrets secrets.Store
	// client is the client Duq is known as in its sign-ins.
	client connectors.ClientMetadata
	// renewal is the one place a grant is renewed in: renewals are made one at a time.
	renewal chan struct{}
}

// keys returns the kept values of the headers the owner gave for the connector c, by the header's name.
func (v *vault) keys(ctx context.Context, c connectors.Connector) (map[string]string, error) {
	keys, err := readSecret[map[string]string](ctx, v.secrets, secrets.Connector(c.ID))
	if errors.Is(err, secrets.ErrNotFound) {
		return map[string]string{}, nil
	}
	return keys, err
}

// headers returns the headers the server of c is sent: the kept values the owner gave, and the declared value of
// every other header that has a constant one.
func (v *vault) headers(ctx context.Context, c connectors.Connector) (map[string]string, error) {
	headers, err := v.keys(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, h := range c.Headers {
		if _, given := headers[h.Name]; !given && constant(h.Value) {
			headers[h.Name] = h.Value
		}
	}
	return headers, nil
}

// baseServer returns where the server of c is and the headers it is sent, without any OAuth grant.
func (v *vault) baseServer(ctx context.Context, c connectors.Connector) (connectors.Server, error) {
	headers, err := v.headers(ctx, c)
	if err != nil {
		return connectors.Server{}, err
	}
	return connectors.Server{URL: c.URL, Transport: c.Transport, Headers: headers, Package: c.Package}, nil
}

// server returns where the server of c is and what it is sent: its headers, and its kept sign-in.
func (v *vault) server(ctx context.Context, c connectors.Connector) (connectors.Server, error) {
	if c.OAuth != nil {
		s, _, err := v.serverForAccount(ctx, c, "")
		return s, err
	}
	s, err := v.baseServer(ctx, c)
	if err != nil {
		return connectors.Server{}, err
	}
	g, err := readSecret[json.RawMessage](ctx, v.secrets, secrets.OAuth(c.ID))
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return s, nil
	case err != nil:
		return connectors.Server{}, err
	}
	s.OAuth = v.oauth(&c, g)
	return s, nil
}

// oauth returns the sign-in of the sessions of the connector of, from the kept grant g or none. The grant is kept and
// renewed for the identity of holds at that moment: a connector that was not kept gets its identity with the
// link of its sign-in, before any grant.
func (v *vault) oauth(of *connectors.Connector, g json.RawMessage) *connectors.OAuth {
	return &connectors.OAuth{Client: v.client, Provider: of.OAuth.Clone(), Grant: g, Grants: grants{vault: v, of: of}}
}

// hasGrant reports whether the store of secrets holds a sign-in grant for the connector c.
func (v *vault) hasGrant(ctx context.Context, c connectors.Connector) (bool, error) {
	if c.OAuth != nil {
		names, _, err := v.accounts(ctx, c)
		return len(names) > 0, err
	}
	if c.ID == "" {
		return false, nil
	}
	_, err := v.secrets.Get(ctx, secrets.OAuth(c.ID))
	if errors.Is(err, secrets.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// grants is the grant of the connector of kept as its secret, renewed while it holds the vault's one place of renewal.
type grants struct {
	vault *vault
	of    *connectors.Connector
}

func (g grants) Keep(ctx context.Context, grant json.RawMessage) error {
	return put(ctx, g.vault, secrets.OAuth(g.of.ID), grant)
}

// Renew keeps what renew returns of the kept grant; a connector removed meanwhile keeps nothing, and its sign-in is
// removed with it.
func (g grants) Renew(ctx context.Context, renew func(kept json.RawMessage) (json.RawMessage, error)) error {
	if err := g.vault.renewing(ctx); err != nil {
		return err
	}
	defer func() { <-g.vault.renewal }()
	held, err := readSecret[json.RawMessage](ctx, g.vault.secrets, secrets.OAuth(g.of.ID))
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return connectors.ErrSignedOut
	case err != nil:
		return err
	}
	renewed, err := renew(held)
	if err != nil {
		return err
	}
	err = writeSecret(ctx, g.vault.secrets, secrets.OAuth(g.of.ID), renewed)
	if errors.Is(err, secrets.ErrNoConnector) {
		return connectors.ErrSignedOut
	}
	return err
}

// put keeps value as the secret name of a connector, in one write, which the store refuses for a connector that is
// not kept: it keeps nothing then and returns connectors.ErrNotFound.
func put[T any](ctx context.Context, v *vault, name secrets.Name, value T) error {
	err := writeSecret(ctx, v.secrets, name, value)
	if errors.Is(err, secrets.ErrNoConnector) {
		return connectors.ErrNotFound
	}
	return err
}

// renewing takes the one place of renewal, which its caller empties, or returns the error of ctx when ctx ends first.
func (v *vault) renewing(ctx context.Context) error {
	select {
	case v.renewal <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// readSecret returns the secret name of the store as the JSON value it holds, or secrets.ErrNotFound.
func readSecret[T any](ctx context.Context, store secrets.Store, name secrets.Name) (T, error) {
	var v T
	value, err := store.Get(ctx, name)
	if err != nil {
		return v, err
	}
	return v, json.Unmarshal([]byte(value), &v)
}

// writeSecret keeps v as the JSON value of the secret name of the store.
func writeSecret[T any](ctx context.Context, store secrets.Store, name secrets.Name, v T) error {
	value, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return store.Put(ctx, name, string(value))
}

// waiting returns the first header of c asked of the owner that has no kept value in keys, and whether there is one.
func waiting(c connectors.Connector, keys map[string]string) (connectors.Header, bool) {
	for _, h := range asked(c.Headers) {
		if _, kept := keys[h.Name]; !kept {
			return h, true
		}
	}
	return connectors.Header{}, false
}
