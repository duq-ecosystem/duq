// Package manager is the application of the connectors: the actions that manage the MCP servers the owner connected,
// the sign-ins to them, the commands over them, and the provider of their tools.
package manager

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/said"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// placeholder matches the {variable} of the declared value of a header.
var placeholder = regexp.MustCompile(`\{[^{}]*\}`)

// Manager holds the actions over the connectors. Each returns the text told to the owner; a failure of a server or of
// the registry is text that says so, and only a failure of the core is an error.
type Manager struct {
	store     connectors.Store
	decisions connectors.Decisions
	client    connectors.Servers
	// lists holds the servers' lists of tools that were read.
	lists     *lists
	catalogue *catalogue
	vault     *vault
	signIns   *SignIns
	ret       connectors.Return
	config    Config
	// notify gives the core a notice the model answers to the owner.
	notify func(ctx context.Context, text string)
	// signal gives the core an external MCP resource update.
	signal func(ctx context.Context, connector, uri, content string)
	// sendClient sends the owner a message with a button that opens the client at a path.
	sendClient func(ctx context.Context, text, label, path string)
	watchers   *watchers
}

// Config is how the manager connects the servers.
type Config struct {
	// HubURL is the address of the hub, whose client Duq is in every sign-in.
	HubURL string
	// SignInStart is the time a sign-in may take to give its link, and SignInTimeout the time it may take in all.
	SignInStart, SignInTimeout time.Duration
	// Text is the most bytes of the text of the end of a sign-in.
	Text int
}

// Dependencies are what the manager is built from.
type Dependencies struct {
	// Store keeps the connectors, and Decisions what was decided of them.
	Store     connectors.Store
	Decisions connectors.Decisions
	// Servers reaches the servers.
	Servers connectors.Servers
	// Registry, Featured, and Catalog are where a server is found.
	Registry connectors.Registry
	Featured []Featured
	Catalog  func(ctx context.Context) ([]connectors.Connector, error)
	// Keys is the store of secrets that keeps the servers' keys and sign-ins, of the database of Store: the removal
	// of a connector removes them.
	Keys secrets.Store
	// SignIns holds the waits of the sign-ins under way, and Return is where a sign-in takes what the authorization
	// server sent.
	SignIns *SignIns
	Return  connectors.Return
	// Notify gives the core the end of a sign-in whose link the owner was given, as a notice.
	Notify func(ctx context.Context, text string)
	// Signal delivers an MCP resource update from a subscribed connector.
	Signal func(ctx context.Context, connector, uri, content string)
	// SendClient sends the owner a message with a button that opens the client at a path.
	SendClient func(ctx context.Context, text, label, path string)
}

// New returns the manager of the connectors built from d and configured by config.
func New(d Dependencies, config Config) *Manager {
	return &Manager{
		store: d.Store, decisions: d.Decisions, client: d.Servers, lists: &lists{held: map[string]*reading{}},
		catalogue: &catalogue{registry: d.Registry, featured: d.Featured, fetch: d.Catalog, kept: d.Store},
		vault:     &vault{secrets: d.Keys, client: connectors.ClientDocument(config.HubURL), renewal: make(chan struct{}, 1)}, signIns: d.SignIns, ret: d.Return, config: config,
		notify: d.Notify, signal: d.Signal, sendClient: d.SendClient,
		watchers: newWatchers(),
	}
}

// Start ends every sign-in the store holds a link of, which a core that ended left so: it keeps that there is none,
// then gives its notice. It is called once, before the core serves.
func (m *Manager) Start(ctx context.Context) error {
	list, err := m.store.List(ctx)
	if err != nil {
		return err
	}
	for _, l := range list {
		c := l.Connector
		if c.SignIn == "" {
			continue
		}
		if _, err := m.store.SetSignIn(ctx, c, ""); err != nil {
			return err
		}
		m.notify(ctx, said.Text{said.Theirs(c.Title), said.Ours(" was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good.")}.FramedWithin(m.config.Text))
	}
	if m.signal != nil && m.watchers != nil {
		m.watchers.start(ctx, m.runWatcher)
		for _, l := range list {
			if l.Connector.Connected {
				m.watchers.add(l.Connector)
			}
		}
	}
	return nil
}

