// Package secretstest holds the in-memory store of secrets and the contract of the port secrets, for tests.
package secretstest

import (
	"context"
	"sync"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Memory is a store of secrets in memory, of a database that keeps no connector: the secrets of connectors are kept
// by the store of connectors in memory, connectorstest.Store.
type Memory struct {
	mu     sync.Mutex
	values map[secrets.Name]string
}

var _ secrets.Store = (*Memory)(nil)

// New returns an empty store.
func New() *Memory {
	return &Memory{values: map[secrets.Name]string{}}
}

// Get returns the value of the secret name, or secrets.ErrNotFound.
func (m *Memory) Get(_ context.Context, name secrets.Name) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	value, ok := m.values[name]
	if !ok {
		return "", secrets.ErrNotFound
	}
	return value, nil
}

// Put keeps value as the secret name, unless it is a secret of a connector, none of which is kept.
func (m *Memory) Put(_ context.Context, name secrets.Name, value string) error {
	if _, ok := name.Of(); ok {
		return secrets.ErrNoConnector
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[name] = value
	return nil
}

// Delete removes the secret name.
func (m *Memory) Delete(_ context.Context, name secrets.Name) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.values, name)
	return nil
}
