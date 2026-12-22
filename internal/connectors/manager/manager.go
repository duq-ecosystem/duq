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
	"strings"
	"time"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/connectors"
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
	// SignIns signs in to the servers, and Return is where a sign-in takes what the authorization server sent.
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
		vault:     &vault{secrets: d.Keys, client: connectors.ClientDocument(config.HubURL), renewal: make(chan struct{}, 1)}, signIns: d.SignIns, ret: d.Return, config: config,
		notify: d.Notify,
	}
}

// Start ends every sign-in the store holds as begun, which a core that ended left so: it keeps that the sign-in ended,
// then gives its notice. It is called once, before the core serves.
func (m *Manager) Start(ctx context.Context) error {
	list, err := m.store.List(ctx)
	if err != nil {
		return err
	}
	for _, c := range list {
		if !c.SigningIn {
			continue
		}
		if err := m.store.SetSigningIn(ctx, c.Name, false); err != nil {
			return err
		}
		m.notify(ctx, said{theirs(c.Title), ours(" was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good.")}.framed(m.config.Text))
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
	kept, err := m.store.Get(ctx, c.Name)
	switch {
	case errors.Is(err, connectors.ErrNotFound):
		return m.finish(ctx, c, false)
	case err != nil:
		return "", err
	case kept.URL != c.URL:
		return c.Name + " is connected at another address: " + kept.URL + ".", nil
	}
	return m.finish(ctx, kept, true)
}

// keep keeps the connector c, not connected, unless it was kept when its connection began; one a connection at the
// same time kept stays as that one kept it.
func (m *Manager) keep(ctx context.Context, c connectors.Connector, kept bool) error {
	if kept {
		return nil
	}
	return m.store.Add(ctx, c)
}

// unkeep drops the connector c, whose connection failed, when it was kept before and is not connected: one that was
// not kept was never written.
func (m *Manager) unkeep(ctx context.Context, c connectors.Connector, kept bool) error {
	if kept && !c.Connected {
		return m.drop(ctx, c.Name)
	}
	return nil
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
func (m *Manager) finish(ctx context.Context, c connectors.Connector, kept bool) (string, error) {
	if c.Connected {
		return c.Title + " is already connected.", nil
	}
	keys, err := m.vault.keys(ctx, c.Name)
	if err != nil {
		return "", err
	}
	if h, ok := waiting(c, keys); ok {
		return fmt.Sprintf("%s needs a key: %s. The owner sends: /key %s <key>",
			c.Title, strings.TrimSuffix(h.Description, "."), c.Name), m.keep(ctx, c, kept)
	}
	definitions, failed, err := m.definitions(ctx, c)
	switch {
	case err != nil:
		return "", err
	case errors.Is(failed, connectors.ErrUnauthorized):
		return m.begin(ctx, c, kept)
	case failed != nil:
		return c.Title + " did not connect: " + failed.Error(), m.unkeep(ctx, c, kept)
	}
	text, err := m.connected(ctx, c, kept, definitions)
	return unlessRemoved(c.Name, text.plain(), err)
}

// connected keeps the connector c, unless it was kept, and the tools of the definitions of its server, each asking the
// owner, which ends its sign-in, and returns the text of the connection, which names the tools without their
// descriptions.
func (m *Manager) connected(ctx context.Context, c connectors.Connector, kept bool, definitions []connectors.Definition) (said, error) {
	chosen, left := m.choose(c, definitions)
	names := make([]string, 0, len(chosen))
	for _, t := range chosen {
		names = append(names, t.Name)
	}
	if err := m.keep(ctx, c, kept); err != nil {
		return nil, err
	}
	if err := m.toolStore.ReplaceTools(ctx, c.Name, func(present []connectors.Tool) []connectors.Tool {
		tools, _, _, _ := merged(present, chosen)
		return tools
	}); err != nil {
		return nil, err
	}
	text := said{
		theirs(c.Title), ours(" is connected as "), theirs(c.Name), ours(" with " + toolCount(len(chosen)) + ": "),
		theirs(strings.Join(names, ", ")), ours("."),
	}
	if len(left) > 0 {
		text = append(text, ours("\nLeft out: "), theirs(strings.Join(left, ", ")))
	}
	return append(text, ours("\nEvery tool asks the owner before it runs.")), nil
}

// definitions reads the definitions of the tools of the server of c: failed is the server's failure, err the core's.
func (m *Manager) definitions(ctx context.Context, c connectors.Connector) (definitions []connectors.Definition, failed, err error) {
	s, err := m.vault.server(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	definitions, err = m.client.Tools(ctx, s)
	failed, err = apart(err)
	return definitions, failed, err
}

// choose returns the tools of the definitions of the server of c, in the server's order, each asking the owner. It
// leaves out, and names, a tool whose name given to the model is longer than toolNameLength or equals an earlier
// one's, a tool whose name, description or schema the store cannot keep: with a NUL character or not UTF-8, a tool
// whose description or schema is longer than the manager's text, and the tools past the manager's tools.
func (m *Manager) choose(c connectors.Connector, definitions []connectors.Definition) ([]connectors.Tool, []string) {
	var kept []connectors.Tool
	var left []string
	seen := map[string]bool{}
	for _, d := range definitions {
		model := toolName(c.Name, d.Name)
		text := d.Name + d.Description + string(d.InputSchema)
		if len(model) > toolNameLength || seen[model] || strings.ContainsRune(text, 0) || !utf8.ValidString(text) ||
			len(d.Description) > m.config.Text || len(d.InputSchema) > m.config.Text || len(kept) == m.config.Tools {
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
	c, told, err := m.known(ctx, name, nothingAsks)
	if told != "" || err != nil {
		return told, err
	}
	keys, err := m.vault.keys(ctx, name)
	if err != nil {
		return "", err
	}
	h, ok := waiting(c, keys)
	if !ok {
		return nothingAsks, nil
	}
	keys[h.Name] = fill(h.Value, key)
	if err := writeSecret(ctx, m.vault.secrets, secrets.Connector(name), keys); err != nil {
		return "", err
	}
	return m.finish(ctx, c, true)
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

// named returns the kept tools of the connector and the names chosen: tools, or the names of all its kept tools when
// tools is empty, from one read of the store.
func (m *Manager) named(ctx context.Context, connector string, tools []string) ([]connectors.Tool, []string, error) {
	kept, err := m.toolStore.Tools(ctx, connector)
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
	c, told, err := m.known(ctx, connector, notConnected(connector))
	if told != "" || err != nil {
		return told, err
	}
	if !slices.Contains(connectors.States(), connectors.State(state)) {
		return "There is no state " + state + ": a state is " + states() + ".", nil
	}
	kept, tools, err := m.named(ctx, connector, tools)
	if err != nil {
		return unlessRemoved(connector, "", err)
	}
	for _, name := range tools {
		if !slices.ContainsFunc(kept, func(t connectors.Tool) bool { return t.Name == name }) {
			return c.Title + " has no tool " + name + ".", nil
		}
	}
	if err := m.toolStore.SetState(ctx, connector, tools, connectors.State(state)); err != nil {
		return unlessRemoved(connector, "", err)
	}
	return fmt.Sprintf("%s: %s set to %s.", c.Title, toolCount(len(tools)), state), nil
}

// Refresh reads the tools of the connector again: an unchanged tool keeps its state, a new or changed one asks.
func (m *Manager) Refresh(ctx context.Context, connector string) (string, error) {
	c, told, err := m.known(ctx, connector, notConnected(connector))
	if told != "" || err != nil {
		return told, err
	}
	definitions, failed, err := m.definitions(ctx, c)
	switch {
	case err != nil:
		return "", err
	case failed != nil:
		return c.Title + " did not answer: " + failed.Error(), nil //nolint:nilerr // a server that fails is told with its cause (external-connectors).
	}
	after, _ := m.choose(c, definitions)
	var added, changed, gone []string
	if err := m.toolStore.ReplaceTools(ctx, connector, func(present []connectors.Tool) []connectors.Tool {
		var tools []connectors.Tool
		tools, added, changed, gone = merged(present, after)
		return tools
	}); err != nil {
		return unlessRemoved(connector, "", err)
	}
	return fmt.Sprintf("%s: new %s; changed %s; gone %s.", c.Title, names(added), names(changed), names(gone)), nil
}

// Remove ends the sign-in under way of the connector, and deletes the connector, its tools, its secret and its
// sign-in.
func (m *Manager) Remove(ctx context.Context, connector string) (string, error) {
	c, told, err := m.known(ctx, connector, notConnected(connector))
	if told != "" || err != nil {
		return told, err
	}
	return c.Title + " is removed.", m.drop(ctx, connector)
}

// List returns every connector with its tools and their states, and what a connector that is not connected waits
// for: a key, or a sign-in.
func (m *Manager) List(ctx context.Context) (string, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return "", err
	}
	var lines []string
	for _, c := range list {
		tools, kept, err := m.tools(ctx, c.Name)
		if err != nil {
			return "", err
		}
		if !kept {
			continue
		}
		keys, err := m.vault.keys(ctx, c.Name)
		if err != nil {
			return "", err
		}
		line := c.Name + " — " + c.Title + ", " + c.URL
		_, waits := waiting(c, keys)
		switch {
		case waits:
			line += ", waits for a key"
		case !c.Connected:
			line += ", waits for a sign-in"
		}
		lines = append(lines, line)
		for _, t := range tools {
			lines = append(lines, "  "+t.Name+": "+string(t.State))
		}
	}
	if len(lines) == 0 {
		return "No MCP server is connected.", nil
	}
	return strings.Join(lines, "\n"), nil
}

// known returns the kept connector name, or the text unknown when there is none.
func (m *Manager) known(ctx context.Context, name, unknown string) (connectors.Connector, string, error) {
	c, err := m.store.Get(ctx, name)
	if errors.Is(err, connectors.ErrNotFound) {
		return c, unknown, nil
	}
	return c, "", err
}

// unlessRemoved returns text and err of an action on the connector name, which was read before, or, when err says that
// it is not kept, the answer that it is not connected: it was removed meanwhile.
func unlessRemoved(name, text string, err error) (string, error) {
	if errors.Is(err, connectors.ErrNotFound) {
		return notConnected(name), nil
	}
	return text, err
}

// tools returns the tools of the listed connector name, and whether it is still kept.
func (m *Manager) tools(ctx context.Context, name string) (kept []connectors.Tool, ok bool, err error) {
	kept, err = m.toolStore.Tools(ctx, name)
	if errors.Is(err, connectors.ErrNotFound) {
		return nil, false, nil
	}
	return kept, err == nil, err
}

// drop stops the exchange of the sign-in under way of the connector name and waits for its end, deletes its secret and
// its sign-in, then the connector and its tools; a connector removed meanwhile is dropped.
func (m *Manager) drop(ctx context.Context, name string) error {
	m.signIns.forget(name)
	if err := m.vault.forget(ctx, name); err != nil {
		return err
	}
	if err := m.store.Remove(ctx, name); !errors.Is(err, connectors.ErrNotFound) {
		return err
	}
	return nil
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