// Search returns the shipped servers not connected yet, then, for a non-empty query, the servers of the registry
// whose name has it, and the warnings of a list and of a registry that did not answer.
func (m *Manager) Search(ctx context.Context, query string) ([]connectors.Offer, string, error) {
	var offers []connectors.Offer
	var warnings []string
	curated, err := m.catalogue.curated(ctx)
	if err != nil {
		warnings = append(warnings, "The catalogue did not answer: "+err.Error())
	}
	for _, f := range curated {
		_, err := m.store.Get(ctx, f.Name)
		switch {
		case errors.Is(err, connectors.ErrNotFound):
			var pkg string
			if f.Package != nil {
				pkg = place(f.Connector)
			}
			offers = append(offers, connectors.Offer{
				Name:        f.Name,
				Title:       f.Title,
				Description: f.Description,
				Package:     pkg,
				NeedsKey:    len(asked(f.Headers)) > 0,
				Checked:     true,
			})
		case err != nil:
			return nil, "", err
		}
	}
	if query != "" || len(curated) == 0 {
		reg, warning := m.catalogue.search(ctx, query)
		offers = append(offers, reg...)
		if warning != "" {
			warnings = append(warnings, warning)
		}
	}
	return offers, strings.Join(warnings, "\n"), nil
}

// asked returns the headers the owner must fill: the required ones whose declared value is empty or has a
// placeholder.
func asked(headers []connectors.Header) []connectors.Header {
	var out []connectors.Header
	for _, h := range headers {
		if h.Required && !constant(h.Value) {
			out = append(out, h)
		}
	}
	return out
}

// Connect connects the server: a kept connector's name, an https address, a connection link, a name of the shipped list, or a name of
// the registry. A kept connector that is not connected is gone on with.
func (m *Manager) Connect(ctx context.Context, server string) (connectors.Outcome, error) {
	server, err := m.entrust(ctx, server)
	if err != nil {
		return connectors.Outcome{}, err
	}
	r, err := m.connector(ctx, server)
	if err != nil {
		return connectors.Outcome{}, err
	}
	if r.refused != "" {
		return connectors.Outcome{}, connectors.ActionRefusalError{Text: r.refused}
	}
	return m.connect(ctx, r.connector)
}

// resolution is what a server resolves to: the connector, or, when Duq does not connect it, the text that says why.
type resolution struct {
	connector connectors.Connector
	refused   string
}

// keptAt returns the connector kept at the address, or ErrNotFound.
func (m *Manager) keptAt(ctx context.Context, address string) (connectors.Connector, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return connectors.Connector{}, err
	}
	i := slices.IndexFunc(list, func(l connectors.Listed) bool { return l.Connector.URL == address })
	if i < 0 || address == "" {
		return connectors.Connector{}, connectors.ErrNotFound
	}
	return list[i].Connector, nil
}

// connector returns the resolution of the server: its kept connector, or the one it resolves to, or why Duq does not
// connect it.
func (m *Manager) connector(ctx context.Context, server string) (resolution, error) {
	c, err := m.store.Get(ctx, server)
	if errors.Is(err, connectors.ErrNotFound) {
		c, err = m.keptAt(ctx, server)
	}
	if !errors.Is(err, connectors.ErrNotFound) {
		return resolution{connector: c}, err
	}
	resolved, unknown, err := m.catalogue.resolve(ctx, server)
	switch {
	case err != nil:
		return resolution{connector: c}, err
	case unknown != nil:
		return resolution{connector: c, refused: server + " did not connect: " + unknown.Error()}, nil //nolint:nilerr // a server Duq cannot resolve is told with its cause (external-connectors).
	}
	return resolution{connector: resolved, refused: unfit(server, resolved)}, nil
}

