package nodes

import (
	"context"

	"github.com/duq-ecosystem/duq/internal/ui"
)

// Browser is what the core asks of a connected node's browser capability.
type Browser interface {
	BrowserTabs(ctx context.Context, name Name, req ui.TabsRequest) ([]ui.Tab, error)
	BrowserSnapshot(ctx context.Context, name Name, req ui.BrowserSnapshotRequest) (ui.Snapshot, error)
	BrowserAct(ctx context.Context, name Name, req ui.ActRequest) (ui.ActResult, error)
}

// Screen is what the core asks of a connected node's desktop screen capability.
type Screen interface {
	ScreenWindows(ctx context.Context, name Name, req ui.WindowsRequest) ([]ui.Window, error)
	ScreenSnapshot(ctx context.Context, name Name, req ui.ScreenSnapshotRequest) (ui.Snapshot, error)
	ScreenAct(ctx context.Context, name Name, req ui.ActRequest) (ui.ActResult, error)
}
