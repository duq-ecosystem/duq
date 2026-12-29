package nesttest

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/ui"
)

var (
	_ nest.Browser = (*Memory)(nil)
	_ nest.Screen  = (*Memory)(nil)
)

func unavailableNestErr() error {
	return fmt.Errorf("%w: %w", ui.ErrUnavailable, &nest.RemoteError{Cause: ui.ErrUnavailable.Error()})
}

func resolveActResult(res ui.ActResult, err error) (ui.ActResult, error) {
	if err == nil {
		return res, nil
	}
	if !errors.Is(err, ui.ErrUnavailable) &&
		!errors.Is(err, context.Canceled) &&
		!errors.Is(err, context.DeadlineExceeded) &&
		res.HasPartial() {
		res.Error = err.Error()
		return res, nil
	}
	return res, err
}

func (m *Memory) askPeer(ctx context.Context, record func()) (Peer, error) {
	if err := ctx.Err(); err != nil {
		return Peer{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return Peer{}, nest.ErrNotConnected
	}
	record()
	if m.peer.Cause != "" {
		return Peer{}, &nest.RemoteError{Cause: m.peer.Cause}
	}
	return m.peer, nil
}

// BrowserTabs records req and returns the connected peer's configured tabs or error.
func (m *Memory) BrowserTabs(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
	peer, err := m.askPeer(ctx, func() {
		m.browserTabsCalls = append(m.browserTabsCalls, req)
	})
	if err != nil {
		return nil, err
	}
	if peer.BrowserUnavailable {
		return nil, unavailableNestErr()
	}
	if peer.BrowserTabsFunc != nil {
		return peer.BrowserTabsFunc(ctx, req)
	}
	return slices.Clone(peer.Tabs), nil
}

// BrowserSnapshot records req and returns the connected peer's configured browser snapshot or error.
func (m *Memory) BrowserSnapshot(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
	peer, err := m.askPeer(ctx, func() {
		m.browserSnapshotCalls = append(m.browserSnapshotCalls, req)
	})
	if err != nil {
		return ui.Snapshot{}, err
	}
	if peer.BrowserUnavailable {
		return ui.Snapshot{}, unavailableNestErr()
	}
	if peer.BrowserSnapshotFunc != nil {
		return peer.BrowserSnapshotFunc(ctx, req)
	}
	return peer.BrowserSnapshot, nil
}

// BrowserAct records req and returns the connected peer's configured browser act result or error.
func (m *Memory) BrowserAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	peer, err := m.askPeer(ctx, func() {
		m.browserActCalls = append(m.browserActCalls, req)
	})
	if err != nil {
		return ui.ActResult{}, err
	}
	if peer.BrowserUnavailable {
		return ui.ActResult{}, unavailableNestErr()
	}
	if peer.BrowserActFunc != nil {
		return resolveActResult(peer.BrowserActFunc(ctx, req))
	}
	return peer.BrowserActResult, nil
}

// ScreenWindows records req and returns the connected peer's configured desktop windows or error.
func (m *Memory) ScreenWindows(ctx context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
	peer, err := m.askPeer(ctx, func() {
		m.screenWindowsCalls = append(m.screenWindowsCalls, req)
	})
	if err != nil {
		return nil, err
	}
	if peer.ScreenUnavailable {
		return nil, unavailableNestErr()
	}
	if peer.ScreenWindowsFunc != nil {
		return peer.ScreenWindowsFunc(ctx, req)
	}
	return slices.Clone(peer.Windows), nil
}

// ScreenSnapshot records req and returns the connected peer's configured screen snapshot or error.
func (m *Memory) ScreenSnapshot(ctx context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
	peer, err := m.askPeer(ctx, func() {
		m.screenSnapshotCalls = append(m.screenSnapshotCalls, req)
	})
	if err != nil {
		return ui.Snapshot{}, err
	}
	if peer.ScreenUnavailable {
		return ui.Snapshot{}, unavailableNestErr()
	}
	if peer.ScreenSnapshotFunc != nil {
		return peer.ScreenSnapshotFunc(ctx, req)
	}
	return peer.ScreenSnapshot, nil
}

// ScreenAct records req and returns the connected peer's configured screen act result or error.
func (m *Memory) ScreenAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	peer, err := m.askPeer(ctx, func() {
		m.screenActCalls = append(m.screenActCalls, req)
	})
	if err != nil {
		return ui.ActResult{}, err
	}
	if peer.ScreenUnavailable {
		return ui.ActResult{}, unavailableNestErr()
	}
	if peer.ScreenActFunc != nil {
		return resolveActResult(peer.ScreenActFunc(ctx, req))
	}
	return peer.ScreenActResult, nil
}

// BrowserTabsCalls returns the recorded BrowserTabs requests in order.
func (m *Memory) BrowserTabsCalls() []ui.TabsRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.browserTabsCalls)
}

// BrowserSnapshotCalls returns the recorded BrowserSnapshot requests in order.
func (m *Memory) BrowserSnapshotCalls() []ui.BrowserSnapshotRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.browserSnapshotCalls)
}

// BrowserActCalls returns the recorded BrowserAct requests in order.
func (m *Memory) BrowserActCalls() []ui.ActRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.browserActCalls)
}

// ScreenWindowsCalls returns the recorded ScreenWindows requests in order.
func (m *Memory) ScreenWindowsCalls() []ui.WindowsRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.screenWindowsCalls)
}

// ScreenSnapshotCalls returns the recorded ScreenSnapshot requests in order.
func (m *Memory) ScreenSnapshotCalls() []ui.ScreenSnapshotRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.screenSnapshotCalls)
}

// ScreenActCalls returns the recorded ScreenAct requests in order.
func (m *Memory) ScreenActCalls() []ui.ActRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.screenActCalls)
}