// unfit returns why Duq does not connect the resolved connector of the server, or "": its address is none Duq connects
// to, unless it is the owner who gives it, or a value of it has more to fill than one key.
func unfit(server string, resolved connectors.Connector) string {
	_, asks := waiting(resolved, nil)
	if reason, ok := address(resolved.URL); resolved.URL != "" && !ok || unplaced(resolved) && !asks {
		return server + " is not an address Duq connects to: " + reason
	}
	for _, h := range resolved.Headers {
		if h.Required && len(placeholder.FindAllString(h.Value, 2)) > 1 {
			kind := "header "
			if resolved.Package != nil {
				kind = "variable "
			}
			return resolved.Title + " declares the " + kind + h.Name + " with more than one value to fill; Duq does not connect it."
		}
	}
	return ""
}

// connect connects the resolved connector c, which is not kept yet. When one of its name is kept, it goes on with that
// one at the same address, and at another address says so.
func (m *Manager) connect(ctx context.Context, c connectors.Connector) (connectors.Outcome, error) {
	kept, err := m.store.Get(ctx, c.Name)
	switch {
	case errors.Is(err, connectors.ErrNotFound):
		kept = c
	case err != nil:
		return connectors.Outcome{}, err
	case !same(kept, c):
		return connectors.Outcome{Connector: kept, Text: elsewhere(kept).Plain()}, nil
	case c.OAuth != nil:
		kept.OAuth = c.OAuth.Clone()
	}
	outcome, err := m.finish(ctx, kept)
	return unlessGoneOutcome(c.Name, outcome, err)
}

// Key keeps key as the value of the first waiting header of connector and finishes its connection.
func (m *Manager) Key(ctx context.Context, connector, key string) (connectors.Outcome, error) {
	c, err := m.store.Get(ctx, connector)
	if errors.Is(err, connectors.ErrNotFound) {
		return connectors.Outcome{}, connectors.ActionRefusalError{Text: nothingAsks}
	}
	if err != nil {
		return connectors.Outcome{}, err
	}
	keys, err := m.vault.keys(ctx, c)
	if err != nil {
		return connectors.Outcome{}, err
	}
	h, ok := waiting(c, keys)
	if !ok {
		return connectors.Outcome{}, connectors.ActionRefusalError{Text: nothingAsks}
	}
	if c, err = m.give(ctx, c, h, key); err != nil {
		return connectors.Outcome{}, err
	}
	outcome, err := m.finish(ctx, c)
	return unlessGoneOutcome(c.Name, outcome, err)
}

// Refresh drops any cached session/listing for connector and finishes its connection again.
func (m *Manager) Refresh(ctx context.Context, connector string) (connectors.Outcome, error) {
	c, err := m.store.Get(ctx, connector)
	if errors.Is(err, connectors.ErrNotFound) {
		return connectors.Outcome{}, connectors.ActionRefusalError{Text: "No MCP server is connected as " + connector + "."}
	}
	if err != nil {
		return connectors.Outcome{}, err
	}
	m.lists.drop(c.ID)
	outcome, err := m.finish(ctx, c)
	return unlessGoneOutcome(c.Name, outcome, err)
}

// unlessGoneOutcome turns ErrNotFound into a Refusal that no MCP server is connected as name.
func unlessGoneOutcome(name string, outcome connectors.Outcome, err error) (connectors.Outcome, error) {
	if errors.Is(err, connectors.ErrNotFound) {
		return connectors.Outcome{}, connectors.ActionRefusalError{Text: "No MCP server is connected as " + name + "."}
	}
	return outcome, err
}

// on returns what action answers for the connector kept under name, read once, and Refusal when none is kept.
func (m *Manager) on(ctx context.Context, name string, action func(c connectors.Connector) (connectors.Connector, error)) (connectors.Connector, error) {
	var out connectors.Connector
	c, err := m.store.Get(ctx, name)
	if err == nil {
		out, err = action(c)
	}
	if errors.Is(err, connectors.ErrNotFound) {
		return connectors.Connector{}, connectors.ActionRefusalError{Text: "No MCP server is connected as " + name + "."}
	}
	return out, err
}

