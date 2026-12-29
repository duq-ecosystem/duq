// Package nesttest holds the contract of the port nest and its in-memory double.
package nesttest

import (
	"context"
	"sync"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/ui"
)

// Peer is the nest in memory behind Connect.
type Peer struct {
	Version    string
	Cause      string
	ExecResult nest.ExecResult

	Tabs                []ui.Tab
	BrowserSnapshot     ui.Snapshot
	BrowserActResult    ui.ActResult
	BrowserUnavailable  bool
	BrowserTabsFunc     func(context.Context, ui.TabsRequest) ([]ui.Tab, error)
	BrowserSnapshotFunc func(context.Context, ui.BrowserSnapshotRequest) (ui.Snapshot, error)
	BrowserActFunc      func(context.Context, ui.ActRequest) (ui.ActResult, error)
	Windows             []ui.Window
	ScreenSnapshot      ui.Snapshot
	ScreenActResult     ui.ActResult
	ScreenUnavailable   bool
	ScreenWindowsFunc   func(context.Context, ui.WindowsRequest) ([]ui.Window, error)
	ScreenSnapshotFunc  func(context.Context, ui.ScreenSnapshotRequest) (ui.Snapshot, error)
	ScreenActFunc       func(context.Context, ui.ActRequest) (ui.ActResult, error)
}

// Memory is an in-memory implementation of nest.Nest for tests.
type Memory struct {
	mu                   sync.Mutex
	connected            bool
	peer                 Peer
	asked                []string
	switched             [][2]string
	executed             []nest.ExecRequest
	browserTabsCalls     []ui.TabsRequest
	browserSnapshotCalls []ui.BrowserSnapshotRequest
	browserActCalls      []ui.ActRequest
	screenWindowsCalls   []ui.WindowsRequest
	screenSnapshotCalls  []ui.ScreenSnapshotRequest
	screenActCalls       []ui.ActRequest
}

// New returns an empty, disconnected Memory nest.
func New() *Memory { return &Memory{} }

// Connect attaches peer to m.
func (m *Memory) Connect(peer Peer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connected = true
	m.peer = peer
}

// Disconnect detaches the peer from m.
func (m *Memory) Disconnect() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connected = false
	m.peer = Peer{}
}

// Version returns the connected peer's Version or error.
func (m *Memory) Version(ctx context.Context, requestID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !m.connected {
		return "", nest.ErrNotConnected
	}
	m.asked = append(m.asked, requestID)
	if m.peer.Cause != "" {
		return "", &nest.RemoteError{Cause: m.peer.Cause}
	}
	return m.peer.Version, nil
}

// SwitchEngine records a switch request on m.
func (m *Memory) SwitchEngine(ctx context.Context, requestID, engine string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if !m.connected {
		return nest.ErrNotConnected
	}
	m.switched = append(m.switched, [2]string{requestID, engine})
	if m.peer.Cause != "" {
		return &nest.RemoteError{Cause: m.peer.Cause}
	}
	return nil
}

// ExecCommand records an exec request on m and returns the connected peer's ExecResult or error.
func (m *Memory) ExecCommand(ctx context.Context, req nest.ExecRequest) (nest.ExecResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nest.ExecResult{}, err
	}
	if !m.connected {
		return nest.ExecResult{}, nest.ErrNotConnected
	}
	m.executed = append(m.executed, req)
	if m.peer.Cause != "" {
		return nest.ExecResult{}, &nest.RemoteError{Cause: m.peer.Cause}
	}
	return m.peer.ExecResult, nil
}

// Asked returns the request IDs passed to Version.
func (m *Memory) Asked() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.asked...)
}

// Switched returns the [requestID, engine] pairs passed to SwitchEngine.
func (m *Memory) Switched() [][2]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([][2]string(nil), m.switched...)
}

// Executed returns the requests passed to ExecCommand.
func (m *Memory) Executed() []nest.ExecRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]nest.ExecRequest(nil), m.executed...)
}
