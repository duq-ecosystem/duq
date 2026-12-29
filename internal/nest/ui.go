package nest

import (
	"context"

	"github.com/duq-ecosystem/duq/internal/ui"
)

// Browser is what the core asks of the connected nest's browser capability.
type Browser interface {
	BrowserTabs(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error)
	BrowserSnapshot(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error)
	BrowserAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error)
}

// Screen is what the core asks of the connected nest's desktop screen capability.
type Screen interface {
	ScreenWindows(ctx context.Context, req ui.WindowsRequest) ([]ui.Window, error)
	ScreenSnapshot(ctx context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error)
	ScreenAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error)
}