// elsewhere returns the answer to a connection whose name the connector kept holds at another address.
func elsewhere(kept connectors.Connector) said.Text {
	return said.Text{said.Theirs(kept.Name), said.Ours(" is connected at another address: "), said.Theirs(place(kept)), said.Ours(".")}
}

// keep returns the connector c as it is kept: c when the store gave it its identity, and otherwise the connector the
// store keeps under its name, c itself, not connected, unless a connection at the same time kept one. One kept at
// another address is told, and nothing is to be written.
func (m *Manager) keep(ctx context.Context, c connectors.Connector) (connectors.Connector, said.Text, error) {
	if c.ID != "" {
		return c, nil, nil
	}
	kept, err := m.store.Add(ctx, c)
	if err != nil || same(kept, c) {
		return kept, nil, err
	}
	return kept, elsewhere(kept), nil
}

// address reports whether raw is an address Duq connects to: one of https with a host, without user information, a
// query or a fragment; and why not.
func address(raw string) (reason string, ok bool) {
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return err.Error(), false
	case u.Scheme != "https" || u.Host == "":
		return "it is not https with a host", false
	case u.User != nil:
		return "it carries user information", false
	case u.RawQuery != "" || u.Fragment != "":
		return "it carries a query or a fragment", false
	}
	return "", true
}

// finish goes on with the connection of the connector c, kept or not: a connected one answers by its list, read as
// every reader reads it; any other is kept and asked for the key of its first header that waits for one, or is
// connected by the tools its server lists, read for the text of the connection in a session of its own.
func (m *Manager) finish(ctx context.Context, c connectors.Connector) (connectors.Outcome, error) {
	if c.Connected {
		return m.again(ctx, c)
	}
	keys, err := m.vault.keys(ctx, c)
	if err != nil {
		return connectors.Outcome{}, err
	}
	if h, ok := waiting(c, keys); ok {
		kept, told, err := m.keep(ctx, c)
		if err != nil {
			return connectors.Outcome{}, err
		}
		if told != nil {
			return connectors.Outcome{Connector: kept, Text: told.Plain()}, nil
		}
		desc := strings.TrimSuffix(cmp.Or(h.Description, h.Name), ".")
		text := fmt.Sprintf("%s needs a key: %s. The owner sends: /key %s <key>", c.Title, desc, c.Name)
		if unplaced(c) {
			text = fmt.Sprintf("%s needs its connection link: %s. The owner sends it to Duq.", c.Title, desc)
		}
		return connectors.Outcome{Connector: kept, State: "waits for a key", Asks: desc, Text: text}, nil
	}
	if signIn, err := m.needsSignIn(ctx, c); err != nil {
		return connectors.Outcome{}, err
	} else if signIn {
		return m.begin(ctx, c)
	}
	read, detectedTransport, failed, err := m.read(ctx, c)
	switch {
	case err != nil:
		return connectors.Outcome{}, err
	case failed.Refused:
		return m.begin(ctx, c)
	case failed.Occurred():
		text, err := m.failed(ctx, c, said.Text{said.Theirs(c.Title), said.Ours(" did not connect: "), said.Theirs(failed.Cause.Error())})
		return connectors.Outcome{Connector: c, Text: text.Plain()}, err
	}
	outcome, text, err := m.connectedWithTransport(ctx, c, detectedTransport, read)
	outcome.Text = text.Plain()
	return outcome, err
}

// needsSignIn reports whether c declares pre-registered OAuth metadata and has no kept sign-in grant yet.
func (m *Manager) needsSignIn(ctx context.Context, c connectors.Connector) (bool, error) {
	if c.OAuth == nil {
		return false, nil
	}
	signedIn, err := m.vault.hasGrant(ctx, c)
	return !signedIn, err
}

