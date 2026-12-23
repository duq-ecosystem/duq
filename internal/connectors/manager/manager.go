// Package manager is the application of the connectors: the actions that manage the MCP servers the owner connected,
// the sign-ins to them, the commands over them, and the provider of their tools.
package manager

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/said"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// placeholder matches the {variable} of the declared value of a header.
var placeholder = regexp.MustCompile(`\{[^{}]*\}`)

// nothingAsks is the answer to a key no connector waits for.
const nothingAsks = "Nothing asks for a key."

// Manager holds the actions over the connectors. Each returns the text told to the owner; a failure of a server or of
// the registry is text that says so, and only a failure of the core is an error.
type Manager struct {
	store     connectors.Store
	toolStore connectors.ToolStore
	client    connectors.Servers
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
	// Tools is the most tools kept of a server, and Text the most bytes of a tool's description and of its schema.
	Tools, Text int
}

// Dependencies are what the manager is built from.
type Dependencies struct {
	// Store keeps the connectors, and ToolStore their tools.
	Store     connectors.Store
	ToolStore connectors.ToolStore
	// Servers reaches the servers.
	Servers connectors.Servers
	// Registry and Featured, the shipped list, are where a server is found.
	Registry connectors.Registry
	Featured []Featured
	// Keys is the store of secrets that keeps the servers' keys and sign-ins.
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
		store: d.Store, toolStore: d.ToolStore, client: d.Servers,
		catalogue: &catalogue{registry: d.Registry, featured: d.Featured, kept: d.Store},
		vault:     &vault{secrets: d.Keys, connectors: d.Store, client: connectors.ClientDocument(config.HubURL), renewal: make(chan struct{}, 1)}, signIns: d.SignIns, ret: d.Return, config: config,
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
			lines = append(lines, serverLine(f.Name, f.Title, f.Description, false))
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
		if h.Required && (h.Value == "" || placeholder.MatchString(h.Value)) {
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
	if reason, ok := address(resolved.URL); !ok {
		return resolution{connector: c, refused: server + " is not an address Duq connects to: " + reason}, nil
	}
	for _, h := range resolved.Headers {
		if h.Required && len(placeholder.FindAllString(h.Value, 2)) > 1 {
			return resolution{connector: c, refused: resolved.Title + " declares the header " + h.Name +
				" with more than one value to fill; Duq does not connect it."}, nil
		}
	}
	return resolution{connector: resolved}, nil
}

// connect connects the resolved connector c, which is not kept yet. When one of its name is kept, it goes on with that
// one at the same address, and at another address says so.
func (m *Manager) connect(ctx context.Context, c connectors.Connector) (string, error) {
	return m.on(ctx, c.Name, func(kept connectors.Connector, found bool) (string, error) {
		switch {
		case !found:
			return m.finish(ctx, c)
		case kept.URL != c.URL:
			return elsewhere(kept).Plain(), nil
		}
		return m.finish(ctx, kept)
	})
}

// on returns what action answers for the connector kept under name, read once, or for none when found is false. An
// action that finds its connector gone, which the store tells by connectors.ErrNotFound, answers that it is not
// connected: it was removed meanwhile, whatever is kept under its name since.
func (m *Manager) on(ctx context.Context, name string, action func(c connectors.Connector, found bool) (string, error)) (string, error) {
	c, err := m.store.Get(ctx, name)
	if err != nil && !errors.Is(err, connectors.ErrNotFound) {
		return "", err
	}
	text, err := action(c, err == nil)
	if errors.Is(err, connectors.ErrNotFound) {
		return notConnected(name), nil
	}
	return text, err
}

// elsewhere returns the answer to a connection whose name the connector kept holds at another address.
func elsewhere(kept connectors.Connector) said.Text {
	return said.Text{said.Theirs(kept.Name), said.Ours(" is connected at another address: "), said.Theirs(kept.URL), said.Ours(".")}
}

// keep returns the connector c as it is kept: c when the store gave it its identity, and otherwise the connector the
// store keeps under its name, c itself, not connected, unless a connection at the same time kept one. One kept at
// another address is told, and nothing is to be written.
func (m *Manager) keep(ctx context.Context, c connectors.Connector) (connectors.Connector, said.Text, error) {
	if c.ID != "" {
		return c, nil, nil
	}
	kept, err := m.store.Add(ctx, c)
	if err != nil || kept.URL == c.URL {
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

// finish says that the connector c, kept or not, is connected, or keeps it and asks for the key of its first header that
// waits for one, or reads the tools of c and keeps them with it, each asking the owner.
func (m *Manager) finish(ctx context.Context, c connectors.Connector) (string, error) {
	if c.Connected {
		return c.Title + " is already connected.", nil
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
			c.Title, strings.TrimSuffix(h.Description, "."), c.Name), nil
	}
	definitions, failed, err := m.definitions(ctx, c)
	switch {
	case err != nil:
		return "", err
	case failed.Kind == connectors.Refused:
		return m.begin(ctx, c)
	case failed.Kind != 0:
		return c.Title + " did not connect: " + failed.Cause.Error(), nil
	}
	text, err := m.connected(ctx, c, definitions)
	return text.Plain(), err
}

// connected keeps the connector c, unless it is kept, and the tools of the definitions of its server, each asking the
// owner, which ends its sign-in, and returns the text of the connection, which names the tools without their
// descriptions, or that its name is connected at another address.
func (m *Manager) connected(ctx context.Context, c connectors.Connector, definitions connectors.Listing) (said.Text, error) {
	c, told, err := m.keep(ctx, c)
	if told != nil || err != nil {
		return told, err
	}
	k, err := m.keepTools(ctx, c, definitions)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(k.tools))
	for _, t := range k.tools {
		names = append(names, t.Name)
	}
	return slices.Concat(said.Text{
		said.Theirs(c.Title), said.Ours(" is connected as "), said.Theirs(c.Name), said.Ours(" with " + toolCount(len(k.tools)) + ": "),
		said.Theirs(strings.Join(names, ", ")), said.Ours("."),
	}, leftOut(k), said.Text{said.Ours("\nEvery tool asks the owner before it runs.")}), nil
}

// keptTools is what keeping the tools of a server did: the tools chosen of its definitions, the names of those the
// connector had not, of those that changed and of those it has no more, the names left out, and the number of the
// tools the server lists past the manager's tools, of which nothing was read.
type keptTools struct {
	tools                      []connectors.Tool
	added, changed, gone, left []string
	more                       int
}

// keepTools keeps, as the tools of the kept connector c, those chosen of the definitions of its server, an unchanged
// one with its state and any other asking the owner. A connection and a refresh both end here, so neither can lose
// what was left out.
func (m *Manager) keepTools(ctx context.Context, c connectors.Connector, definitions connectors.Listing) (keptTools, error) {
	k := keptTools{more: definitions.More}
	k.tools, k.left = m.choose(c, definitions.Definitions)
	err := m.toolStore.ReplaceTools(ctx, c, func(present []connectors.Tool) []connectors.Tool {
		var tools []connectors.Tool
		tools, k.added, k.changed, k.gone = merged(present, k.tools)
		return tools
	})
	return k, err
}

// leftOut returns the line of what k left out: the names of the tools left out of those read, then how many more the
// server lists; or nothing when there is neither.
func leftOut(k keptTools) said.Text {
	text := said.Text{said.Ours("\nLeft out: ")}
	if len(k.left) > 0 {
		text = append(text, said.Theirs(strings.Join(k.left, ", ")))
	}
	switch {
	case k.more == 0 && len(k.left) == 0:
		return nil
	case k.more == 0:
		return text
	case len(k.left) > 0:
		text = append(text, said.Ours(", "))
	}
	return append(text, said.Ours(strconv.Itoa(k.more)+" more"))
}

// definitions reads the definitions of the tools of the server of c, at most the manager's tools: failed is the server's failure, err the core's.
func (m *Manager) definitions(ctx context.Context, c connectors.Connector) (connectors.Listing, connectors.Failure, error) {
	s, err := m.vault.server(ctx, c)
	if err != nil {
		return connectors.Listing{}, connectors.Failure{}, err
	}
	return m.client.Tools(ctx, s, m.config.Tools)
}

// choose returns the tools of the definitions of the server of c, in the server's order, each asking the owner. It
// leaves out, and names, a tool whose name given to the model is longer than toolNameLength or equals an earlier
// one's, a tool whose name, description or schema the store cannot keep: with a NUL character or not UTF-8, a tool
// whose description or schema is longer than the manager's text, and a tool whose input schema cannot be read. The
// definitions are at most the manager's tools: the server was asked for no more.
func (m *Manager) choose(c connectors.Connector, definitions []connectors.Definition) ([]connectors.Tool, []string) {
	var kept []connectors.Tool
	var left []string
	seen := map[string]bool{}
	for _, d := range definitions {
		model := toolName(c.Name, d.Name)
		text := d.Name + d.Description + string(d.InputSchema)
		if len(model) > toolNameLength || seen[model] || strings.ContainsRune(text, 0) || !utf8.ValidString(text) ||
			len(d.Description) > m.config.Text || len(d.InputSchema) > m.config.Text || unreadable(d.InputSchema) {
			left = append(left, d.Name)
			continue
		}
		seen[model] = true
		kept = append(kept, connectors.Tool{
			Position: len(kept), Name: d.Name, Description: d.Description, InputSchema: d.InputSchema, State: connectors.Asks,
		})
	}
	return kept, left
}

// Key keeps key as the value of the first header of the connector name that waits for one, and goes on connecting.
func (m *Manager) Key(ctx context.Context, name, key string) (string, error) {
	return m.on(ctx, name, func(c connectors.Connector, found bool) (string, error) {
		if !found {
			return nothingAsks, nil
		}
		keys, err := m.vault.keys(ctx, c)
		if err != nil {
			return "", err
		}
		h, ok := waiting(c, keys)
		if !ok {
			return nothingAsks, nil
		}
		keys[h.Name] = fill(h.Value, key)
		if err := put(ctx, m.vault, c, secrets.Connector, keys); err != nil {
			return "", err
		}
		return m.finish(ctx, c)
	})
}

// fill returns the declared value of a header asked of the owner with its placeholder replaced by key, or key when
// nothing is declared.
func fill(declared, key string) string {
	if declared == "" {
		return key
	}
	at := placeholder.FindStringIndex(declared)
	return declared[:at[0]] + key + declared[at[1]:]
}

// named returns the kept tools of the connector c and the names chosen: tools, or the names of all its kept tools when
// tools is empty, from one read of the store.
func (m *Manager) named(ctx context.Context, c connectors.Connector, tools []string) ([]connectors.Tool, []string, error) {
	kept, err := m.toolStore.Tools(ctx, c)
	if err != nil || len(tools) > 0 {
		return kept, tools, err
	}
	for _, t := range kept {
		tools = append(tools, t.Name)
	}
	return kept, tools, nil
}

// SetTools sets the tools of the connector named in tools, or all its tools when tools is empty, to the state.
func (m *Manager) SetTools(ctx context.Context, connector string, tools []string, state string) (string, error) {
	return m.on(ctx, connector, func(c connectors.Connector, found bool) (string, error) {
		switch {
		case !found:
			return notConnected(connector), nil
		case !slices.Contains(connectors.States(), connectors.State(state)):
			return "There is no state " + state + ": a state is " + states() + ".", nil
		}
		kept, tools, err := m.named(ctx, c, tools)
		if err != nil {
			return "", err
		}
		for _, name := range tools {
			if !slices.ContainsFunc(kept, func(t connectors.Tool) bool { return t.Name == name }) {
				return c.Title + " has no tool " + name + ".", nil
			}
		}
		return fmt.Sprintf("%s: %s set to %s.", c.Title, toolCount(len(tools)), state),
			m.toolStore.SetState(ctx, c, tools, connectors.State(state))
	})
}

// Refresh reads the tools of the connected connector again: an unchanged tool keeps its state, a new or changed one
// asks. One that is not connected is told with what it waits for, and its server is asked nothing.
func (m *Manager) Refresh(ctx context.Context, connector string) (string, error) {
	return m.on(ctx, connector, func(c connectors.Connector, found bool) (string, error) {
		if !found {
			return notConnected(connector), nil
		}
		keys, err := m.vault.keys(ctx, c)
		if err != nil {
			return "", err
		}
		if state := pending(c, keys); state != "" {
			return c.Title + " is not refreshed: " + state + ".", nil
		}
		definitions, failed, err := m.definitions(ctx, c)
		switch {
		case err != nil:
			return "", err
		case failed.Kind != 0:
			return c.Title + " did not answer: " + failed.Cause.Error(), nil
		}
		k, err := m.keepTools(ctx, c, definitions)
		return fmt.Sprintf("%s: new %s; changed %s; gone %s.", c.Title, names(k.added), names(k.changed), names(k.gone)) + leftOut(k).Plain(), err
	})
}

// Remove ends the sign-in under way of the connector, and deletes its secrets, then the connector with its tools: a
// removal that failed after the secrets is finished by the next.
func (m *Manager) Remove(ctx context.Context, connector string) (string, error) {
	return m.on(ctx, connector, func(c connectors.Connector, found bool) (string, error) {
		if !found {
			return notConnected(connector), nil
		}
		m.signIns.end(connector)
		return c.Title + " is removed.", m.vault.remove(ctx, c)
	})
}

// List returns every connector with its tools and their states, from one read of the store, and what a connector that
// is not connected waits for by what is kept of it: a key, the sign-in whose link is kept, or nothing.
func (m *Manager) List(ctx context.Context) (string, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return "", err
	}
	var lines []string
	for _, l := range list {
		c := l.Connector
		keys, err := m.vault.keys(ctx, c)
		if err != nil {
			return "", err
		}
		line := c.Name + " — " + c.Title + ", " + c.URL
		if state := pending(c, keys); state != "" {
			line += ", " + state
		}
		lines = append(lines, line)
		for _, t := range l.Tools {
			lines = append(lines, "  "+t.Name+": "+string(t.State))
		}
	}
	if len(lines) == 0 {
		return "No MCP server is connected.", nil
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

// merged returns the tools of after to keep in place of present, each unchanged one with its present state, and the
// names of the tools of after that present has not, of those that changed, and of the tools of present that after
// has not.
func merged(present, after []connectors.Tool) (tools []connectors.Tool, added, changed, gone []string) {
	tools = slices.Clone(after)
	for i, t := range tools {
		j := slices.IndexFunc(present, func(p connectors.Tool) bool { return p.Name == t.Name })
		switch {
		case j < 0:
			added = append(added, t.Name)
		case unchanged(t, present[j]):
			tools[i].State = present[j].State
		default:
			changed = append(changed, t.Name)
		}
	}
	for _, p := range present {
		if !slices.ContainsFunc(after, func(t connectors.Tool) bool { return t.Name == p.Name }) {
			gone = append(gone, p.Name)
		}
	}
	return tools, added, changed, gone
}

// unchanged reports whether the tools a and b have the same name, description and schema.
func unchanged(a, b connectors.Tool) bool {
	return a.Name == b.Name && a.Description == b.Description && bytes.Equal(a.InputSchema, b.InputSchema)
}
