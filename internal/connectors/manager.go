package connectors

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Manager holds the actions over the connectors. Each computes what it did and answers it with the text told to the
// owner; a failure of a server or of the registry is text that says so, an action Duq refuses is a
// tools.RefusalError whose text is the answer, and any other error is a failure of the core.
type Manager struct {
	store    Store
	client   *mcp.Client
	resolver *resolver
	keys     keys
	grants   grants
	// locks holds the lock of each connector, by its ID, under which every change of a connector, of its tools and of
	// its secrets runs.
	locks keyedLock
	// renewals holds the renewal of each connector's sign-in in flight, by the connector's ID.
	renewals flights
	signIns  *signIns
	limits   Limits
}

// Outside is what the connectors reach: the store of the connectors, the client of their servers, the registry, and
// the store of secrets that keeps their keys and sign-ins.
type Outside struct {
	Store    Store
	Client   *mcp.Client
	Registry *registry.Client
	Secrets  secrets.Store
}

// NewManager returns the manager of the connectors of o, found in the shipped list and in the registry, of whose
// servers it keeps within limits, and which signs in to a server as signIn says.
func NewManager(o Outside, limits Limits, signIn SignInConfig) (*Manager, error) {
	featured, err := loadFeatured()
	if err != nil {
		return nil, err
	}
	m := &Manager{
		store: o.Store, client: o.Client, resolver: &resolver{store: o.Store, registry: o.Registry, featured: featured},
		keys: keys{secrets: o.Secrets}, grants: grants{secrets: o.Secrets}, limits: limits,
	}
	m.signIns = newSignIns(signIn, limits.Text, m)
	return m, nil
}

// Callback returns the handler of the redirect address of the sign-ins, at which an authorization server sends the
// owner's browser back.
func (m *Manager) Callback() http.Handler {
	return m.signIns
}

// Search returns the shipped servers not connected yet, then, for a non-empty query, the servers of the registry
// whose name has it.
func (m *Manager) Search(ctx context.Context, query string) (string, error) {
	found, err := m.resolver.search(ctx, query)
	if err != nil {
		return "", err
	}
	return searchText(query, found), nil
}

// Connect connects the server: a kept connector's name, an https address, a name of the shipped list, or a name of
// the registry. A kept connector that is not connected is gone on with.
func (m *Manager) Connect(ctx context.Context, server string) (string, error) {
	r, err := m.resolver.connector(ctx, server)
	if err != nil {
		return "", err
	}
	return m.connectTo(ctx, server, r.connector)
}

// connectTo keeps the connector c of the server, unless one of its name is kept, and connects the kept connector;
// one of its name kept at another address is refused, so that no other server than c is connected.
func (m *Manager) connectTo(ctx context.Context, server string, c Connector) (string, error) {
	kept, err := m.kept(ctx, c)
	if err != nil {
		return "", err
	}
	if kept.URL != c.URL {
		return "", tools.RefusalError{Text: takenText(server, c.Name)}
	}
	if kept.Connected {
		return alreadyConnectedText(kept.Title), nil
	}
	return m.finish(ctx, kept)
}

// kept keeps the connector c, not connected, under an ID of its own, and returns it, or returns the kept connector of
// its name.
func (m *Manager) kept(ctx context.Context, c Connector) (Connector, error) {
	c.ID = newID()
	err := m.store.Add(ctx, c)
	if errors.Is(err, ErrExists) {
		return m.store.Get(ctx, c.Name)
	}
	return c, err
}

// finish asks for the key of the first header of the kept connector c that waits for one, or reads the tools of c
// and keeps them, each asking the owner.
func (m *Manager) finish(ctx context.Context, c Connector) (string, error) {
	values, err := m.keys.kept(ctx, c)
	if err != nil {
		return "", err
	}
	if h, ok := waiting(c, values); ok {
		return needsKeyText(c, h), nil
	}
	s, err := m.server(ctx, c)
	if err != nil {
		return "", err
	}
	listing, err := m.client.Tools(ctx, s, m.limits.bound())
	if errors.Is(err, mcp.ErrUnauthorized) {
		return m.unauthorized(ctx, c, m.connecting())
	}
	if err != nil {
		return didNotConnectText(c.Title, err), m.drop(ctx, c)
	}
	return m.connected(ctx, c, listing)
}

// newID returns a new ID of a connector: 16 random bytes, in hex.
func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error.
	return hex.EncodeToString(b)
}

// unauthorized answers a server of c that asks for a sign-in, for the purpose: it starts a sign-in, or says why Duq
// cannot sign in.
func (m *Manager) unauthorized(ctx context.Context, c Connector, why purpose) (string, error) {
	var text string
	switch {
	case !m.signIns.available():
		text = noPublicAddressText(c.Title)
	case c.Transport != mcp.StreamableHTTP:
		text = noSignInTransportText(c.Title)
	default:
		return m.signIns.begin(ctx, c, why)
	}
	if why.drops {
		return text, m.drop(ctx, c)
	}
	return text, nil
}

