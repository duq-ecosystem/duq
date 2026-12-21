package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// placeholder matches the {variable} of the declared value of a header.
var placeholder = regexp.MustCompile(`\{[^{}]*\}`)

// nothingAsks is the answer to a key no connector waits for.
const nothingAsks = "Nothing asks for a key."

// streamableHTTP is the transport of a server connected by its address.
const streamableHTTP = "streamable-http"

// Manager holds the actions over the connectors. Each returns the text told to the owner; a failure of a server or of
// the registry is text that says so, and only a failure of the core is an error.
type Manager struct {
	store    Store
	client   *mcp.Client
	registry *registry.Client
	secrets  secrets.Store
	featured []Featured
	signIns  *SignIns
	// tools is the most tools kept of a server, and text the most bytes of a tool's description and of its schema.
	tools, text int
	// renewals holds the mutex each connector's token is renewed under; mu guards it.
	mu       sync.Mutex
	renewals map[string]*sync.Mutex
}

// NewManager returns the manager of the connectors in store, reached by client, found in the shipped list and in
// the registry, with their keys and sign-ins in the store of secrets, signed in to by signIns, that keeps at most
// tools tools of a server, each with a description and a schema of at most text bytes.
func NewManager(store Store, client *mcp.Client, reg *registry.Client, keys secrets.Store, signIns *SignIns,
	tools, text int,
) (*Manager, error) {
	featured, err := loadFeatured()
	if err != nil {
		return nil, err
	}
	return &Manager{
		store: store, client: client, registry: reg, secrets: keys, featured: featured, signIns: signIns, tools: tools, text: text,
		renewals: map[string]*sync.Mutex{},
	}, nil
}

// Search returns the shipped servers not connected yet, then, for a non-empty query, the servers of the registry
// whose name has it.
func (m *Manager) Search(ctx context.Context, query string) (string, error) {
	var lines []string
	for _, f := range m.featured {
		_, err := m.store.Get(ctx, f.Name)
		switch {
		case errors.Is(err, ErrNotFound):
			lines = append(lines, serverLine(f.Name, f.Title, f.Description, false))
		case err != nil:
			return "", err
		}
	}
	if query != "" {
		entries, err := m.registry.Search(ctx, query)
		if err != nil {
			lines = append(lines, "The registry did not answer: "+err.Error())
		}
		for _, e := range entries {
			lines = append(lines, serverLine(e.Name, title(e), e.Description, needsKey(e.Headers)))
		}
	}
	if len(lines) == 0 {
		return `Nothing found for "` + query + `".`, nil
	}
	return strings.Join(lines, "\n"), nil
}

// serverLine returns the line of a server in a search.
func serverLine(name, title, description string, key bool) string {
	line := name + " — " + title + ": " + description
	if key {
		line += " (needs a key)"
	}
	return line
}

// title returns the title of the registry entry e, or its name when it has none.
func title(e registry.Entry) string {
	if e.Title == "" {
		return e.Name
	}
	return e.Title
}

// needsKey reports whether one of the headers is required and asked of the owner.
func needsKey(headers []registry.Header) bool {
	return slices.ContainsFunc(headers, func(h registry.Header) bool { return h.Required && asked(h.Value) })
}

// asked reports whether a header declared with the value is asked of the owner: the value is empty or has a
// placeholder.
func asked(value string) bool {
	return value == "" || placeholder.MatchString(value)
}

// Connect connects the server: a kept connector's name, an https address, a name of the shipped list, or a name of
// the registry. A kept connector that is not connected is gone on with.
func (m *Manager) Connect(ctx context.Context, server string) (string, error) {
	c, refused, err := m.connector(ctx, server)
	if refused != "" || err != nil {
		return refused, err
	}
	return m.connect(ctx, c)
}

