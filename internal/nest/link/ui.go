package link

import (
	"context"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/ui"
	"github.com/duq-ecosystem/duq/internal/ui/wire"
)

var (
	_ nest.Browser = (*Link)(nil)
	_ nest.Screen  = (*Link)(nil)
)

// BrowserTabs lists, opens, activates, or closes tabs in the connected nest's browser.
func (l *Link) BrowserTabs(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
	client, err := l.client(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := client.BrowserTabs(ctx, wire.ToProtoBrowserTabsRequest(req))
	if err != nil {
		return nil, uiAnswered(ctx, "browser", err)
	}
	return wire.FromProtoTabs(resp.GetTabs()), nil
}

// BrowserSnapshot captures the accessibility tree and optional JPEG frame of a browser tab on the nest.
func (l *Link) BrowserSnapshot(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
	client, err := l.client(ctx)
	if err != nil {
		return ui.Snapshot{}, err
	}
	resp, err := client.BrowserSnapshot(ctx, wire.ToProtoBrowserSnapshotRequest(req))
	if err != nil {
		return ui.Snapshot{}, uiAnswered(ctx, "browser", err)
	}
	return wire.FromProtoSnapshot(resp), nil
}

// BrowserAct runs a batch of browser UI actions on the nest and returns the updated snapshot.
func (l *Link) BrowserAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	client, err := l.client(ctx)
	if err != nil {
		return ui.ActResult{}, err
	}
	resp, err := client.BrowserAct(ctx, wire.ToProtoBrowserActRequest(req))
	if err != nil {
		return ui.ActResult{}, uiAnswered(ctx, "browser", err)
	}
	return wire.FromProtoActResult(resp), nil
}

// ScreenWindows lists open desktop windows on the connected nest, optionally focusing one.
func (l *Link) ScreenWindows(ctx context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
	client, err := l.client(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := client.ScreenWindows(ctx, wire.ToProtoScreenWindowsRequest(req))
	if err != nil {
		return nil, uiAnswered(ctx, "screen", err)
	}
	return wire.FromProtoWindows(resp.GetWindows()), nil
}

// ScreenSnapshot captures the desktop UI tree and optional JPEG frame of a window or screen region on the nest.
func (l *Link) ScreenSnapshot(ctx context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
	client, err := l.client(ctx)
	if err != nil {
		return ui.Snapshot{}, err
	}
	resp, err := client.ScreenSnapshot(ctx, wire.ToProtoScreenSnapshotRequest(req))
	if err != nil {
		return ui.Snapshot{}, uiAnswered(ctx, "screen", err)
	}
	return wire.FromProtoSnapshot(resp), nil
}

// ScreenAct runs a batch of desktop GUI actions on the nest and returns the updated snapshot.
func (l *Link) ScreenAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	client, err := l.client(ctx)
	if err != nil {
		return ui.ActResult{}, err
	}
	resp, err := client.ScreenAct(ctx, wire.ToProtoScreenActRequest(req))
	if err != nil {
		return ui.ActResult{}, uiAnswered(ctx, "screen", err)
	}
	return wire.FromProtoActResult(resp), nil
}

func uiAnswered(ctx context.Context, capability string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s, ok := status.FromError(err)
	if !ok {
		return err
	}
	code := s.Code()
	if code == codes.Unavailable || code == codes.Canceled {
		return nest.ErrNotConnected
	}
	if code == codes.FailedPrecondition {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, &nest.RemoteError{Cause: s.Message()})
	}
	if code == codes.Unimplemented {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, &nest.RemoteError{
			Cause: fmt.Sprintf("%s capability is not supported by nest: %s", capability, s.Message()),
		})
	}
	return &nest.RemoteError{Cause: s.Message()}
}
