package node

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/ui"
	"github.com/duq-ecosystem/duq/internal/ui/wire"
)

// ScreenRunner executes desktop window inspection and GUI action requests on the node without exposing OS GUI libraries to pkg/node (A-3).
type ScreenRunner interface {
	ScreenWindows(ctx context.Context, req ui.WindowsRequest) ([]ui.Window, error)
	ScreenSnapshot(ctx context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error)
	ScreenAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error)
}

// ScreenWindows lists open desktop windows through the node's ScreenRunner.
func (s *service) ScreenWindows(ctx context.Context, req *uiv1.ScreenWindowsRequest) (*uiv1.ScreenWindowsResponse, error) {
	if s.node.Screen == nil {
		return nil, status.Error(codes.FailedPrecondition, "screen capability is not available on this node (no graphical display)")
	}
	if s.node.Log != nil {
		s.node.Log.Info("screen windows request",
			"request_id", req.GetRequestId(),
			"focus_window_id", req.GetFocusWindowId(),
		)
	}
	windows, err := s.node.Screen.ScreenWindows(ctx, wire.FromProtoScreenWindowsRequest(req))
	if err != nil {
		return nil, mapUIRunnerError("screen windows", err)
	}
	return &uiv1.ScreenWindowsResponse{Windows: wire.ToProtoWindows(windows)}, nil
}

// ScreenSnapshot captures the OS accessibility tree and optional JPEG frame of a window or screen region.
func (s *service) ScreenSnapshot(ctx context.Context, req *uiv1.ScreenSnapshotRequest) (*uiv1.Snapshot, error) {
	if s.node.Screen == nil {
		return nil, status.Error(codes.FailedPrecondition, "screen capability is not available on this node (no graphical display)")
	}
	if s.node.Log != nil {
		s.node.Log.Info("screen snapshot request",
			"request_id", req.GetRequestId(),
			"window_id", req.GetWindowId(),
			"vision", req.GetVision(),
			"marks", req.GetMarks(),
		)
	}
	snap, err := s.node.Screen.ScreenSnapshot(ctx, wire.FromProtoScreenSnapshotRequest(req))
	if err != nil {
		return nil, mapUIRunnerError("screen snapshot", err)
	}
	return wire.ToProtoSnapshot(snap), nil
}

// ScreenAct runs a batch of desktop GUI actions locally and returns the updated snapshot.
func (s *service) ScreenAct(ctx context.Context, req *uiv1.ScreenActRequest) (*uiv1.ActResult, error) {
	if s.node.Screen == nil {
		return nil, status.Error(codes.FailedPrecondition, "screen capability is not available on this node (no graphical display)")
	}
	if s.node.Log != nil {
		s.node.Log.Info("screen act request",
			"request_id", req.GetRequestId(),
			"window_id", req.GetWindowId(),
			"snapshot_id", req.GetSnapshotId(),
			"steps", len(req.GetSteps()),
		)
	}
	res, err := s.node.Screen.ScreenAct(ctx, wire.FromProtoScreenActRequest(req))
	return actResponse("screen act", res, err)
}
