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
}

// NewManager returns the manager of the connectors in store, reached by client, found in the shipped list and in
// the registry, with their keys in the store of secrets.
func NewManager(store Store, client *mcp.Client, reg *registry.Client, keys secrets.Store) (*Manager, error) {
	featured, err := loadFeatured()
	if err != nil {
		return nil, err
	}
	return &Manager{store: store, client: client, registry: reg, secrets: keys, featured: featured}, nil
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

// needsKey reports whether one of the headers is required and secret.
func needsKey(headers []registry.Header) bool {
	return slices.ContainsFunc(headers, func(h registry.Header) bool { return h.Required && h.Secret })
}

// Connect connects the server: an https address, a name of the shipped list, or a name of the registry.
func (m *Manager) Connect(ctx context.Context, server string) (string, error) {
	c, err := m.resolve(ctx, server)
	if err != nil {
		return server + " did not connect: " + err.Error(), nil
	}
	err = m.store.Add(ctx, c)
	switch {
	case errors.Is(err, ErrExists):
		return c.Title + " is already connected.", nil
	case err != nil:
		return "", err
	}
	return m.finish(ctx, c)
}

// resolve returns the connector of the server: an https address, a name of the shipped list, or a name of the
// registry.
func (m *Manager) resolve(ctx context.Context, server string) (Connector, error) {
	if strings.HasPrefix(server, "https://") {
		u, err := url.Parse(server)
		if err != nil {
			return Connector{}, err
		}
		return Connector{Name: hostName(u.Host), Title: u.Host, URL: server, Transport: streamableHTTP}, nil
	}
	if i := slices.IndexFunc(m.featured, func(f Featured) bool { return f.Name == server }); i >= 0 {
		f := m.featured[i]
		return Connector{Name: f.Name, Title: f.Title, URL: f.URL, Transport: f.Transport}, nil
	}
	e, err := m.registry.Get(ctx, server)
	if err != nil {
		return Connector{}, err
	}
	headers := make([]Header, 0, len(e.Headers))
	for _, h := range e.Headers {
		headers = append(headers, Header(h))
	}
	return Connector{
		Name: entryName(e.Name), Title: title(e), URL: e.URL, Transport: e.Transport, Headers: headers,
	}, nil
}

// finish asks for the key of the first header of the kept connector c that waits for one, or reads the tools of c
// with its kept keys and keeps them, each asking the owner.
func (m *Manager) finish(ctx context.Context, c Connector) (string, error) {
	keys, err := m.keys(ctx, c.Name)
	if err != nil {
		return "", err
	}
	if h, ok := waiting(c, keys); ok {
		return fmt.Sprintf("%s needs a key: %s. The owner sends: /key %s <key>",
			c.Title, strings.TrimSuffix(h.Description, "."), c.Name), nil
	}
	definitions, err := m.client.Tools(ctx, mcp.Server{URL: c.URL, Transport: c.Transport, Headers: keys})
	if errors.Is(err, mcp.ErrUnauthorized) {
		return c.Title + " asks for a sign-in Duq cannot do yet.", m.drop(ctx, c.Name)
	}
	if err != nil {
		return c.Title + " did not connect: " + err.Error(), m.drop(ctx, c.Name)
	}
	var kept []Tool
	var lines, left []string
	names := map[string]bool{}
	for _, d := range definitions {
		model := toolName(c.Name, d.Name)
		if len(model) > toolNameLength || names[model] {
			left = append(left, d.Name)
			continue
		}
		names[model] = true
		kept = append(kept, Tool{
			Position: len(kept), Name: d.Name, Description: d.Description, InputSchema: d.InputSchema, State: Asks,
		})
		first, _, _ := strings.Cut(d.Description, "\n")
		lines = append(lines, d.Name+": "+first)
	}
	if err := m.store.SetTools(ctx, c.Name, kept); err != nil {
		return "", err
	}
	text := []string{c.Title + " is connected as " + c.Name + "."}
	text = append(text, lines...)
	if len(left) > 0 {
		text = append(text, "Left out: "+strings.Join(left, ", "))
	}
	text = append(text, "Every tool asks the owner before it runs.")
	return strings.Join(text, "\n"), nil
}

// keys returns the kept values of the secret headers of the connector name, by the header's name.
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

// secretName returns the name of the secret of the connector name in the store of secrets.
func secretName(name string) string {
	return "connector/" + name
}

// waiting returns the first header of c that is required and secret and has no kept value in keys, and whether
// there is one.
func waiting(c Connector, keys map[string]string) (Header, bool) {
	for _, h := range c.Headers {
		if _, kept := keys[h.Name]; h.Required && h.Secret && !kept {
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
	filled, ok := fill(h.Value, key)
	if !ok {
		return c.Title + " declares the header " + h.Name + " with no place for the key.", nil
	}
	keys[h.Name] = filled
	value, err := json.Marshal(keys)
	if err != nil {
		return "", err
	}
	if err := m.secrets.Put(ctx, secretName(name), string(value)); err != nil {
		return "", err
	}
	return m.finish(ctx, c)
}

// fill returns the declared value of a header with its placeholder replaced by key, or key when nothing is declared,
// and whether the declared value has a placeholder.
func fill(declared, key string) (string, bool) {
	if declared == "" {
		return key, true
	}
	at := placeholder.FindStringIndex(declared)
	if at == nil {
		return "", false
	}
	return declared[:at[0]] + key + declared[at[1]:], true
}

// drop deletes the connector name, its tools and its secret.
func (m *Manager) drop(ctx context.Context, name string) error {
	if err := m.store.Remove(ctx, name); err != nil {
		return err
	}
	return m.secrets.Delete(ctx, secretName(name))
}
