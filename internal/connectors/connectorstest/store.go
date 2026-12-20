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

var _ connectors.Store = (*Store)(nil)

// New returns an empty store in memory.
func New() *Store {
	return &Store{entries: map[string]*entry{}}
}

// Add keeps the connector, not connected.
func (s *Store) Add(_ context.Context, c connectors.Connector) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[c.Name]; ok {
		return connectors.ErrExists
	}
	c.Headers = slices.Clone(c.Headers)
	c.Connected = false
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

// SetTools replaces the tools of the connector name, keeping the state of an unchanged tool, and marks it connected.
func (s *Store) SetTools(_ context.Context, name string, tools []connectors.Tool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[name]
	if !ok {
		return connectors.ErrNotFound
	}
	kept := cloneTools(tools)
	for i, t := range kept {
		j := slices.IndexFunc(e.tools, func(present connectors.Tool) bool { return present.Name == t.Name })
		if j >= 0 && (e.tools[j].State == connectors.Off ||
			e.tools[j].Description == t.Description && bytes.Equal(e.tools[j].InputSchema, t.InputSchema)) {
			kept[i].State = e.tools[j].State
		}
	}
	slices.SortFunc(kept, func(a, b connectors.Tool) int { return a.Position - b.Position })
	for _, present := range e.tools {
		if present.State == connectors.Off && !slices.ContainsFunc(kept, func(t connectors.Tool) bool { return t.Name == present.Name }) {
			present.Position = len(kept)
			kept = append(kept, present)
		}
	}
	e.tools = kept
	e.connector.Connected = true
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

// SetState sets the state of the tools of the connector named, by their names.
func (s *Store) SetState(_ context.Context, connector string, tools []string, st connectors.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[connector]
	if !ok {
		return connectors.ErrNotFound
	}
	set := 0
	for i, tool := range e.tools {
		if slices.Contains(tools, tool.Name) {
			e.tools[i].State = st
			set++
		}
	}
	if set == 0 {
		return connectors.ErrNotFound
	}
	return nil
}
