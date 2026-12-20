package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// placeholder matches the {variable} of the declared value of a header.
var placeholder = regexp.MustCompile(`\{[^{}]*\}`)

// nothingAsks is the answer to a key no connector waits for.
const nothingAsks = "Nothing asks for a key."

// streamableHTTP is the transport of a server connected by its address.
const streamableHTTP = "streamable-http"

// Limits are the bounds of what is kept of a server: its tools, and the bytes of a tool's description and of its
// schema.
type Limits struct {
	Tools int
	Text  int
	// Definitions is the most bytes of the names, descriptions and schemas of all the kept tools of one server.
	Definitions int
}

// Manager holds the actions over the connectors. Each returns the text told to the owner; a failure of a server or of
// the registry is text that says so, and only a failure of the core is an error.
type Manager struct {
	store    Store
	client   *mcp.Client
	registry *registry.Client
	secrets  secrets.Store
	featured []Featured
	signIns  *SignIns
	limits   Limits
	// timeout bounds the start of a sign-in, until its link.
	timeout time.Duration

	mu sync.Mutex
	// renewing holds, by the connector's name, the lock of one slot held by one renewal of its token, a keeping of
	// its grant, a keeping of a key, or its removal at a time. A lock is never deleted, so that a waiter on it and a
	// newcomer hold the same one: the map keeps one small lock for every name used in this process.
	renewing map[string]chan struct{}
}

// NewManager returns the manager of the connectors in store, reached by client, found in the shipped list and in
// the registry, with their keys and sign-ins in the store of secrets, signed in to by signIns, of whose servers it
// keeps within limits, and whose sign-ins give their link within timeout.
func NewManager(store Store, client *mcp.Client, reg *registry.Client, keys secrets.Store, signIns *SignIns,
	limits Limits, timeout time.Duration,
) (*Manager, error) {
	featured, err := loadFeatured()
	if err != nil {
		return nil, err
	}
	return &Manager{
		store: store, client: client, registry: reg, secrets: keys, featured: featured, signIns: signIns, limits: limits,
		timeout: timeout, renewing: map[string]chan struct{}{},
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
			lines = append(lines, serverLine(f.Name, f.Title, f.Description, false, true))
		case err != nil:
			return "", err
		}
	}
	if query != "" {
		entries, err := m.registry.Search(ctx, query)
		if err != nil {
			lines = append(lines, "The registry did not answer: "+told(err))
		}
		for _, e := range entries {
			lines = append(lines, serverLine(e.Name, title(e), e.Description,
				needsKey(e.Headers), false))
		}
	}
	if len(lines) == 0 {
		return `Nothing found for "` + query + `".`, nil
	}
	return strings.Join(lines, "\n"), nil
}

// notCheckedLine is the mark of the line of a server in a search that is not of the list shipped with Duq.
const notCheckedLine = " (not checked by Duq)"

// notCheckedCard is the mark of the card of a connection of a server that is not of the list shipped with Duq.
const notCheckedCard = "Not checked by Duq."

// shippedName reports whether name is the name of a server of the list shipped with Duq.
func (m *Manager) shippedName(name string) bool {
	return slices.ContainsFunc(m.featured, func(f Featured) bool { return f.Name == name })
}

// serverLine returns the line of a server in a search, marked when it needs a key and when it is not checked.
func serverLine(name, title, description string, key, checked bool) string {
	line := name + " — " + title + ": " + description
	if key {
		line += " (needs a key)"
	}
	if !checked {
		line += notCheckedLine
	}
	return line
}

// told returns the error of a server, of the registry or of an authorization server as the text told of it to the
// owner: as Duq shows a server's text (registry.Shown), its first line without control or format characters, cut at
// registry.ShownLength characters.
func told(err error) string {
	return registry.Shown(err.Error())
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
	c, _, refusal, err := m.connector(ctx, server)
	if refusal != "" || err != nil {
		return refusal, err
	}
	return m.connectTo(ctx, server, c)
}

