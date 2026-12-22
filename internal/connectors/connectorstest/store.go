package connectorstest

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"strconv"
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
	// given counts the identities given.
	given int
}

var (
	_ connectors.Store     = (*Store)(nil)
	_ connectors.ToolStore = (*Store)(nil)
)

// New returns an empty store in memory.
func New() *Store {
	return &Store{entries: map[string]*entry{}}
}

// kept returns the entry of the connector of the identity of c, or connectors.ErrNotFound. The caller holds the lock.
func (s *Store) kept(c connectors.Connector) (*entry, error) {
	if e, ok := s.entries[c.Name]; ok && e.connector.ID == c.ID {
		return e, nil
	}
	return nil, connectors.ErrNotFound
}

// read returns the connector of e, which shares nothing with it.
func read(e *entry) connectors.Connector {
	c := e.connector
	c.Headers = slices.Clone(c.Headers)
	return c
}

// Add keeps the connector, not connected and with no sign-in under way, under a new identity, unless one of its name
// is kept, and returns the connector kept under the name.
func (s *Store) Add(_ context.Context, c connectors.Connector) (connectors.Connector, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.entries[c.Name]; ok {
		return read(e), nil
	}
	s.given++
	c.ID, c.Headers, c.Connected, c.SignIn = "connector-"+strconv.Itoa(s.given), slices.Clone(c.Headers), false, ""
	s.entries[c.Name] = &entry{connector: c}
	return read(s.entries[c.Name]), nil
}

// Get returns the connector name.
func (s *Store) Get(_ context.Context, name string) (connectors.Connector, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[name]
	if !ok {
		return connectors.Connector{}, connectors.ErrNotFound
	}
	return read(e), nil
}

// List returns every connector, by name, each with its tools.
func (s *Store) List(context.Context) ([]connectors.Listed, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]connectors.Listed, 0, len(s.entries))
	for _, name := range slices.Sorted(maps.Keys(s.entries)) {
		e := s.entries[name]
		out = append(out, connectors.Listed{Connector: read(e), Tools: cloneTools(e.tools)})
	}
	return out, nil
}

// Remove deletes the connector c with its tools.
func (s *Store) Remove(_ context.Context, c connectors.Connector) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.kept(c); err == nil {
		delete(s.entries, c.Name)
	}
	return nil
}

// ReplaceTools gives replace the tools of the connector c and keeps those it returns, marks it connected and ends
// its sign-in, all under the lock of the store.
func (s *Store) ReplaceTools(_ context.Context, c connectors.Connector, replace func(present []connectors.Tool) []connectors.Tool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.kept(c)
	if err != nil {
		return err
	}
	e.tools = cloneTools(replace(cloneTools(e.tools)))
	slices.SortFunc(e.tools, func(a, b connectors.Tool) int { return a.Position - b.Position })
	e.connector.Connected, e.connector.SignIn = true, ""
	return nil
}

// Tools returns the tools of the connector c, by position.
func (s *Store) Tools(_ context.Context, c connectors.Connector) ([]connectors.Tool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.kept(c)
	if err != nil {
		return nil, err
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

// SetState sets the state of the kept tools of the connector c that tools names.
func (s *Store) SetState(_ context.Context, c connectors.Connector, tools []string, st connectors.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.kept(c)
	if err != nil {
		return err
	}
	for i := range e.tools {
		if slices.Contains(tools, e.tools[i].Name) {
			e.tools[i].State = st
		}
	}
	return nil
}

// SetSignIn keeps link as the link of the sign-in under way to the connector c, unless it holds one, or that
// there is none, and returns the link it then holds.
func (s *Store) SetSignIn(_ context.Context, c connectors.Connector, link string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.kept(c)
	if err != nil {
		return "", err
	}
	if link == "" || e.connector.SignIn == "" {
		e.connector.SignIn = link
	}
	return e.connector.SignIn, nil
}
