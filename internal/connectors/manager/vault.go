package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// newVault returns the vault of the store of secrets keys, whose sign-ins are made by Duq as the client.
func newVault(keys secrets.Store, client connectors.ClientMetadata) *vault {
	return &vault{secrets: keys, client: client, renewal: make(chan struct{}, 1)}
}

// keys returns the kept values of the headers the owner gave for the connector name, by the header's name.
func (v *vault) keys(ctx context.Context, name string) (map[string]string, error) {
	keys, err := readSecret[map[string]string](ctx, v.secrets, secrets.Connector(name))
	if errors.Is(err, secrets.ErrNotFound) {
		return map[string]string{}, nil
	}
	return keys, err
}

// headers returns the headers the server of c is sent: the kept values the owner gave, and the declared value of
// every required header that is not asked of the owner.
func (v *vault) headers(ctx context.Context, c connectors.Connector) (map[string]string, error) {
	headers, err := v.keys(ctx, c.Name)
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
	g, err := v.grant(ctx, c.Name)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return s, nil
	case err != nil:
		return connectors.Server{}, err
	}
	s.OAuth = v.oauth(c.Name, g)
	return s, nil
}

// grant returns the kept sign-in of the connector name.
func (v *vault) grant(ctx context.Context, name string) (json.RawMessage, error) {
	return readSecret[json.RawMessage](ctx, v.secrets, secrets.OAuth(name))
}

// oauth returns the sign-in of the sessions of the connector name, from the kept grant g or none.
func (v *vault) oauth(name string, g json.RawMessage) *connectors.OAuth {
	return &connectors.OAuth{Client: v.client, Grant: g, Grants: grants{vault: v, name: name}}
}

// grants is the grant of the connector name kept as its secret, renewed while it holds the vault's one place of
// renewal.
type grants struct {
	vault *vault
	name  string
}

func (g grants) Keep(ctx context.Context, grant json.RawMessage) error {
	return writeSecret(ctx, g.vault.secrets, secrets.OAuth(g.name), grant)
}

func (g grants) Renew(ctx context.Context, renew func(kept json.RawMessage) (json.RawMessage, error)) error {
	g.vault.renewal <- struct{}{}
	defer func() { <-g.vault.renewal }()
	kept, err := g.vault.grant(ctx, g.name)
	if err != nil {
		return err
	}
	renewed, err := renew(kept)
	if err != nil {
		return err
	}
	return g.Keep(ctx, renewed)
}

// setKeys keeps the values of the headers the owner gave for the connector name, by the header's name.
func (v *vault) setKeys(ctx context.Context, name string, keys map[string]string) error {
	return writeSecret(ctx, v.secrets, secrets.Connector(name), keys)
}

// errStore marks an error of the store of secrets: a failure of the core, never of a server.
var errStore = errors.New("the store of secrets failed")

// apart returns err as the failure of a server, or, when it holds an error of the store of secrets, as the core's.
func apart(err error) (failed, core error) {
	if errors.Is(err, errStore) {
		return nil, err
	}
	return err, nil
}

// readSecret returns the secret name of the store as the JSON value it holds; an error of the store is marked by
// errStore.
func readSecret[T any](ctx context.Context, store secrets.Store, name secrets.Name) (T, error) {
	var v T
	value, err := store.Get(ctx, name)
	if err != nil {
		return v, fmt.Errorf("%w: %w", errStore, err)
	}
	return v, json.Unmarshal([]byte(value), &v)
}

// writeSecret keeps v as the JSON value of the secret name of the store; an error of the store is marked by
// errStore.
func writeSecret[T any](ctx context.Context, store secrets.Store, name secrets.Name, v T) error {
	value, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := store.Put(ctx, name, string(value)); err != nil {
		return fmt.Errorf("%w: %w", errStore, err)
	}
	return nil
}

// forget deletes the kept keys and sign-in of the connector name while it holds the one place of renewal.
func (v *vault) forget(ctx context.Context, name string) error {
	v.renewal <- struct{}{}
	defer func() { <-v.renewal }()
	return errors.Join(v.secrets.Delete(ctx, secrets.Connector(name)), v.secrets.Delete(ctx, secrets.OAuth(name)))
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