// connector returns the connector of the server, kept or resolved, and whether it is checked: a kept connector of a
// shipped name, or a server resolved from the shipped list; or the refusal of a server Duq does not connect; or the
// error of the core.
func (m *Manager) connector(ctx context.Context, server string) (c Connector, checked bool, refusal string, err error) {
	c, err = m.store.Get(ctx, server)
	if !errors.Is(err, ErrNotFound) {
		return c, m.shippedName(c.Name), "", err
	}
	c, checked, unknown, err := m.resolve(ctx, server)
	switch {
	case err != nil:
		return Connector{}, false, "", err
	case errors.As(unknown, new(notAddress)), errors.As(unknown, new(takenName)), errors.As(unknown, new(noName)):
		return Connector{}, false, server + " " + unknown.Error(), nil
	case unknown != nil:
		return Connector{}, false, server + " did not connect: " + told(unknown), nil
	}
	if h, ok := unfillable(c); ok {
		return Connector{}, false, c.Title + " declares the header " + h.Name + " with more than one value to fill; " +
			"Duq does not connect it.", nil
	}
	return c, checked, "", nil
}

// connectTo keeps the connector c of the server, unless one of its name is kept, and connects the kept connector;
// one of its name kept at another address is refused, so that no other server than c is connected.
func (m *Manager) connectTo(ctx context.Context, server string, c Connector) (string, error) {
	kept, err := m.kept(ctx, c)
	if err != nil {
		return "", err
	}
	if kept.URL != c.URL {
		return server + " " + takenName{name: c.Name}.Error(), nil
	}
	c = kept
	if c.Connected {
		return c.Title + " is already connected.", nil
	}
	return m.finish(ctx, c)
}

// unfillable returns the first required header of c whose declared value has more than one placeholder, which one
// key cannot fill, and whether there is one.
func unfillable(c Connector) (Header, bool) {
	for _, h := range c.Headers {
		if h.Required && len(placeholder.FindAllString(h.Value, 2)) > 1 {
			return h, true
		}
	}
	return Header{}, false
}

// kept keeps the connector c, not connected, and returns it, or returns the kept connector of its name.
func (m *Manager) kept(ctx context.Context, c Connector) (Connector, error) {
	err := m.store.Add(ctx, c)
	if errors.Is(err, ErrExists) {
		return m.store.Get(ctx, c.Name)
	}
	return c, err
}

// resolve returns the connector of the server, and whether it is checked: a name or an address of the shipped list,
// which is checked, another https address, or a name of the registry; or unknown, why the server is not one Duq
// connects, which is a notAddress for an address that is not one Duq connects to, a takenName, or a noName for a
// server whose connector's name would be empty; or the error of the core.
func (m *Manager) resolve(ctx context.Context, server string) (c Connector, checked bool, unknown, err error) {
	c, checked, unknown, err = m.found(ctx, server)
	if err == nil && unknown == nil && c.Name == "" {
		return Connector{}, false, noName{}, nil
	}
	return c, checked, unknown, err
}

// noName is the error of a server whose connector's name would be empty, which no command can name.
type noName struct{}

func (noName) Error() string {
	return "cannot be kept: it has no name Duq can use."
}

// found returns what resolve does, whatever the connector's name is.
func (m *Manager) found(ctx context.Context, server string) (c Connector, checked bool, unknown, err error) {
	if i := slices.IndexFunc(m.featured, func(f Featured) bool { return f.Name == server || f.URL == server }); i >= 0 {
		f := m.featured[i]
		return Connector{Name: f.Name, Title: f.Title, URL: f.URL, Transport: f.Transport}, true, nil, nil
	}
	if strings.HasPrefix(server, "https://") {
		u, err := Address(server)
		if err != nil {
			return Connector{}, false, notAddress{reason: err}, nil
		}
		name := hostName(u.Host)
		if m.shippedName(name) {
			name = addressName(name)
		}
		c := Connector{Name: name, Title: registry.Shown(u.Host), URL: server, Transport: streamableHTTP}
		unknown, err := m.taken(ctx, c)
		return c, false, unknown, err
	}
	e, err := m.registry.Get(ctx, server)
	if err != nil {
		return Connector{}, false, err, nil
	}
	if _, err := Address(e.URL); err != nil {
		return Connector{}, false, notAddress{reason: err}, nil
	}
	name, err := m.registryName(ctx, e)
	if err != nil {
		return Connector{}, false, nil, err
	}
	headers := make([]Header, 0, len(e.Headers))
	for _, h := range e.Headers {
		headers = append(headers, Header(h))
	}
	c = Connector{Name: name, Title: title(e), URL: e.URL, Transport: e.Transport, Headers: headers}
	unknown, err = m.taken(ctx, c)
	return c, false, unknown, err
}