// connecting is the purpose of a sign-in at a connection: it keeps the tools the server lists, and removes a
// connection that did not sign in.
func (m *Manager) connecting() purpose {
	return purpose{link: signInLinkText, done: m.connected, drops: true}
}

// signingAgain is the purpose of a sign-in of a connected server, asked at a call of its tool: it tells that the
// server is signed in, and keeps the connection whatever the sign-in's end.
var signingAgain = purpose{ //nolint:gochecknoglobals // A value of functions, read only.
	link: signInAgainLinkText,
	done: func(_ context.Context, c Connector, _ mcp.Listing) (string, error) {
		return signedInText(c.Title), nil
	},
}

// signIn signs in to the server of c by fetch and returns the tools the server lists, read within the bound.
func (m *Manager) signIn(ctx context.Context, c Connector, fetch mcp.Fetch) (mcp.Listing, error) {
	s, err := m.server(ctx, c)
	if err != nil {
		return mcp.Listing{}, err
	}
	s.OAuth = m.oauth(c, nil)
	return m.client.SignIn(ctx, s, fetch, m.limits.bound())
}

// connected keeps the tools of the listing of the server of c, each asking the owner, and returns the text of the
// connection.
func (m *Manager) connected(ctx context.Context, c Connector, listing mcp.Listing) (string, error) {
	kept, left := choose(c, listing, m.limits)
	if _, err := m.replace(ctx, c, kept); err != nil {
		return "", err
	}
	return connectedText(c, kept, left), nil
}

// under runs f under the lock of the connector c with c as it is kept now; a connector of its name kept under another
// ID, as one connected after its removal, is not c, and is, as no connector, the store's ErrNotFound.
func (m *Manager) under(ctx context.Context, c Connector, f func(Connector) error) error {
	return m.locks.under(ctx, c.ID, func() error {
		now, err := m.store.Get(ctx, c.Name)
		switch {
		case err != nil:
			return err
		case now.ID != c.ID:
			return ErrNotFound
		}
		return f(now)
	})
}

// identified returns the connector name when it is kept under the ID; otherwise the refusal of a connector that is
// not kept.
func (m *Manager) identified(ctx context.Context, name, id string) (Connector, error) {
	c, err := m.store.Get(ctx, name)
	if err == nil && c.ID != id {
		err = ErrNotFound
	}
	return c, vanished(err, name)
}

// drop deletes the connector c, its tools, its keys and its sign-in under the connector's lock. The secrets are
// deleted whatever the store answered; a connector already removed is no error.
func (m *Manager) drop(ctx context.Context, c Connector) error {
	err := m.under(ctx, c, func(Connector) error {
		return m.store.Remove(ctx, c.Name)
	})
	if errors.Is(err, ErrNotFound) {
		err = nil
	}
	return m.locks.under(ctx, c.ID, func() error {
		return errors.Join(err, m.keys.delete(ctx, c), m.grants.delete(ctx, c))
	})
}

// server returns where the server of c is and what it is sent: its headers, and its kept sign-in.
func (m *Manager) server(ctx context.Context, c Connector) (mcp.Server, error) {
	headers, err := m.keys.headers(ctx, c)
	if err != nil {
		return mcp.Server{}, err
	}
	g, err := m.grants.of(ctx, c)
	if err != nil {
		return mcp.Server{}, err
	}
	s := mcp.Server{URL: c.URL, Transport: c.Transport, Headers: headers}
	if g != nil {
		s.OAuth = m.oauth(c, g)
	}
	return s, nil
}

// oauth returns the sign-in of the sessions of the server of the connector c, from the kept grant g or nil.
func (m *Manager) oauth(c Connector, g *mcp.Grant) *mcp.OAuth {
	return &mcp.OAuth{Client: m.signIns.client(), Grant: g, Grants: grantOf{manager: m, connector: c}}
}

// read reads the tools of the server of c within the bound, chosen.
func (m *Manager) read(ctx context.Context, c Connector) ([]Tool, leftOut, error) {
	s, err := m.server(ctx, c)
	if err != nil {
		return nil, leftOut{}, err
	}
	listing, err := m.client.Tools(ctx, s, m.limits.bound())
	if err != nil {
		return nil, leftOut{}, err
	}
	kept, left := choose(c, listing, m.limits)
	return kept, left, nil
}

// replace keeps the tools read of the server of the connector c merged with its kept ones, under the connector's
// lock, and returns the merge. A connector removed meanwhile is a refusal.
func (m *Manager) replace(ctx context.Context, c Connector, read []Tool) (merged, error) {
	var out merged
	err := m.under(ctx, c, func(Connector) error {
		before, err := m.store.Tools(ctx, c.Name)
		if err != nil {
			return err
		}
		out = merge(before, read)
		return m.store.SetTools(ctx, c.Name, out.kept)
	})
	return out, vanished(err, c.Name)
}

