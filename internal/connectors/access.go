package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// keys returns the kept values of the headers the owner gave for the connector name, by the header's name.
func (m *Manager) keys(ctx context.Context, name string) (map[string]string, error) {
	keys := map[string]string{}
	value, err := m.secrets.Get(ctx, secretName(name))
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
func (m *Manager) headers(ctx context.Context, c Connector) (map[string]string, error) {
	headers, err := m.keys(ctx, c.Name)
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
func (m *Manager) server(ctx context.Context, c Connector) (mcp.Server, error) {
	headers, err := m.headers(ctx, c)
	if err != nil {
		return mcp.Server{}, err
	}
	s := mcp.Server{URL: c.URL, Transport: c.Transport, Headers: headers}
	g, err := m.grant(ctx, c.Name)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return s, nil
	case err != nil:
		return mcp.Server{}, err
	}
	s.OAuth = m.oauth(c.Name, &g)
	return s, nil
}

// grant returns the kept sign-in of the connector name.
func (m *Manager) grant(ctx context.Context, name string) (mcp.Grant, error) {
	var g mcp.Grant
	value, err := m.secrets.Get(ctx, grantName(name))
	if err != nil {
		return g, err
	}
	return g, json.Unmarshal([]byte(value), &g)
}

// oauth returns the sign-in of the sessions of the connector name, from the kept grant g or nil; the connector's
// renewals are made one at a time, each from the grant kept last.
func (m *Manager) oauth(name string, g *mcp.Grant) *mcp.OAuth {
	m.mu.Lock()
	if _, ok := m.renewals[name]; !ok {
		m.renewals[name] = &sync.Mutex{}
	}
	renewals := m.renewals[name]
	m.mu.Unlock()
	return &mcp.OAuth{
		Client: ClientDocument(m.signIns.publicURL), Grant: g, Keep: m.keep(name), Renewals: renewals,
		Kept: func(ctx context.Context) (mcp.Grant, error) { return m.grant(ctx, name) },
	}
}

// keep returns the function that keeps a grant of the connector name as its secret.
func (m *Manager) keep(name string) func(context.Context, mcp.Grant) error {
	return func(ctx context.Context, g mcp.Grant) error {
		value, err := json.Marshal(g) //nolint:gosec // G117: the grant goes into the store of secrets, sealed.
		if err != nil {
			return err
		}
		return m.secrets.Put(ctx, grantName(name), string(value))
	}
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

// drop deletes the connector name, its tools, its secret and its sign-in.
func (m *Manager) drop(ctx context.Context, name string) error {
	if err := m.store.Remove(ctx, name); err != nil {
		return err
	}
	return errors.Join(m.secrets.Delete(ctx, secretName(name)), m.secrets.Delete(ctx, grantName(name)))
}