// takenName is the error of a server whose connector's name is taken.
type takenName struct {
	name string
}

func (t takenName) Error() string {
	return "cannot be kept: the name " + t.name + " is taken."
}

// taken returns a takenName when the name of c, of an address or of the registry, is a shipped server's or a kept
// connector's at another address; or the error of the core.
func (m *Manager) taken(ctx context.Context, c Connector) (unknown, err error) {
	if m.shippedName(c.Name) {
		return takenName{name: c.Name}, nil
	}
	kept, err := m.store.Get(ctx, c.Name)
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	case kept.URL != c.URL:
		return takenName{name: c.Name}, nil
	}
	return nil, nil
}

// registryName returns the name of the connector of the registry entry e: the name of its last segment, or its
// qualified name when a shipped server, or a kept connector at another address, has that name.
func (m *Manager) registryName(ctx context.Context, e registry.Entry) (string, error) {
	name := entryName(e.Name)
	if m.shippedName(name) {
		return qualifiedName(e.Name), nil
	}
	kept, err := m.store.Get(ctx, name)
	switch {
	case errors.Is(err, ErrNotFound):
		return name, nil
	case err != nil:
		return "", err
	case kept.URL != e.URL:
		return qualifiedName(e.Name), nil
	}
	return name, nil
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
		return c.Title + " did not connect: " + told(err), m.drop(ctx, c.Name)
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
// the connection.
func (m *Manager) connected(ctx context.Context, c Connector, definitions []mcp.Definition) (string, error) {
	kept, left := choose(c, definitions, m.limits)
	lines := make([]string, 0, len(kept))
	for _, t := range kept {
		lines = append(lines, t.Name+": "+registry.Shown(t.Description))
	}
	if err := m.store.SetTools(ctx, c.Name, kept); err != nil {
		return vanished(err, c.Name)
	}
	text := []string{c.Title + " is connected as " + c.Name + "."}
	text = append(text, lines...)
	if len(left) > 0 {
		text = append(text, leftOutLine(left))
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
	kept, left := choose(c, definitions, m.limits)
	return kept, left, nil
}

// choose returns the tools of the definitions of the server of c, in the server's order, each asking the owner, at
// most limits.Tools of them. It leaves out, and names, a tool whose name given to the model is longer than
// toolNameLength or equals an earlier one's, whose description or schema is longer than limits.Text bytes, a tool
// the store cannot keep or whose schema an engine does not take, a tool that would pass limits.Definitions bytes of
// all the kept tools, and every tool past the bound.
func choose(c Connector, definitions []mcp.Definition, limits Limits) ([]Tool, []string) {
	var kept []Tool
	var left []string
	seen := map[string]bool{}
	total := 0
	for _, d := range definitions {
		model := toolName(c.Name, d.Name)
		size := len(d.Name) + len(d.Description) + len(d.InputSchema)
		if seen[model] || len(kept) == limits.Tools || total+size > limits.Definitions || !keepable(model, d, limits) {
			left = append(left, d.Name)
			continue
		}
		seen[model] = true
		total += size
		kept = append(kept, Tool{
			Position: len(kept), Name: d.Name, Description: d.Description, InputSchema: d.InputSchema, State: Asks,
		})
	}
	return kept, left
}

// keepable reports whether the definition d, given to the model as model, can be kept: its name given to the model
// is at most toolNameLength long, its description and schema at most limits.Text bytes, the store can keep it, its
// name is plain, and its schema is one every engine takes.
func keepable(model string, d mcp.Definition, limits Limits) bool {
	return len(model) <= toolNameLength && len(d.Description) <= limits.Text && len(d.InputSchema) <= limits.Text &&
		registry.Keepable(d.Name, d.Description, string(d.InputSchema)) && registry.Plain(d.Name) &&
		tools.ObjectSchema(d.InputSchema)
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
	g, err := m.load(c.Name)(ctx)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return s, nil
	case err != nil:
		return mcp.Server{}, err
	}
	s.OAuth = m.oauth(c.Name, &g)
	return s, nil
}

// oauth returns the sign-in of the sessions of the server of the connector name, from the kept grant g or nil.
func (m *Manager) oauth(name string, g *mcp.Grant) *mcp.OAuth {
	return &mcp.OAuth{
		Client: ClientDocument(m.signIns.publicURL), Grant: g, Keep: m.keep(name), Load: m.load(name),
		Renewing: m.renewal(name),
	}
}

// under runs f under the lock of the connector name, which its removal holds.
func (m *Manager) under(name string, f func() error) error {
	lock := m.renewal(name)
	lock <- struct{}{}
	defer func() { <-lock }()
	return f()
}

// renewal returns the lock of the renewals of the connector name.
func (m *Manager) renewal(name string) chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	lock, ok := m.renewing[name]
	if !ok {
		lock = make(chan struct{}, 1)
		m.renewing[name] = lock
	}
	return lock
}

