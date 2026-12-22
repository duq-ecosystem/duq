package manager

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// vault is what Duq keeps of a connected server in the store of secrets, and how the server is reached with it.
type vault struct {
	secrets secrets.Store
	// client is the client Duq is known as in its sign-ins.
	client connectors.ClientMetadata
	// renewal is the one place a renewal of a grant, or the deletion of one, takes.
	renewal chan struct{}
}

// keys returns the kept values of the headers the owner gave for the connector c, by the header's name.
func (v *vault) keys(ctx context.Context, c connectors.Connector) (map[string]string, error) {
	keys, err := kept[map[string]string](ctx, v, c, secrets.Connector)
	if errors.Is(err, secrets.ErrNotFound) {
		return map[string]string{}, nil
	}
	return keys, err
}

// kept returns the secret of the connector c that name names by the identity of c, or secrets.ErrNotFound. A
// connector that is not kept has no identity, and so no secret: nothing is read for it.
func kept[T any](ctx context.Context, v *vault, c connectors.Connector, name func(id string) secrets.Name) (T, error) {
	if c.ID == "" {
		var none T
		return none, secrets.ErrNotFound
	}
	return readSecret[T](ctx, v.secrets, name(c.ID))
}

// headers returns the headers the server of c is sent: the kept values the owner gave, and the declared value of
// every required header that is not asked of the owner.
func (v *vault) headers(ctx context.Context, c connectors.Connector) (map[string]string, error) {
	headers, err := v.keys(ctx, c)
	if err != nil {
		return nil, err
	}
	ask := asked(c.Headers)
	for _, h := range c.Headers {
		if h.Required && !slices.Contains(ask, h) {
			headers[h.Name] = h.Value
		}
	}
	return headers, nil
}

// server returns where the server of c is and what it is sent: its headers, and its kept sign-in.
func (v *vault) server(ctx context.Context, c connectors.Connector) (connectors.Server, error) {
	headers, err := v.headers(ctx, c)
	if err != nil {
		return connectors.Server{}, err
	}
	s := connectors.Server{URL: c.URL, Transport: c.Transport, Headers: headers}
	g, err := kept[json.RawMessage](ctx, v, c, secrets.OAuth)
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
	return &connectors.OAuth{Client: v.client, Grant: g, Grants: grants{vault: v, of: of}}
}

// grants is the grant of the connector of kept as its secret, renewed while it holds the vault's one place of renewal.
type grants struct {
	vault *vault
	of    *connectors.Connector
}

func (g grants) Keep(ctx context.Context, grant json.RawMessage) error {
	return writeSecret(ctx, g.vault.secrets, secrets.OAuth(g.of.ID), grant)
}

func (g grants) Renew(ctx context.Context, renew func(kept json.RawMessage) (json.RawMessage, error)) error {
	if err := g.vault.renewing(ctx); err != nil {
		return err
	}
	defer func() { <-g.vault.renewal }()
	held, err := kept[json.RawMessage](ctx, g.vault, *g.of, secrets.OAuth)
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
	return g.Keep(ctx, renewed)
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

// forget deletes the kept keys and sign-in of the connector c while it holds the one place of renewal. It comes
// before the deletion of the connector's row: the secrets and the row are kept behind two ports, which no transaction
// spans, and in this order a removal that fails leaves no secret without its connector.
func (v *vault) forget(ctx context.Context, c connectors.Connector) error {
	if err := v.renewing(ctx); err != nil {
		return err
	}
	defer func() { <-v.renewal }()
	return errors.Join(v.secrets.Delete(ctx, secrets.Connector(c.ID)), v.secrets.Delete(ctx, secrets.OAuth(c.ID)))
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
