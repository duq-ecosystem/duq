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
	// Registry and Featured, the shipped list, are where a server is found.
	Registry connectors.Registry
	Featured []Featured
	// Keys is the store of secrets that keeps the servers' keys and sign-ins, of the database of Store: the removal
	// of a connector removes them.
	Keys secrets.Store
	// SignIns holds the waits of the sign-ins under way, and Return is where a sign-in takes what the authorization
	// server sent.
	SignIns *SignIns
	Return  connectors.Return
	// Notify gives the core the end of a sign-in whose link the owner was given, as a notice.
	Notify func(ctx context.Context, text string)
}

// New returns the manager of the connectors built from d and configured by config.
func New(d Dependencies, config Config) *Manager {
	return &Manager{
		store: d.Store, decisions: d.Decisions, client: d.Servers, lists: &lists{held: map[string]*reading{}},
		catalogue: &catalogue{registry: d.Registry, featured: d.Featured, kept: d.Store},
		vault:     &vault{secrets: d.Keys, client: connectors.ClientDocument(config.HubURL), renewal: make(chan struct{}, 1)}, signIns: d.SignIns, ret: d.Return, config: config,
		notify: d.Notify,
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
	return nil
}

// Search returns the shipped servers not connected yet, then, for a non-empty query, the servers of the registry
// whose name has it.
func (m *Manager) Search(ctx context.Context, query string) (string, error) {
	var lines []string
	for _, f := range m.catalogue.featured {
		_, err := m.store.Get(ctx, f.Name)
		switch {
		case errors.Is(err, connectors.ErrNotFound):
			lines = append(lines, serverLine(f.Name, f.Title, f.Description))
		case err != nil:
			return "", err
		}
	}
	if query != "" {
		lines = append(lines, m.catalogue.search(ctx, query)...)
	}
	if len(lines) == 0 {
		return `Nothing found for "` + query + `".`, nil
	}
	return strings.Join(lines, "\n"), nil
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

// Connect connects the server: a kept connector's name, an https address, a name of the shipped list, or a name of
// the registry. A kept connector that is not connected is gone on with.
func (m *Manager) Connect(ctx context.Context, server string) (string, error) {
	r, err := m.connector(ctx, server)
	if r.refused != "" || err != nil {
		return r.refused, err
	}
	return m.connect(ctx, r.connector)
}

// resolution is what a server resolves to: the connector, or, when Duq does not connect it, the text that says why.
type resolution struct {
	connector connectors.Connector
	refused   string
}

// connector returns the resolution of the server: its kept connector, or the one it resolves to, or why Duq does not
// connect it.
func (m *Manager) connector(ctx context.Context, server string) (resolution, error) {
	c, err := m.store.Get(ctx, server)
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
	if reason, ok := address(resolved.URL); resolved.Package == nil && !ok {
		return resolution{connector: c, refused: server + " is not an address Duq connects to: " + reason}, nil
	}
	for _, h := range resolved.Headers {
		if h.Required && len(placeholder.FindAllString(h.Value, 2)) > 1 {
			kind := "header "
			if resolved.Package != nil {
				kind = "variable "
			}
			return resolution{connector: c, refused: resolved.Title + " declares the " + kind + h.Name +
				" with more than one value to fill; Duq does not connect it."}, nil
		}
	}
	return resolution{connector: resolved}, nil
}

// connect connects the resolved connector c, which is not kept yet. When one of its name is kept, it goes on with that
// one at the same address, and at another address says so.
func (m *Manager) connect(ctx context.Context, c connectors.Connector) (string, error) {
	kept, err := m.store.Get(ctx, c.Name)
	switch {
	case errors.Is(err, connectors.ErrNotFound):
		kept = c
	case err != nil:
		return "", err
	case !same(kept, c):
		return elsewhere(kept).Plain(), nil
	}
	text, err := m.finish(ctx, kept)
	return unlessGone(c.Name, text, err)
}

// on returns what action answers for the connector kept under name, read once, and that it is not connected when
// none is kept under the name.
func (m *Manager) on(ctx context.Context, name string, action func(c connectors.Connector) (string, error)) (string, error) {
	var text string
	c, err := m.store.Get(ctx, name)
	if err == nil {
		text, err = action(c)
	}
	return unlessGone(name, text, err)
}

// unlessGone returns text and err, the answer about the connector name and its error, unless the error is
// connectors.ErrNotFound: the store keeps no such connector, or the action found its connector gone, removed
// meanwhile whatever is kept under its name since. Then the answer is that it is not connected. This is the one
// place that tells it.
func unlessGone(name, text string, err error) (string, error) {
	if errors.Is(err, connectors.ErrNotFound) {
		return "No MCP server is connected as " + name + ".", nil
	}
	return text, err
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
func (m *Manager) finish(ctx context.Context, c connectors.Connector) (string, error) {
	if c.Connected {
		return m.again(ctx, c)
	}
	keys, err := m.vault.keys(ctx, c)
	if err != nil {
		return "", err
	}
	if h, ok := waiting(c, keys); ok {
		_, told, err := m.keep(ctx, c)
		if told != nil || err != nil {
			return told.Plain(), err
		}
		return fmt.Sprintf("%s needs a key: %s. The owner sends: /key %s <key>",
			c.Title, strings.TrimSuffix(cmp.Or(h.Description, h.Name), "."), c.Name), nil
	}
	read, failed, err := m.read(ctx, c)
	switch {
	case err != nil:
		return "", err
	case failed.Refused:
		return m.begin(ctx, c)
	case failed.Occurred():
		text, err := m.failed(ctx, c, said.Text{said.Theirs(c.Title), said.Ours(" did not connect: "), said.Theirs(failed.Cause.Error())})
		return text.Plain(), err
	}
	text, err := m.connected(ctx, c, read)
	return text.Plain(), err
}

// again answers the connection of the connected connector c: that it is connected, that its server did not answer its
// listing, or, for a server that refused Duq, with the link of a sign-in.
func (m *Manager) again(ctx context.Context, c connectors.Connector) (string, error) {
	_, failed, err := m.listing(ctx, c)
	switch {
	case err != nil:
		return "", err
	case failed.Refused:
		return m.begin(ctx, c)
	case failed.Occurred():
		return didNotAnswer(c, failed), nil
	}
	return c.Title + " is already connected.", nil
}

// connected keeps the connector c, unless it is kept, and marks it connected, which ends its sign-in, and returns the
// text of the connection, which names the tools Duq offers of the definitions of its server without their
// descriptions, then those it does not offer, each with why, or that its name is connected at another address.
// Nothing of the tools is kept.
func (m *Manager) connected(ctx context.Context, c connectors.Connector, definitions []connectors.Definition) (said.Text, error) {
	c, told, err := m.keep(ctx, c)
	if told != nil || err != nil {
		return told, err
	}
	if err := m.decisions.SetConnected(ctx, c); err != nil {
		return nil, err
	}
	chosen := choose(c, definitions)
	tools := names(chosen.offered)
	text := said.Text{
		said.Theirs(c.Title), said.Ours(" is connected as "), said.Theirs(c.Name), said.Ours(" with " + toolCount(len(tools)) + ": "),
		said.Theirs(strings.Join(tools, ", ")), said.Ours("."),
	}
	for i, l := range chosen.left {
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
	return m.withTaken(ctx, c, text)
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
func (m *Manager) SetTools(ctx context.Context, connector string, tools []string, state string) (string, error) {
	return m.on(ctx, connector, func(c connectors.Connector) (string, error) {
		if !slices.Contains(connectors.States(), connectors.State(state)) {
			return "There is no state " + state + ": a state is " + states() + ".", nil
		}
		listed, tools, told, err := m.chosen(ctx, c, tools)
		if told != "" || err != nil {
			return told, err
		}
		for _, name := range tools {
			if !slices.Contains(listed, name) {
				return c.Title + " has no tool " + name + ".", nil
			}
		}
		return fmt.Sprintf("%s: %s set to %s.", c.Title, toolCount(len(tools)), state),
			m.decisions.SetState(ctx, c, tools, connectors.State(state))
	})
}

// Remove ends the sign-in under way of the connector, deletes the connector with the decisions about its tools and
// with its secrets, as the one change of the store, and closes its held session.
func (m *Manager) Remove(ctx context.Context, connector string) (string, error) {
	return m.on(ctx, connector, func(c connectors.Connector) (string, error) {
		m.signIns.end(connector)
		err := m.store.Remove(ctx, c)
		m.lists.drop(c.ID)
		return c.Title + " is removed.", err
	})
}

// List returns every connector, from one read of the store, with the tools its server lists (read side-by-side),
// their states for those Duq offers and why for those it does not, what a connector that is not connected waits for by
// what is kept of it: a key, the sign-in whose link is kept, or nothing; and that the server of a connected one did
// not answer its listing.
func (m *Manager) List(ctx context.Context) (string, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "No MCP server is connected.", nil
	}
	type entry struct {
		keys   map[string]string
		listed choice
		failed connectors.Failure
		err    error
	}
	entries := make([]entry, len(list))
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
			listed, failed, err := m.listing(ctx, c)
			entries[i] = entry{keys: keys, listed: listed, failed: failed, err: err}
		}(i, l.Connector)
	}
	wg.Wait()
	var lines []string
	for i, l := range list {
		e := entries[i]
		if e.err != nil {
			return "", e.err
		}
		c := l.Connector
		line := c.Name + " — " + c.Title + ", " + place(c)
		if state := pending(c, e.keys); state != "" {
			line += ", " + state
		}
		if e.failed.Occurred() {
			line += ", did not answer: " + e.failed.Cause.Error()
		}
		lines = append(lines, line)
		if values := taken(c, e.keys); values != "" {
			lines = append(lines, "  takes by /key: "+values)
		}
		for _, t := range e.listed.offered {
			lines = append(lines, "  "+t.Name+": "+string(decided(l.States, t.Name)))
		}
		for _, t := range e.listed.left {
			lines = append(lines, "  "+t.name+": not offered, "+t.why)
		}
	}
	return strings.Join(lines, "\n"), nil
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