// connector returns the kept connector of the server, or the one it resolves to, or why Duq does not connect it.
func (m *Manager) connector(ctx context.Context, server string) (Connector, string, error) {
	c, err := m.store.Get(ctx, server)
	if !errors.Is(err, ErrNotFound) {
		return c, "", err
	}
	resolved, unknown := m.resolve(ctx, server)
	if unknown != nil {
		return c, server + " did not connect: " + unknown.Error(), nil //nolint:nilerr // a server that fails is told with its cause (external-connectors).
	}
	if refused := address(resolved.URL); refused != "" {
		return c, server + " is not an address Duq connects to: " + refused, nil
	}
	for _, h := range resolved.Headers {
		if h.Required && len(placeholder.FindAllString(h.Value, 2)) > 1 {
			return c, resolved.Title + " declares the header " + h.Name +
				" with more than one value to fill; Duq does not connect it.", nil
		}
	}
	return resolved, "", nil
}

// connect keeps the connector c, unless one of its name is kept, and connects it.
func (m *Manager) connect(ctx context.Context, c Connector) (string, error) {
	c, err := m.kept(ctx, c)
	if err != nil {
		return "", err
	}
	if c.Connected {
		return c.Title + " is already connected.", nil
	}
	return m.finish(ctx, c)
}

// address returns why raw is not an address Duq connects to: one of https with a host, without user information, a
// query or a fragment; or "".
func address(raw string) string {
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return err.Error()
	case u.Scheme != "https" || u.Host == "":
		return "it is not https with a host"
	case u.User != nil:
		return "it carries user information"
	case u.RawQuery != "" || u.Fragment != "":
		return "it carries a query or a fragment"
	}
	return ""
}

// kept keeps the connector c, not connected, and returns it, or returns the kept connector of its name.
func (m *Manager) kept(ctx context.Context, c Connector) (Connector, error) {
	err := m.store.Add(ctx, c)
	if errors.Is(err, ErrExists) {
		return m.store.Get(ctx, c.Name)
	}
	return c, err
}

// resolve returns the connector of the server: a name or an address of the shipped list, another https address, or
// a name of the registry.
func (m *Manager) resolve(ctx context.Context, server string) (Connector, error) {
	if i := slices.IndexFunc(m.featured, func(f Featured) bool { return f.Name == server || f.URL == server }); i >= 0 {
		f := m.featured[i]
		return Connector{Name: f.Name, Title: f.Title, URL: f.URL, Transport: f.Transport}, nil
	}
	if strings.HasPrefix(server, "https://") {
		u, err := url.Parse(server)
		if err != nil {
			return Connector{}, err
		}
		return Connector{Name: hostName(u.Host), Title: u.Host, URL: server, Transport: streamableHTTP}, nil
	}
	e, err := m.registry.Get(ctx, server)
	if err != nil {
		return Connector{}, err
	}
	headers := make([]Header, 0, len(e.Headers))
	for _, h := range e.Headers {
		headers = append(headers, Header(h))
	}
	// A name is taken by a shipped server, or by a kept connector at another address.
	taken := func(name string) bool {
		kept, err := m.store.Get(ctx, name)
		return slices.ContainsFunc(m.featured, func(f Featured) bool { return f.Name == name }) || err == nil && kept.URL != e.URL
	}
	return Connector{
		Name: entryName(e.Name, taken), Title: title(e), URL: e.URL, Transport: e.Transport, Headers: headers,
	}, nil
}

// finish asks for the key of the first header of the kept connector c that waits for one, or reads the tools of c
// and keeps them, each asking the owner.
func (m *Manager) finish(ctx context.Context, c Connector) (string, error) {
	keys, err := m.keys(ctx, c.Name)
	if err != nil {
		return "", err
	}
	if h, ok := waiting(c, keys); ok {
		return fmt.Sprintf("%s needs a key: %s. The owner sends: /key %s <key>",
			c.Title, strings.TrimSuffix(h.Description, "."), c.Name), nil
	}
	s, err := m.server(ctx, c)
	if err != nil {
		return "", err
	}
	definitions, err := m.client.Tools(ctx, s)
	if errors.Is(err, mcp.ErrUnauthorized) {
		return m.unauthorized(ctx, c, false)
	}
	if err != nil {
		return c.Title + " did not connect: " + err.Error(), m.drop(ctx, c.Name)
	}
	return m.connected(ctx, c, definitions)
}

