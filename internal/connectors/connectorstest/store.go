package connectorstest

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// entry is a kept connector with the decisions about its tools.
type entry struct {
	connector connectors.Connector
	states    map[string]connectors.State
}

// Store is the store of connectors in memory, and the database of the secrets it offers by Secrets.
type Store struct {
	mu      sync.Mutex
	entries map[string]*entry
	// given counts the identities given.
	given int
	// secrets holds the secrets of the database: those of the kept connectors, and those of no connector.
	secrets map[secrets.Name]string
}

var _ Stores = (*Store)(nil)

// New returns an empty store in memory.
func New() *Store {
	return &Store{entries: map[string]*entry{}, secrets: map[secrets.Name]string{}}
}

// Secrets returns the store of secrets of the database of s: a secret of a connector is held only while s keeps the
// connector.
func (s *Store) Secrets() secrets.Store {
	return vault{s}
}

// vault is the secrets of the database of a store of connectors.
type vault struct{ of *Store }

// identified reports whether s keeps a connector of the identity id. The caller holds the lock.
func (s *Store) identified(id string) bool {
	for _, e := range s.entries {
		if e.connector.ID == id {
			return true
		}
	}
	return false
}

func (k vault) Get(_ context.Context, name secrets.Name) (string, error) {
	k.of.mu.Lock()
	defer k.of.mu.Unlock()
	value, ok := k.of.secrets[name]
	if !ok {
		return "", secrets.ErrNotFound
	}
	return value, nil
}

func (k vault) Put(_ context.Context, name secrets.Name, value string) error {
	k.of.mu.Lock()
	defer k.of.mu.Unlock()
	if id, ok := name.Of(); ok && !k.of.identified(id) {
		return secrets.ErrNoConnector
	}
	k.of.secrets[name] = value
	return nil
}

func (k vault) Delete(_ context.Context, name secrets.Name) error {
	k.of.mu.Lock()
	defer k.of.mu.Unlock()
	delete(k.of.secrets, name)
	return nil
}

// kept returns the entry of the connector of the identity of c, or connectors.ErrNotFound. The caller holds the lock.
func (s *Store) kept(c connectors.Connector) (*entry, error) {
	for _, e := range s.entries {
		if e.connector.ID == c.ID {
			return e, nil
		}
	}
	return nil, connectors.ErrNotFound
}

// read returns the connector of e, which shares nothing with it.
func read(e *entry) connectors.Connector {
	c := e.connector
	c.Headers = slices.Clone(c.Headers)
	c.OAuth = c.OAuth.Clone()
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
	c.ID, c.Headers, c.OAuth, c.Connected, c.SignIn = "connector-"+strconv.Itoa(s.given), slices.Clone(c.Headers), c.OAuth.Clone(), false, ""
	s.entries[c.Name] = &entry{connector: c, states: map[string]connectors.State{}}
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

// List returns every connector, by name, each with its decisions.
func (s *Store) List(context.Context) ([]connectors.Listed, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]connectors.Listed, 0, len(s.entries))
	for _, name := range slices.Sorted(maps.Keys(s.entries)) {
		e := s.entries[name]
		out = append(out, connectors.Listed{Connector: read(e), States: maps.Clone(e.states)})
	}
	return out, nil
}

// Remove deletes the connector c with its decisions and its secrets.
func (s *Store) Remove(_ context.Context, c connectors.Connector) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, err := s.kept(c); err == nil {
		delete(s.entries, e.connector.Name)
		maps.DeleteFunc(s.secrets, func(name secrets.Name, _ string) bool {
			id, ok := name.Of()
			return ok && id == c.ID
		})
	}
	return nil
}

// SetAddress keeps the address of the connector c and its transport.
func (s *Store) SetAddress(_ context.Context, c connectors.Connector, address, transport string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.kept(c)
	if err != nil {
		return err
	}
	e.connector.URL, e.connector.Transport = address, transport
	return nil
}

// SetName keeps the name and the title of the connector c.
func (s *Store) SetName(_ context.Context, c connectors.Connector, name, title string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.kept(c)
	if err != nil {
		return err
	}
	if other, taken := s.entries[name]; taken && other != e {
		return errors.New("the name " + name + " is taken")
	}
	delete(s.entries, e.connector.Name)
	e.connector.Name, e.connector.Title = name, title
	s.entries[name] = e
	return nil
}

// SetConnected marks the connector c connected and ends its sign-in.
func (s *Store) SetConnected(_ context.Context, c connectors.Connector) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.kept(c)
	if err != nil {
		return err
	}
	e.connector.Connected, e.connector.SignIn = true, ""
	return nil
}

// SetState keeps st as the decision about every tool of the connector c that tools names.
func (s *Store) SetState(_ context.Context, c connectors.Connector, tools []string, st connectors.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.kept(c)
	if err != nil {
		return err
	}
	for _, name := range tools {
		e.states[name] = st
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
