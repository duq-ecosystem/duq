package link

import (
	"context"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/ui"
)

var _ nodes.Browser = (*Link)(nil)

// BrowserTabs lists, opens, activates, or closes browser tabs on the connected node name.
func (l *Link) BrowserTabs(ctx context.Context, name nodes.Name, req ui.TabsRequest) ([]ui.Tab, error) {
	client, err := l.client(ctx, name)
	if err != nil {
		return nil, err
	}
	resp, err := client.BrowserTabs(ctx, toProtoBrowserTabsRequest(req))
	if err != nil {
		return nil, uiAnswered(ctx, "browser", err)
	}
	return fromProtoTabs(resp.GetTabs()), nil
}

// BrowserSnapshot captures the accessibility tree and optional JPEG frame of a browser tab on the connected node name.
func (l *Link) BrowserSnapshot(ctx context.Context, name nodes.Name, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
	client, err := l.client(ctx, name)
	if err != nil {
		return ui.Snapshot{}, err
	}
	resp, err := client.BrowserSnapshot(ctx, toProtoBrowserSnapshotRequest(req))
	if err != nil {
		return ui.Snapshot{}, uiAnswered(ctx, "browser", err)
	}
	return fromProtoSnapshot(resp), nil
}

// BrowserAct runs a batch of browser UI actions on the connected node name and returns the post-action snapshot.
func (l *Link) BrowserAct(ctx context.Context, name nodes.Name, req ui.ActRequest) (ui.ActResult, error) {
	client, err := l.client(ctx, name)
	if err != nil {
		return ui.ActResult{}, err
	}
	resp, err := client.BrowserAct(ctx, toProtoBrowserActRequest(req))
	if err != nil {
		return ui.ActResult{}, uiAnswered(ctx, "browser", err)
	}
	return fromProtoActResult(resp), nil
}