// unauthorized answers a server of c that asks for a sign-in, at its connection or, again, at a call of a tool: it
// starts a sign-in, or says why Duq cannot sign in. A connection that cannot be signed in is dropped.
func (m *Manager) unauthorized(ctx context.Context, c Connector, again bool) (string, error) {
	var text string
	switch {
	case m.signIns.publicURL == "":
		text = c.Title + " asks for a sign-in. Duq needs a public address for it: " +
			"run the install command again and give one."
	case c.Transport != streamableHTTP:
		text = c.Title + " asks for a sign-in over a transport Duq cannot sign in over."
	default:
		return m.begin(ctx, c, again)
	}
	if again {
		return text, nil
	}
	return text, m.drop(ctx, c.Name)
}

// connected keeps the tools of the definitions of the server of c, each asking the owner, and returns the text of
// the connection, which names the tools without their descriptions.
func (m *Manager) connected(ctx context.Context, c Connector, definitions []mcp.Definition) (string, error) {
	kept, left := m.choose(c, definitions)
	names := make([]string, 0, len(kept))
	for _, t := range kept {
		names = append(names, t.Name)
	}
	if err := m.store.SetTools(ctx, c.Name, kept); err != nil {
		return "", err
	}
	text := []string{fmt.Sprintf("%s is connected as %s with %d tools: %s.", c.Title, c.Name, len(kept), strings.Join(names, ", "))}
	if len(left) > 0 {
		text = append(text, "Left out: "+strings.Join(left, ", "))
	}
	text = append(text, "Every tool asks the owner before it runs.")
	return strings.Join(text, "\n"), nil
}

