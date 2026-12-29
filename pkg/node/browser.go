package node

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/ui"
	"github.com/duq-ecosystem/duq/internal/ui/wire"
)

const (
	errNodeBrowserUnavailable = "browser capability is not available on this node"
	logKeyTabID               = "tab_id"
)

// BrowserRunner executes browser inspection and UI action requests on the node without exposing browser libraries to pkg/node (A-3).
type BrowserRunner interface {
	BrowserTabs(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error)
	BrowserSnapshot(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error)
	BrowserAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error)
}

// BrowserTabs lists, opens, activates, or closes browser tabs through the node's BrowserRunner.
func (s *service) BrowserTabs(ctx context.Context, req *uiv1.BrowserTabsRequest) (*uiv1.BrowserTabsResponse, error) {
	if s.node.Browser == nil {
		return nil, status.Error(codes.FailedPrecondition, errNodeBrowserUnavailable)
	}
	if s.node.Log != nil {
		s.node.Log.Info("browser tabs request",
			logKeyRequestID, req.GetRequestId(),
			"op", req.GetOp().String(),
			logKeyTabID, req.GetTabId(),
		)
	}
	domainReq := wire.FromProtoBrowserTabsRequest(req)
	if domainReq.Op == "" {
		domainReq.Op = ui.TabsList
	}
	tabs, err := s.node.Browser.BrowserTabs(ctx, domainReq)
	if err != nil {
		return nil, mapUIRunnerError("browser tabs", err)
	}
	return &uiv1.BrowserTabsResponse{Tabs: wire.ToProtoTabs(tabs)}, nil
}

// BrowserSnapshot captures the accessibility tree and optional JPEG frame of a browser tab.
func (s *service) BrowserSnapshot(ctx context.Context, req *uiv1.BrowserSnapshotRequest) (*uiv1.Snapshot, error) {
	if s.node.Browser == nil {
		return nil, status.Error(codes.FailedPrecondition, errNodeBrowserUnavailable)
	}
	if s.node.Log != nil {
		s.node.Log.Info("browser snapshot request",
			logKeyRequestID, req.GetRequestId(),
			logKeyTabID, req.GetTabId(),
			"vision", req.GetVision(),
			"marks", req.GetMarks(),
		)
	}
	snap, err := s.node.Browser.BrowserSnapshot(ctx, wire.FromProtoBrowserSnapshotRequest(req))
	if err != nil {
		return nil, mapUIRunnerError("browser snapshot", err)
	}
	return wire.ToProtoSnapshot(snap), nil
}

// BrowserAct runs a batch of browser UI actions locally and returns the updated snapshot.
func (s *service) BrowserAct(ctx context.Context, req *uiv1.BrowserActRequest) (*uiv1.ActResult, error) {
	if s.node.Browser == nil {
		return nil, status.Error(codes.FailedPrecondition, errNodeBrowserUnavailable)
	}
	if s.node.Log != nil {
		s.node.Log.Info("browser act request",
			logKeyRequestID, req.GetRequestId(),
			logKeyTabID, req.GetTabId(),
			"snapshot_id", req.GetSnapshotId(),
			"steps", len(req.GetSteps()),
		)
	}
	res, err := s.node.Browser.BrowserAct(ctx, wire.FromProtoBrowserActRequest(req))
	return actResponse("browser act", res, err)
}
