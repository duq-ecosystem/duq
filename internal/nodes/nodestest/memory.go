// Package nodestest holds the in-memory nodes and the contract of the port nodes, for tests.
package nodestest

import (
	"context"
	"sync"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

// Memory is nodes in memory.
type Memory struct {
	mu sync.Mutex
	// versions holds the version of every connected node by its name.
	versions map[string]string
	// causes holds the error every connected node that fails answers with, by its name.
	causes map[string]string
	// asked holds the request identifiers every name was asked with, in order.
	asked map[string][]string
	// switched holds the engines every name was asked to switch to, in order.
	switched map[string][]string
}

var _ nodes.Nodes = (*Memory)(nil)

// New returns nodes with no node connected.
func New() *Memory {
	return &Memory{
		versions: map[string]string{}, causes: map[string]string{}, asked: map[string][]string{},
		switched: map[string][]string{},
	}
}

// Hold connects the node name, which answers with version.
func (m *Memory) Hold(name, version string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.versions[name] = version
}

// Fail connects the node name, which answers with the error cause.
func (m *Memory) Fail(name, cause string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.causes[name] = cause
}

// Asked returns the request identifiers name was asked with, for its information and its switches, in order.
func (m *Memory) Asked(name string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.asked[name]...)
}

// Info returns the information of a held node, the error of a failing one, and nodes.ErrNotConnected for any other
// name; with ctx ended it returns the error of ctx.
func (m *Memory) Info(ctx context.Context, name, requestID string) (nodes.Info, error) {
	if err := ctx.Err(); err != nil {
		return nodes.Info{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked[name] = append(m.asked[name], requestID)
	if cause, ok := m.causes[name]; ok {
		return nodes.Info{}, &nodes.RemoteError{Cause: cause}
	}
	version, ok := m.versions[name]
	if !ok {
		return nodes.Info{}, nodes.ErrNotConnected
	}
	return nodes.Info{Name: name, Version: version}, nil
}

// Switched returns the engines name was asked to switch to, in order.
func (m *Memory) Switched(name string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.switched[name]...)
}

// SwitchEngine returns nil for a held node, the error of a failing one, and nodes.ErrNotConnected for any other name;
// with ctx ended it returns the error of ctx.
func (m *Memory) SwitchEngine(ctx context.Context, name, requestID, engine string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked[name] = append(m.asked[name], requestID)
	m.switched[name] = append(m.switched[name], engine)
	if cause, ok := m.causes[name]; ok {
		return &nodes.RemoteError{Cause: cause}
	}
	if _, ok := m.versions[name]; !ok {
		return nodes.ErrNotConnected
	}
	return nil
}