// again answers the connection of the connected connector c: that it is connected, that its server did not answer its
// listing, or, for a server that refused Duq, with the link of a sign-in.
func (m *Manager) again(ctx context.Context, c connectors.Connector) (connectors.Outcome, error) {
	if signIn, err := m.needsSignIn(ctx, c); err != nil {
		return connectors.Outcome{}, err
	} else if signIn {
		return m.begin(ctx, c)
	}
	_, failed, err := m.listing(ctx, c)
	switch {
	case err != nil:
		return connectors.Outcome{}, err
	case failed.Refused:
		return m.begin(ctx, c)
	case failed.Occurred():
		return connectors.Outcome{Connector: c, Text: didNotAnswer(c, failed)}, nil
	}
	return connectors.Outcome{Connector: c, State: "connected", Text: c.Title + " is already connected."}, nil
}

// connected keeps the connector c, unless it is kept, and marks it connected, which ends its sign-in, and returns the
// outcome and text of the connection.
func (m *Manager) connected(ctx context.Context, c connectors.Connector, definitions []connectors.Definition) (connectors.Outcome, said.Text, error) {
	return m.connectedWithTransport(ctx, c, "", definitions)
}

func (m *Manager) connectedWithTransport(ctx context.Context, c connectors.Connector, detectedTransport string, definitions []connectors.Definition) (connectors.Outcome, said.Text, error) {
	if c.ID == "" && detectedTransport != "" {
		c.Transport = detectedTransport
	}
	c, told, err := m.keep(ctx, c)
	if told != nil || err != nil {
		return connectors.Outcome{Connector: c}, told, err
	}
	if c, err = m.applyTransport(ctx, c, detectedTransport); err != nil {
		return connectors.Outcome{}, nil, err
	}
	if c, err = m.introduced(ctx, c); err != nil {
		return connectors.Outcome{}, nil, err
	}
	if err := m.decisions.SetConnected(ctx, c); err != nil {
		return connectors.Outcome{}, nil, err
	}
	if m.signal != nil && m.watchers != nil {
		m.watchers.add(c)
	}
	tools, leftTools, text := summarizeConnectedTools(c, definitions)
	text, err = m.withTaken(ctx, c, text)
	c.Connected = true
	return connectors.Outcome{
		Connector: c,
		State:     "connected",
		Text:      text.Plain(),
		Tools:     tools,
		Left:      leftTools,
	}, text, err
}

func summarizeConnectedTools(c connectors.Connector, definitions []connectors.Definition) ([]string, []connectors.LeftTool, said.Text) {
	chosen := choose(c, definitions)
	tools := names(chosen.offered)
	text := said.Text{
		said.Theirs(c.Title), said.Ours(" is connected as "), said.Theirs(c.Name), said.Ours(" with " + toolCount(len(tools)) + ": "),
		said.Theirs(strings.Join(tools, ", ")), said.Ours("."),
	}
	leftTools := make([]connectors.LeftTool, 0, len(chosen.left))
	for i, l := range chosen.left {
		leftTools = append(leftTools, connectors.LeftTool{Name: l.name, Why: l.why})
		before := ", "
		if i == 0 {
			before = "\nNot offered: "
		}
		text = append(text, said.Ours(before), said.Theirs(l.name), said.Ours(" ("+l.why+")"))
	}
	if len(chosen.left) > 0 {
		text = append(text, said.Ours("."))
	}
	text = append(text, said.Ours("\nEvery tool asks the owner before it runs."))
	return tools, leftTools, text
}

// names returns the names of the definitions.
func names(definitions []connectors.Definition) []string {
	out := make([]string, 0, len(definitions))
	for _, d := range definitions {
		out = append(out, d.Name)
	}
	return out
}

// didNotAnswer returns the answer about the kept connector c whose server failed its listing with failed.
func didNotAnswer(c connectors.Connector, failed connectors.Failure) string {
	return c.Title + " did not answer: " + failed.Cause.Error()
}

// fill returns the declared value of a header with its one placeholder replaced by key, or key when nothing with one
// placeholder is declared.
func fill(declared, key string) string {
	at := placeholder.FindAllStringIndex(declared, -1)
	if len(at) != 1 {
		return key
	}
	return declared[:at[0][0]] + key + declared[at[0][1]:]
}

