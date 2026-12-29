package nodestest

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/ui"
)

var (
	_ nodes.Browser = (*Memory)(nil)
	_ nodes.Screen  = (*Memory)(nil)
)

func unavailableNodeErr() error {
	return fmt.Errorf("%w: %w", ui.ErrUnavailable, &nodes.RemoteError{Cause: ui.ErrUnavailable.Error()})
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

func recordNodeCall[T any](m *Memory, calls map[nodes.Name][]T, name nodes.Name, req T) {
	m.mu.Lock()
	defer m.mu.Unlock()
	calls[name] = append(calls[name], req)
}

func cloneNodeCalls[T any](m *Memory, calls map[nodes.Name][]T, name nodes.Name) []T {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(calls[name])
}

// BrowserTabs records req and returns the connected node's configured tabs or error.
func (m *Memory) BrowserTabs(ctx context.Context, name nodes.Name, req ui.TabsRequest) ([]ui.Tab, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	recordNodeCall(m, m.browserTabsCalls, name, req)
	peer, err := m.ask(ctx, name, req.RequestID)
	if err != nil {
		return nil, err
	}
	if peer.BrowserUnavailable {
		return nil, unavailableNodeErr()
	}
	if peer.BrowserTabsFunc != nil {
		return peer.BrowserTabsFunc(ctx, req)
	}
	return slices.Clone(peer.Tabs), nil
}

// BrowserSnapshot records req and returns the connected node's configured browser snapshot or error.
func (m *Memory) BrowserSnapshot(ctx context.Context, name nodes.Name, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return ui.Snapshot{}, err
	}
	recordNodeCall(m, m.browserSnapshotCalls, name, req)
	peer, err := m.ask(ctx, name, req.RequestID)
	if err != nil {
		return ui.Snapshot{}, err
	}
	if peer.BrowserUnavailable {
		return ui.Snapshot{}, unavailableNodeErr()
	}
	if peer.BrowserSnapshotFunc != nil {
		return peer.BrowserSnapshotFunc(ctx, req)
	}
	return peer.BrowserSnapshot, nil
}

// BrowserAct records req and returns the connected node's configured browser act result or error.
func (m *Memory) BrowserAct(ctx context.Context, name nodes.Name, req ui.ActRequest) (ui.ActResult, error) {
	if err := ctx.Err(); err != nil {
		return ui.ActResult{}, err
	}
	recordNodeCall(m, m.browserActCalls, name, req)
	peer, err := m.ask(ctx, name, req.RequestID)
	if err != nil {
		return ui.ActResult{}, err
	}
	if peer.BrowserUnavailable {
		return ui.ActResult{}, unavailableNodeErr()
	}
	if peer.BrowserActFunc != nil {
		return resolveActResult(peer.BrowserActFunc(ctx, req))
	}
	return peer.BrowserActResult, nil
}

// ScreenWindows records req and returns the connected node's configured desktop windows or error.
func (m *Memory) ScreenWindows(ctx context.Context, name nodes.Name, req ui.WindowsRequest) ([]ui.Window, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	recordNodeCall(m, m.screenWindowsCalls, name, req)
	peer, err := m.ask(ctx, name, req.RequestID)
	if err != nil {
		return nil, err
	}
	if peer.ScreenUnavailable {
		return nil, unavailableNodeErr()
	}
	if peer.ScreenWindowsFunc != nil {
		return peer.ScreenWindowsFunc(ctx, req)
	}
	return slices.Clone(peer.Windows), nil
}

// ScreenSnapshot records req and returns the connected node's configured screen snapshot or error.
func (m *Memory) ScreenSnapshot(ctx context.Context, name nodes.Name, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return ui.Snapshot{}, err
	}
	recordNodeCall(m, m.screenSnapshotCalls, name, req)
	peer, err := m.ask(ctx, name, req.RequestID)
	if err != nil {
		return ui.Snapshot{}, err
	}
	if peer.ScreenUnavailable {
		return ui.Snapshot{}, unavailableNodeErr()
	}
	if peer.ScreenSnapshotFunc != nil {
		return peer.ScreenSnapshotFunc(ctx, req)
	}
	return peer.ScreenSnapshot, nil
}

// ScreenAct records req and returns the connected node's configured screen act result or error.
func (m *Memory) ScreenAct(ctx context.Context, name nodes.Name, req ui.ActRequest) (ui.ActResult, error) {
	if err := ctx.Err(); err != nil {
		return ui.ActResult{}, err
	}
	recordNodeCall(m, m.screenActCalls, name, req)
	peer, err := m.ask(ctx, name, req.RequestID)
	if err != nil {
		return ui.ActResult{}, err
	}
	if peer.ScreenUnavailable {
		return ui.ActResult{}, unavailableNodeErr()
	}
	if peer.ScreenActFunc != nil {
		return resolveActResult(peer.ScreenActFunc(ctx, req))
	}
	return peer.ScreenActResult, nil
}

// BrowserTabsCalls returns the recorded BrowserTabs requests for name in order.
func (m *Memory) BrowserTabsCalls(name nodes.Name) []ui.TabsRequest {
	return cloneNodeCalls(m, m.browserTabsCalls, name)
}

// BrowserSnapshotCalls returns the recorded BrowserSnapshot requests for name in order.
func (m *Memory) BrowserSnapshotCalls(name nodes.Name) []ui.BrowserSnapshotRequest {
	return cloneNodeCalls(m, m.browserSnapshotCalls, name)
}

// BrowserActCalls returns the recorded BrowserAct requests for name in order.
func (m *Memory) BrowserActCalls(name nodes.Name) []ui.ActRequest {
	return cloneNodeCalls(m, m.browserActCalls, name)
}

// ScreenWindowsCalls returns the recorded ScreenWindows requests for name in order.
func (m *Memory) ScreenWindowsCalls(name nodes.Name) []ui.WindowsRequest {
	return cloneNodeCalls(m, m.screenWindowsCalls, name)
}

// ScreenSnapshotCalls returns the recorded ScreenSnapshot requests for name in order.
func (m *Memory) ScreenSnapshotCalls(name nodes.Name) []ui.ScreenSnapshotRequest {
	return cloneNodeCalls(m, m.screenSnapshotCalls, name)
}

// ScreenActCalls returns the recorded ScreenAct requests for name in order.
func (m *Memory) ScreenActCalls(name nodes.Name) []ui.ActRequest {
	return cloneNodeCalls(m, m.screenActCalls, name)
}
