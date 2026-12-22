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
	// connected holds every connected node by its name.
	connected map[string]*connected
	// asked holds the request identifiers every name was asked with, in order.
	asked map[string][]string
}

// connected is a connected node: what it answers, and gone, closed when it is taken away.
type connected struct {
	peer Peer
	gone chan struct{}
}

var _ nodes.Nodes = (*Memory)(nil)

// New returns nodes with no node connected.
func New() *Memory {
	return &Memory{connected: map[string]*connected{}, asked: map[string][]string{}}
}

// Connect connects the node name, which answers as peer, and returns leave, which takes it away.
func (m *Memory) Connect(name nodes.Name, peer Peer) (leave func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	node := &connected{peer: peer, gone: make(chan struct{})}
	m.connected[name.String()] = node
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.connected, name.String())
		close(node.gone)
	}
}

// Asked returns the request identifiers name was asked with, for its information and its switches, in order.
func (m *Memory) Asked(name string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.asked[name]...)
}

// Info returns the information of the node name as ask answers.
func (m *Memory) Info(ctx context.Context, name, requestID string) (nodes.Info, error) {
	node, err := m.ask(ctx, name, requestID)
	if err != nil {
		return nodes.Info{}, err
	}
	return nodes.Info{Name: name, Version: node.Version}, nil
}

// SwitchEngine answers as ask does.
func (m *Memory) SwitchEngine(ctx context.Context, name, requestID, _ string) error {
	_, err := m.ask(ctx, name, requestID)
	return err
}

// ask records requestID for name and returns its node: the error of ctx when it has ended, nodes.ErrNotConnected for
// a name without a node, the node's cause as a nodes.RemoteError, and for a node that waits, a disconnect when it is
// taken away or the error of ctx when ctx ends first.
func (m *Memory) ask(ctx context.Context, name, requestID string) (Peer, error) {
	if err := ctx.Err(); err != nil {
		return Peer{}, err
	}
	m.mu.Lock()
	m.asked[name] = append(m.asked[name], requestID)
	node, ok := m.connected[name]
	m.mu.Unlock()
	switch {
	case !ok:
		return Peer{}, nodes.ErrNotConnected
	case node.peer.Cause != "":
		return Peer{}, &nodes.RemoteError{Cause: node.peer.Cause}
	case node.peer.Waits:
		select {
		case <-node.gone:
			return Peer{}, &nodes.RemoteError{Cause: "node disconnected"}
		case <-ctx.Done():
			return Peer{}, ctx.Err()
		}
	}
	return node.peer, nil
}