// chosen returns the names of the tools the server of the connector c lists, and the names chosen of them: tools, or
// all of them when tools is empty; or what is told of a server that failed its listing.
func (m *Manager) chosen(ctx context.Context, c connectors.Connector, tools []string) (listed, chose []string, told string, err error) {
	chosen, failed, err := m.listing(ctx, c)
	switch {
	case err != nil:
		return nil, nil, "", err
	case failed.Occurred():
		return nil, nil, didNotAnswer(c, failed), nil
	}
	listed = names(chosen.offered)
	if len(tools) == 0 {
		return listed, listed, "", nil
	}
	return listed, tools, "", nil
}

// SetTools keeps the state as the owner's decision about the tools of the connector named in tools, each of which its
// server lists, or about every tool its server lists when tools is empty.
func (m *Manager) SetTools(ctx context.Context, connector string, tools []string, state string) (connectors.Connector, int, error) {
	var count int
	c, err := m.on(ctx, connector, func(c connectors.Connector) (connectors.Connector, error) {
		if !slices.Contains(connectors.States(), connectors.State(state)) {
			return connectors.Connector{}, connectors.ActionRefusalError{Text: "There is no state " + state + ": a state is " + states() + "."}
		}
		listed, chosenTools, told, err := m.chosen(ctx, c, tools)
		if err != nil {
			return connectors.Connector{}, err
		}
		if told != "" {
			return connectors.Connector{}, connectors.ActionRefusalError{Text: told}
		}
		for _, name := range chosenTools {
			if !slices.Contains(listed, name) {
				return connectors.Connector{}, connectors.ActionRefusalError{Text: c.Title + " has no tool " + name + "."}
			}
		}
		count = len(chosenTools)
		return c, m.decisions.SetState(ctx, c, chosenTools, connectors.State(state))
	})
	return c, count, err
}

// AddAccount begins an OAuth sign-in to add another account to the kept provider connector.
func (m *Manager) AddAccount(ctx context.Context, connector string) (connectors.Outcome, error) {
	c, err := m.store.Get(ctx, connector)
	if errors.Is(err, connectors.ErrNotFound) {
		return connectors.Outcome{}, connectors.ActionRefusalError{Text: "No MCP server is connected as " + connector + "."}
	}
	if err != nil {
		return connectors.Outcome{}, err
	}
	if c.OAuth == nil {
		return connectors.Outcome{}, connectors.ActionRefusalError{Text: c.Title + " does not use a multi-account OAuth provider."}
	}
	return m.beginWithMode(ctx, c, true)
}

// RemoveAccount disconnects account from the kept OAuth provider connector and closes any session held for it.
func (m *Manager) RemoveAccount(ctx context.Context, connector, account string) (connectors.Connector, error) {
	return m.on(ctx, connector, func(c connectors.Connector) (connectors.Connector, error) {
		if c.OAuth == nil {
			return connectors.Connector{}, connectors.ActionRefusalError{Text: c.Title + " does not use a multi-account OAuth provider."}
		}
		if err := m.vault.removeAccount(ctx, c, account); err != nil {
			return connectors.Connector{}, err
		}
		m.dropProviderAccount(ctx, c.OAuth, account)
		return c, nil
	})
}

func (m *Manager) dropProviderAccount(ctx context.Context, p *connectors.OAuthProvider, account string) {
	if p == nil || account == "" {
		return
	}
	key := providerKey(p)
	list, err := m.store.List(ctx)
	if err != nil {
		return
	}
	for _, l := range list {
		if l.Connector.OAuth != nil && providerKey(l.Connector.OAuth) == key {
			m.lists.dropAccount(l.Connector.ID, account)
		}
	}
}

func (m *Manager) cleanOrphanProvider(ctx context.Context, p *connectors.OAuthProvider) error {
	key := providerKey(p)
	remaining, err := m.store.List(ctx)
	if err != nil {
		return err
	}
	for _, l := range remaining {
		if l.Connector.OAuth != nil && providerKey(l.Connector.OAuth) == key {
			return nil
		}
	}
	return m.vault.deleteProvider(ctx, key)
}

