package link

import (
	"context"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/ui"
	"github.com/duq-ecosystem/duq/internal/ui/wire"
)

var _ nodes.Screen = (*Link)(nil)

// ScreenWindows lists open desktop windows on the connected node name, optionally focusing a window first.
func (l *Link) ScreenWindows(ctx context.Context, name nodes.Name, req ui.WindowsRequest) ([]ui.Window, error) {
	client, err := l.client(ctx, name)
	if err != nil {
		return nil, err
	}
	resp, err := client.ScreenWindows(ctx, wire.ToProtoScreenWindowsRequest(req))
	if err != nil {
		return nil, uiAnswered(ctx, "screen", err)
	}
	return wire.FromProtoWindows(resp.GetWindows()), nil
}

// ScreenSnapshot captures the OS accessibility tree and optional JPEG frame on the connected node name.
func (l *Link) ScreenSnapshot(ctx context.Context, name nodes.Name, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
	client, err := l.client(ctx, name)
	if err != nil {
		return ui.Snapshot{}, err
	}
	resp, err := client.ScreenSnapshot(ctx, wire.ToProtoScreenSnapshotRequest(req))
	if err != nil {
		return ui.Snapshot{}, uiAnswered(ctx, "screen", err)
	}
	return wire.FromProtoSnapshot(resp), nil
}

// ScreenAct runs a batch of desktop GUI actions on the connected node name and returns the post-action snapshot.
func (l *Link) ScreenAct(ctx context.Context, name nodes.Name, req ui.ActRequest) (ui.ActResult, error) {
	client, err := l.client(ctx, name)
	if err != nil {
		return ui.ActResult{}, err
	}
	resp, err := client.ScreenAct(ctx, wire.ToProtoScreenActRequest(req))
	if err != nil {
		return ui.ActResult{}, uiAnswered(ctx, "screen", err)
	}
	return wire.FromProtoActResult(resp), nil
}
