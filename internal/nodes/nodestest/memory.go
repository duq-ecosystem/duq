// Package nodestest holds the in-memory nodes and the contract of the port nodes, for tests.
package nodestest

import (
	"context"
	"sync"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/ui"
)

// Memory is nodes in memory.
type Memory struct {
	mu sync.Mutex
	// connected holds every connected node by its name.
	connected map[nodes.Name]*connected
	// asked holds the request identifiers every name was asked with, in order.
	asked                map[nodes.Name][]string
	browserTabsCalls     map[nodes.Name][]ui.TabsRequest
	browserSnapshotCalls map[nodes.Name][]ui.BrowserSnapshotRequest
	browserActCalls      map[nodes.Name][]ui.ActRequest
	screenWindowsCalls   map[nodes.Name][]ui.WindowsRequest
	screenSnapshotCalls  map[nodes.Name][]ui.ScreenSnapshotRequest
	screenActCalls       map[nodes.Name][]ui.ActRequest
}

// connected is a connected node: what it answers, and gone, closed when it is taken away.
type connected struct {
	peer Peer
	gone chan struct{}
}

var _ nodes.Nodes = (*Memory)(nil)

// New returns nodes with no node connected.
func New() *Memory {
	return &Memory{
		connected:            map[nodes.Name]*connected{},
		asked:                map[nodes.Name][]string{},
		browserTabsCalls:     map[nodes.Name][]ui.TabsRequest{},
		browserSnapshotCalls: map[nodes.Name][]ui.BrowserSnapshotRequest{},
		browserActCalls:      map[nodes.Name][]ui.ActRequest{},
		screenWindowsCalls:   map[nodes.Name][]ui.WindowsRequest{},
		screenSnapshotCalls:  map[nodes.Name][]ui.ScreenSnapshotRequest{},
		screenActCalls:       map[nodes.Name][]ui.ActRequest{},
	}
}

// Connect connects the node name, which answers as peer, and returns leave, which takes it away.
func (m *Memory) Connect(name nodes.Name, peer Peer) (leave func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	node := &connected{peer: peer, gone: make(chan struct{})}
	m.connected[name] = node
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.connected, name)
		close(node.gone)
	}
}

// Asked returns the request identifiers name was asked with, for its version and its switches, in order.
func (m *Memory) Asked(name nodes.Name) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.asked[name]...)
}

// Version returns the version of the node name as ask answers.
func (m *Memory) Version(ctx context.Context, name nodes.Name, requestID string) (string, error) {
	node, err := m.ask(ctx, name, requestID)
	return node.Version, err
}

// ask records requestID for name and returns its node: the error of ctx when it has ended, nodes.ErrNotConnected for
// a name without a node, the node's cause as a nodes.RemoteError, and for a node that waits, a disconnect when it is
// taken away or the error of ctx when ctx ends first.
func (m *Memory) ask(ctx context.Context, name nodes.Name, requestID string) (Peer, error) {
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
			return Peer{}, nodes.ErrDisconnected
		case <-ctx.Done():
			return Peer{}, ctx.Err()
		}
	}
	return node.peer, nil
}