// load returns the function that reads the kept grant of the connector name.
func (m *Manager) load(name string) func(context.Context) (mcp.Grant, error) {
	return func(ctx context.Context) (mcp.Grant, error) {
		var g mcp.Grant
		value, err := m.secrets.Get(ctx, grantName(name))
		if err != nil {
			return g, err
		}
		return g, json.Unmarshal([]byte(value), &g)
	}
}

// keep returns the function that keeps a grant of the connector name as its secret; it refuses, with the store's
// ErrNotFound, when the connector is removed. It is called under the lock of the renewals of the connector.
func (m *Manager) keep(name string) func(context.Context, mcp.Grant) error {
	return func(ctx context.Context, g mcp.Grant) error {
		if _, err := m.store.Get(ctx, name); err != nil {
			return err
		}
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
// The kept keys are read, and what waits is decided, under the connector's lock, so that two keys at once keep both.
func (m *Manager) Key(ctx context.Context, name, key string) (string, error) {
	var c Connector
	asks := false
	err := m.under(name, func() error {
		var err error
		if c, err = m.store.Get(ctx, name); err != nil {
			return err
		}
		keys, err := m.keys(ctx, name)
		if err != nil {
			return err
		}
		h, ok := waiting(c, keys)
		if !ok {
			return nil
		}
		asks = true
		keys[h.Name] = fill(h.Value, key)
		value, err := json.Marshal(keys)
		if err != nil {
			return err
		}
		return m.secrets.Put(ctx, secretName(name), string(value))
	})
	if errors.Is(err, ErrNotFound) || err == nil && !asks {
		return nothingAsks, nil
	}
	if err != nil {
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

// drop deletes the connector name, its tools, its secret and its sign-in under the connector's lock, which it keeps.
// The secrets are deleted whatever the store answered; a connector already removed is no error.
func (m *Manager) drop(ctx context.Context, name string) error {
	return m.under(name, func() error {
		err := m.store.Remove(ctx, name)
		if errors.Is(err, ErrNotFound) {
			err = nil
		}
		return errors.Join(err, m.secrets.Delete(ctx, secretName(name)), m.secrets.Delete(ctx, grantName(name)))
	})
}

// SetTools sets the tools of the connector named in tools, or all its tools when tools is empty, to the state.
func (m *Manager) SetTools(ctx context.Context, connector string, tools []string, state string) (string, error) {
	c, names, refusal, err := m.chosen(ctx, connector, tools, state)
	if refusal != "" || err != nil {
		return refusal, err
	}
	if len(names) > 0 {
		if err := m.store.SetState(ctx, connector, names, State(state)); err != nil {
			return vanished(err, connector)
		}
	}
	return fmt.Sprintf("%s: %d tools set to %s.", c.Title, len(names), state), nil
}

// chosen returns the connector named connector and the names of its tools to set to the state: the tools named, or
// all its kept tools when none is named; or the refusal of a connector, a tool or a state that is not; or the error
// of the core.
func (m *Manager) chosen(ctx context.Context, connector string, tools []string, state string) (Connector, []string, string, error) {
	c, err := m.store.Get(ctx, connector)
	if errors.Is(err, ErrNotFound) {
		return Connector{}, nil, notConnected(connector), nil
	}
	if err != nil {
		return Connector{}, nil, "", err
	}
	if !slices.Contains([]State{Asks, Free, Off}, State(state)) {
		return Connector{}, nil, "There is no state " + state + ": a tool asks, is free or is off.", nil
	}
	kept, err := m.store.Tools(ctx, connector)
	if err != nil {
		refusal, err := vanished(err, connector)
		return Connector{}, nil, refusal, err
	}
	if len(tools) > 0 {
		for _, name := range tools {
			if !slices.ContainsFunc(kept, func(t Tool) bool { return t.Name == name }) {
				return Connector{}, nil, c.Title + " has no tool " + name + ".", nil
			}
		}
		return c, tools, "", nil
	}
	names := make([]string, 0, len(kept))
	for _, t := range kept {
		names = append(names, t.Name)
	}
	return c, names, "", nil
}

// vanished returns the answer about the connector name when err is the store's ErrNotFound, a connector removed
// while an action ran; otherwise err.
func vanished(err error, name string) (string, error) {
	if errors.Is(err, ErrNotFound) {
		return notConnected(name), nil
	}
	return "", err
}

// notConnected returns the answer about the connector name that is not kept.
func notConnected(name string) string {
	return "No MCP server is connected as " + name + "."
}

// Refresh reads the tools of the connector again: the store keeps the state of an unchanged tool, and a new or
// changed one asks.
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
		return vanished(err, connector)
	}
	after, left, err := m.read(ctx, c)
	if err != nil {
		return c.Title + " did not answer: " + told(err), nil
	}
	added, changed, gone := compare(before, after)
	if err := m.store.SetTools(ctx, connector, after); err != nil {
		return vanished(err, connector)
	}
	text := fmt.Sprintf("%s: new %s; changed %s; gone %s.", c.Title, names(added), names(changed), names(gone))
	if len(left) > 0 {
		text += "\n" + leftOutLine(left)
	}
	return text, nil
}

// compare returns the names of the tools of after that before has not, of those whose description or schema
// changed, and of the tools of before that after has not and that are removed: a tool turned off stays kept.
func compare(before, after []Tool) (added, changed, gone []string) {
	for _, t := range after {
		j := slices.IndexFunc(before, func(b Tool) bool { return b.Name == t.Name })
		switch {
		case j < 0:
			added = append(added, t.Name)
		case before[j].Description != t.Description || !bytes.Equal(before[j].InputSchema, t.InputSchema):
			changed = append(changed, t.Name)
		}
	}
	for _, b := range before {
		if b.State != Off && !slices.ContainsFunc(after, func(t Tool) bool { return t.Name == b.Name }) {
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

// Remove ends the sign-in under way of the connector, then deletes the connector, its tools, its secret and its
// sign-in.
func (m *Manager) Remove(ctx context.Context, connector string) (string, error) {
	c, err := m.store.Get(ctx, connector)
	if errors.Is(err, ErrNotFound) {
		return notConnected(connector), nil
	}
	if err != nil {
		return "", err
	}
	m.signIns.stop(connector)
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