// read reads the tools of the server of c, chosen.
func (m *Manager) read(ctx context.Context, c Connector) ([]Tool, []string, error) {
	s, err := m.server(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	definitions, err := m.client.Tools(ctx, s)
	if err != nil {
		return nil, nil, err
	}
	kept, left := m.choose(c, definitions)
	return kept, left, nil
}

// choose returns the tools of the definitions of the server of c, in the server's order, each asking the owner. It
// leaves out, and names, a tool whose name given to the model is longer than toolNameLength or equals an earlier
// one's, a tool whose name, description or schema the store cannot keep: with a NUL character or not UTF-8, a tool
// whose description or schema is longer than the manager's text, and the tools past the manager's tools.
func (m *Manager) choose(c Connector, definitions []mcp.Definition) ([]Tool, []string) {
	var kept []Tool
	var left []string
	seen := map[string]bool{}
	for _, d := range definitions {
		model := toolName(c.Name, d.Name)
		text := d.Name + d.Description + string(d.InputSchema)
		if len(model) > toolNameLength || seen[model] || strings.ContainsRune(text, 0) || !utf8.ValidString(text) ||
			len(d.Description) > m.text || len(d.InputSchema) > m.text || len(kept) == m.tools {
			left = append(left, d.Name)
			continue
		}
		seen[model] = true
		kept = append(kept, Tool{
			Position: len(kept), Name: d.Name, Description: d.Description, InputSchema: d.InputSchema, State: Asks,
		})
	}
	return kept, left
}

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

// Key keeps key as the value of the first header of the connector name that waits for one, and goes on connecting.
func (m *Manager) Key(ctx context.Context, name, key string) (string, error) {
	c, err := m.store.Get(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return nothingAsks, nil
	}
	if err != nil {
		return "", err
	}
	keys, err := m.keys(ctx, name)
	if err != nil {
		return "", err
	}
	h, ok := waiting(c, keys)
	if !ok {
		return nothingAsks, nil
	}
	keys[h.Name] = fill(h.Value, key)
	value, err := json.Marshal(keys)
	if err != nil {
		return "", err
	}
	if err := m.secrets.Put(ctx, secretName(name), string(value)); err != nil {
		return "", err
	}
	return m.finish(ctx, c)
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

// drop deletes the connector name, its tools, its secret and its sign-in.
func (m *Manager) drop(ctx context.Context, name string) error {
	if err := m.store.Remove(ctx, name); err != nil {
		return err
	}
	return errors.Join(m.secrets.Delete(ctx, secretName(name)), m.secrets.Delete(ctx, grantName(name)))
}

// SetTools sets the tools of the connector named in tools, or all its tools when tools is empty, to the state.
func (m *Manager) SetTools(ctx context.Context, connector string, tools []string, state string) (string, error) {
	c, err := m.store.Get(ctx, connector)
	if errors.Is(err, ErrNotFound) {
		return notConnected(connector), nil
	}
	if err != nil {
		return "", err
	}
	if !slices.Contains([]State{Asks, Free, Off}, State(state)) {
		return "There is no state " + state + ": a tool asks, is free or is off.", nil
	}
	kept, err := m.store.Tools(ctx, connector)
	if err != nil {
		return "", err
	}
	if len(tools) == 0 {
		for _, t := range kept {
			tools = append(tools, t.Name)
		}
	}
	for _, name := range tools {
		if !slices.ContainsFunc(kept, func(t Tool) bool { return t.Name == name }) {
			return c.Title + " has no tool " + name + ".", nil
		}
	}
	if err := m.store.SetState(ctx, connector, tools, State(state)); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s: %d tools set to %s.", c.Title, len(tools), state), nil
}

// notConnected returns the answer about the connector name that is not kept.
func notConnected(name string) string {
	return "No MCP server is connected as " + name + "."
}

// Refresh reads the tools of the connector again: the store keeps the state of an unchanged tool, a new or changed
// one asks.
func (m *Manager) Refresh(ctx context.Context, connector string) (string, error) {
	c, err := m.store.Get(ctx, connector)
	if errors.Is(err, ErrNotFound) {
		return notConnected(connector), nil
	}
	if err != nil {
		return "", err
	}
	before, err := m.store.Tools(ctx, connector)
	if err != nil {
		return "", err
	}
	after, _, err := m.read(ctx, c)
	if err != nil {
		return c.Title + " did not answer: " + err.Error(), nil //nolint:nilerr // a server that fails is told with its cause (external-connectors).
	}
	added, changed, gone := compare(before, after)
	if err := m.store.SetTools(ctx, connector, after); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s: new %s; changed %s; gone %s.", c.Title, names(added), names(changed), names(gone)), nil
}

// compare returns the names of the tools of after that before has not, of those that changed, and of the tools of
// before that after has not.
func compare(before, after []Tool) (added, changed, gone []string) {
	for _, t := range after {
		j := slices.IndexFunc(before, func(b Tool) bool { return b.Name == t.Name })
		switch {
		case j < 0:
			added = append(added, t.Name)
		case !before[j].Unchanged(t):
			changed = append(changed, t.Name)
		}
	}
	for _, b := range before {
		if !slices.ContainsFunc(after, func(t Tool) bool { return t.Name == b.Name }) {
			gone = append(gone, b.Name)
		}
	}
	return added, changed, gone
}

// names returns the names joined by commas, or none when there is none.
func names(list []string) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(list, ", ")
}

// Remove ends the sign-in under way of the connector, and deletes the connector, its tools, its secret and its
// sign-in.
func (m *Manager) Remove(ctx context.Context, connector string) (string, error) {
	c, err := m.store.Get(ctx, connector)
	if errors.Is(err, ErrNotFound) {
		return notConnected(connector), nil
	}
	if err != nil {
		return "", err
	}
	m.signIns.forget(connector)
	return c.Title + " is removed.", m.drop(ctx, connector)
}

// List returns every connector with its tools and their states, and what a connector that is not connected waits
// for: a key, or a sign-in.
func (m *Manager) List(ctx context.Context) (string, error) {
	list, err := m.store.List(ctx)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "No MCP server is connected.", nil
	}
	var lines []string
	for _, c := range list {
		keys, err := m.keys(ctx, c.Name)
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
		tools, err := m.store.Tools(ctx, c.Name)
		if err != nil {
			return "", err
		}
		for _, t := range tools {
			lines = append(lines, "  "+t.Name+": "+string(t.State))
		}
	}
	return strings.Join(lines, "\n"), nil
}
