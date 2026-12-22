package connectorstest

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// entry is a kept connector with its tools.
type entry struct {
	connector connectors.Connector
	tools     []connectors.Tool
}

// Store is the store of connectors in memory.
type Store struct {
	mu      sync.Mutex
	entries map[string]*entry
}

var (
	_ connectors.Store     = (*Store)(nil)
	_ connectors.ToolStore = (*Store)(nil)
)

// New returns an empty store in memory.
func New() *Store {
	return &Store{entries: map[string]*entry{}}
}

// Add keeps the connector, not connected and with no sign-in under way, unless one of its name is kept.
func (s *Store) Add(_ context.Context, c connectors.Connector) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[c.Name]; ok {
		return nil
	}
	c.Headers = slices.Clone(c.Headers)
	c.Connected, c.SignIn = false, ""
	s.entries[c.Name] = &entry{connector: c}
	return nil
}

// Get returns the connector name.
func (s *Store) Get(_ context.Context, name string) (connectors.Connector, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[name]
	if !ok {
		return connectors.Connector{}, connectors.ErrNotFound
	}
	c := e.connector
	c.Headers = slices.Clone(c.Headers)
	return c, nil
}

// List returns every connector, by name.
func (s *Store) List(context.Context) ([]connectors.Connector, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]connectors.Connector, 0, len(s.entries))
	for _, name := range slices.Sorted(maps.Keys(s.entries)) {
		c := s.entries[name].connector
		c.Headers = slices.Clone(c.Headers)
		out = append(out, c)
	}
	return out, nil
}

// Remove deletes the connector name with its tools.
func (s *Store) Remove(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[name]; !ok {
		return connectors.ErrNotFound
	}
	delete(s.entries, name)
	return nil
}

// ReplaceTools gives replace the tools of the connector name and keeps those it returns, marks it connected and ends
// its sign-in, all under the lock of the store.
func (s *Store) ReplaceTools(_ context.Context, name string, replace func(present []connectors.Tool) []connectors.Tool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[name]
	if !ok {
		return connectors.ErrNotFound
	}
	e.tools = cloneTools(replace(cloneTools(e.tools)))
	slices.SortFunc(e.tools, func(a, b connectors.Tool) int { return a.Position - b.Position })
	e.connector.Connected, e.connector.SignIn = true, ""
	return nil
}

// Tools returns the tools of the connector name, by position.
func (s *Store) Tools(_ context.Context, name string) ([]connectors.Tool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[name]
	if !ok {
		return nil, connectors.ErrNotFound
	}
	return cloneTools(e.tools), nil
}

// cloneTools returns a copy of tools that shares nothing with them.
func cloneTools(tools []connectors.Tool) []connectors.Tool {
	out := make([]connectors.Tool, len(tools))
	for i, tool := range tools {
		out[i] = tool
		out[i].InputSchema = bytes.Clone(tool.InputSchema)
	}
	return out
}

// SetState sets the state of the kept tools of the connector name that tools names.
func (s *Store) SetState(_ context.Context, name string, tools []string, st connectors.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[name]
	if !ok {
		return connectors.ErrNotFound
	}
	for i := range e.tools {
		if slices.Contains(tools, e.tools[i].Name) {
			e.tools[i].State = st
		}
	}
	return nil
}

// SetSignIn keeps link as the link of the sign-in under way to the connector name, unless it holds one, or that
// there is none, and returns the link it then holds.
func (s *Store) SetSignIn(_ context.Context, name, link string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[name]
	if !ok {
		return "", connectors.ErrNotFound
	}
	if link == "" || e.connector.SignIn == "" {
		e.connector.SignIn = link
	}
	return e.connector.SignIn, nil
}