// Remove ends the sign-in under way of the connector, deletes the connector with the decisions about its tools and
// with its secrets, as the one change of the store, and closes its held session.
func (m *Manager) Remove(ctx context.Context, connector string) (connectors.Connector, error) {
	return m.on(ctx, connector, func(c connectors.Connector) (connectors.Connector, error) {
		m.signIns.end(connector)
		err := m.store.Remove(ctx, c)
		if m.watchers != nil {
			m.watchers.stop(c.ID)
		}
		m.lists.drop(c.ID)
		if err != nil || c.OAuth == nil {
			return c, err
		}
		return c, m.cleanOrphanProvider(ctx, c.OAuth)
	})
}

// List returns every connector, from one read of the store, with its state, tools, and any listing error.
func (m *Manager) List(ctx context.Context) ([]connectors.ConnectorStatus, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	entries := make([]listEntry, len(list))
	var wg sync.WaitGroup
	for i, l := range list {
		wg.Add(1)
		go func(i int, c connectors.Connector) {
			defer wg.Done()
			keys, err := m.vault.keys(ctx, c)
			if err != nil {
				entries[i].err = err
				return
			}
			accts, defAcct, err := m.vault.accounts(ctx, c)
			if err != nil {
				entries[i].err = err
				return
			}
			listed, failed, err := m.listing(ctx, c)
			entries[i] = listEntry{keys: keys, listed: listed, failed: failed, accounts: accts, defaultAccount: defAcct, err: err}
		}(i, l.Connector)
	}
	wg.Wait()
	out := make([]connectors.ConnectorStatus, 0, len(list))
	for i, l := range list {
		if entries[i].err != nil {
			return nil, entries[i].err
		}
		out = append(out, m.connectorStatus(l, entries[i]))
	}
	return out, nil
}

type listEntry struct {
	keys           map[string]string
	listed         choice
	failed         connectors.Failure
	accounts       []string
	defaultAccount string
	err            error
}

func (m *Manager) connectorStatus(l connectors.Listed, e listEntry) connectors.ConnectorStatus {
	c := l.Connector
	st := pending(c, e.keys)
	var asks string
	switch st {
	case "waits for a key":
		if h, ok := waiting(c, e.keys); ok {
			asks = strings.TrimSuffix(cmp.Or(h.Description, h.Name), ".")
		}
	case "waits for a sign-in":
		asks = c.SignIn
	}
	if st == "" && c.Connected {
		st = "connected"
	}
	if asks == "" && c.SignIn != "" {
		asks = c.SignIn
	}
	var errMsg string
	if e.failed.Occurred() {
		errMsg = e.failed.Cause.Error()
	}
	toolsOut := make([]connectors.ToolStatus, 0, len(e.listed.offered))
	for _, t := range e.listed.offered {
		toolsOut = append(toolsOut, connectors.ToolStatus{Name: t.Name, State: decided(e.listed.trusted, l.States, t)})
	}
	leftOut := make([]connectors.LeftTool, 0, len(e.listed.left))
	for _, t := range e.listed.left {
		leftOut = append(leftOut, connectors.LeftTool{Name: t.name, Why: t.why})
	}
	return connectors.ConnectorStatus{
		Connector:        c,
		State:            st,
		Asks:             asks,
		Taken:            taken(c, e.keys),
		Error:            errMsg,
		Tools:            toolsOut,
		Left:             leftOut,
		Accounts:         e.accounts,
		DefaultAccount:   e.defaultAccount,
		SupportsAccounts: c.OAuth != nil,
	}
}

// pending returns what the connector c, whose kept keys are keys, waits for: a key, the sign-in whose link is kept,
// or nothing though it is not connected; and nothing for a connected one.
func pending(c connectors.Connector, keys map[string]string) string {
	_, waits := waiting(c, keys)
	switch {
	case waits:
		return "waits for a key"
	case !c.Connected && c.SignIn != "":
		return "waits for a sign-in"
	case !c.Connected:
		return "not connected"
	}
	return ""
}
