package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// vault is what Duq keeps of a connected server in the store of secrets, and how the server is reached with it.
type vault struct {
	secrets   secrets.Store
	publicURL string
	// renewals holds the mutex each connector's token is renewed under; mu guards it.
	mu       sync.Mutex
	renewals map[string]*sync.Mutex
}

// newVault returns the vault of the store of secrets keys, whose sign-ins are made by Duq at the public address
// publicURL.
func newVault(keys secrets.Store, publicURL string) *vault {
	return &vault{secrets: keys, publicURL: publicURL, renewals: map[string]*sync.Mutex{}}
}

// keys returns the kept values of the headers the owner gave for the connector name, by the header's name.
func (v *vault) keys(ctx context.Context, name string) (map[string]string, error) {
	keys := map[string]string{}
	value, err := v.secrets.Get(ctx, secretName(name))
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return keys, nil
	case err != nil:
		return nil, err
	}
	return keys, json.Unmarshal([]byte(value), &keys)
}

// headers returns the headers the server of c is sent: the kept values the owner gave, and the declared value of
// every required header that is not asked of the owner.
func (v *vault) headers(ctx context.Context, c Connector) (map[string]string, error) {
	headers, err := v.keys(ctx, c.Name)
	if err != nil {
		return nil, err
	}
	for _, h := range c.Headers {
		if h.Required && !asked(h.Value) {
			headers[h.Name] = h.Value
		}
	}
	return headers, nil
}

// server returns where the server of c is and what it is sent: its headers, and its kept sign-in.
func (v *vault) server(ctx context.Context, c Connector) (mcp.Server, error) {
	headers, err := v.headers(ctx, c)
	if err != nil {
		return mcp.Server{}, err
	}
	s := mcp.Server{URL: c.URL, Transport: c.Transport, Headers: headers}
	g, err := v.grant(ctx, c.Name)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return s, nil
	case err != nil:
		return mcp.Server{}, err
	}
	s.OAuth = v.oauth(c.Name, &g)
	return s, nil
}

// grant returns the kept sign-in of the connector name.
func (v *vault) grant(ctx context.Context, name string) (mcp.Grant, error) {
	var g mcp.Grant
	value, err := v.secrets.Get(ctx, grantName(name))
	if err != nil {
		return g, err
	}
	return g, json.Unmarshal([]byte(value), &g)
}

// oauth returns the sign-in of the sessions of the connector name, from the kept grant g or nil; the connector's
// renewals are made one at a time, each from the grant kept last.
func (v *vault) oauth(name string, g *mcp.Grant) *mcp.OAuth {
	v.mu.Lock()
	if _, ok := v.renewals[name]; !ok {
		v.renewals[name] = &sync.Mutex{}
	}
	renewals := v.renewals[name]
	v.mu.Unlock()
	return &mcp.OAuth{
		Client: ClientDocument(v.publicURL), Grant: g, Keep: v.keep(name), Renewals: renewals,
		Kept: func(ctx context.Context) (mcp.Grant, error) { return v.grant(ctx, name) },
	}
}

// keep returns the function that keeps a grant of the connector name as its secret.
func (v *vault) keep(name string) func(context.Context, mcp.Grant) error {
	return func(ctx context.Context, g mcp.Grant) error {
		value, err := json.Marshal(g) //nolint:gosec // G117: the grant goes into the store of secrets, sealed.
		if err != nil {
			return err
		}
		return v.secrets.Put(ctx, grantName(name), string(value))
	}
}

// setKeys keeps the values of the headers the owner gave for the connector name, by the header's name.
func (v *vault) setKeys(ctx context.Context, name string, keys map[string]string) error {
	value, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	return v.secrets.Put(ctx, secretName(name), string(value))
}

// forget deletes the kept keys and sign-in of the connector name.
func (v *vault) forget(ctx context.Context, name string) error {
	return errors.Join(v.secrets.Delete(ctx, secretName(name)), v.secrets.Delete(ctx, grantName(name)))
}

// grantName returns the name of the secret of the sign-in of the connector name in the store of secrets.
func grantName(name string) string {
	return "oauth/" + name
}

// secretName returns the name of the secret of the connector name in the store of secrets.
func secretName(name string) string {
	return "connector/" + name
}

// waiting returns the first header of c that is required and asked of the owner and has no kept value in keys, and
// whether there is one.
func waiting(c Connector, keys map[string]string) (Header, bool) {
	for _, h := range c.Headers {
		if _, kept := keys[h.Name]; h.Required && asked(h.Value) && !kept {
			return h, true
		}
	}
	return Header{}, false
}