// vanished returns, when err is the store's ErrNotFound, the refusal of the connector name that is not kept, or
// that was removed while an action ran; otherwise err.
func vanished(err error, name string) error {
	if errors.Is(err, ErrNotFound) {
		return tools.RefusalError{Text: notConnectedText(name)}
	}
	return err
}

// Key keeps key as the value of the first header of the connector name that waits for one, and goes on connecting.
// The kept keys are read, and what waits is decided, under the connector's lock, so that two keys at once keep both.
func (m *Manager) Key(ctx context.Context, name, key string) (string, error) {
	c, err := m.store.Get(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return nothingAsks, nil
	}
	if err != nil {
		return "", err
	}
	asks := false
	err = m.under(ctx, c, func(now Connector) error {
		c = now
		values, err := m.keys.kept(ctx, c)
		if err != nil {
			return err
		}
		h, ok := waiting(c, values)
		if !ok {
			return nil
		}
		asks = true
		values[h.Name] = fill(h.Value, key)
		return m.keys.put(ctx, c, values)
	})
	if errors.Is(err, ErrNotFound) || err == nil && !asks {
		return nothingAsks, nil
	}
	if err != nil {
		return "", err
	}
	return m.finish(ctx, c)
}

// SetTools sets the tools of the connector named in named, or all its tools when named is empty, to the state.
func (m *Manager) SetTools(ctx context.Context, connector string, named []string, state State) (string, error) {
	c, err := m.store.Get(ctx, connector)
	if err != nil {
		return "", vanished(err, connector)
	}
	return m.setToolsOf(ctx, c, named, state)
}

// setToolsOf sets the tools of the connector c named in named, or all its tools when named is empty, to the state.
func (m *Manager) setToolsOf(ctx context.Context, c Connector, named []string, state State) (string, error) {
	var names []string
	err := m.under(ctx, c, func(now Connector) error {
		var err error
		if c, names, err = m.chosen(ctx, now.Name, named); err != nil || len(names) == 0 {
			return err
		}
		return m.store.SetState(ctx, c.Name, names, state)
	})
	if err != nil {
		return "", vanished(err, c.Name)
	}
	return toolsSetText(c.Title, len(names), state), nil
}

// chosen returns the connector named connector and the names of its tools to set: the tools named, or all its kept
// tools when none is named. A connector or a tool that is not is a refusal.
func (m *Manager) chosen(ctx context.Context, connector string, named []string) (Connector, []string, error) {
	c, err := m.store.Get(ctx, connector)
	if err != nil {
		return Connector{}, nil, vanished(err, connector)
	}
	kept, err := m.store.Tools(ctx, connector)
	if err != nil {
		return Connector{}, nil, vanished(err, connector)
	}
	if len(named) > 0 {
		for _, name := range named {
			if !slices.ContainsFunc(kept, func(t Tool) bool { return t.Name == name }) {
				return Connector{}, nil, tools.RefusalError{Text: noToolText(c.Title, name)}
			}
		}
		return c, named, nil
	}
	names := make([]string, 0, len(kept))
	for _, t := range kept {
		names = append(names, t.Name)
	}
	return c, names, nil
}

// Refresh reads the tools of the connector again: an unchanged tool keeps its state, and a new or changed one asks.
func (m *Manager) Refresh(ctx context.Context, connector string) (string, error) {
	c, err := m.store.Get(ctx, connector)
	if err != nil {
		return "", vanished(err, connector)
	}
	read, left, err := m.read(ctx, c)
	if err != nil {
		return didNotAnswerText(c.Title, err), nil
	}
	made, err := m.replace(ctx, c, read)
	if err != nil {
		return "", err
	}
	return refreshedText(c.Title, made, left), nil
}

// Remove ends the sign-in under way of the connector, then deletes the connector, its tools, its keys and its
// sign-in.
func (m *Manager) Remove(ctx context.Context, connector string) (string, error) {
	c, err := m.store.Get(ctx, connector)
	if err != nil {
		return "", vanished(err, connector)
	}
	return m.remove(ctx, c)
}

// remove ends the sign-in under way of the connector c, then deletes c, its tools, its keys and its sign-in.
func (m *Manager) remove(ctx context.Context, c Connector) (string, error) {
	if err := m.signIns.stop(ctx, c.ID); err != nil {
		return "", err
	}
	return removedText(c.Title), m.drop(ctx, c)
}

// List returns every connector with its tools and their states, and what a connector that is not connected waits
// for: a key, or a sign-in.
func (m *Manager) List(ctx context.Context) (string, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return "", err
	}
	all := make([]listed, 0, len(list))
	for _, c := range list {
		values, err := m.keys.kept(ctx, c)
		if err != nil {
			return "", err
		}
		kept, err := m.store.Tools(ctx, c.Name)
		if err != nil {
			return "", err
		}
		_, waits := waiting(c, values)
		all = append(all, listed{connector: c, waits: waits, tools: kept})
	}
	return listText(all), nil
}
