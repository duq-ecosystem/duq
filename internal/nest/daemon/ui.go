package daemon

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/ui"
	"github.com/duq-ecosystem/duq/internal/ui/wire"
)

const (
	errNestBrowserUnavailable = "browser capability is not available on nest"
	errNestScreenUnavailable  = "screen capability is not available on nest (no virtual display)"
	logKeyRequestID           = "request_id"
	logKeyError               = "error"
)

// BrowserRunner executes server host browser operations for NestService.
type BrowserRunner = nest.Browser

// ScreenRunner executes server virtual-display desktop operations for NestService.
type ScreenRunner = nest.Screen

func (s *service) BrowserTabs(ctx context.Context, r *uiv1.BrowserTabsRequest) (*uiv1.BrowserTabsResponse, error) {
	if s.cfg.Browser == nil {
		return nil, status.Error(codes.FailedPrecondition, errNestBrowserUnavailable)
	}
	s.cfg.Log.Info("browser tabs request", logKeyRequestID, r.GetRequestId(), "op", r.GetOp().String(), "tab_id", r.GetTabId())
	req := wire.FromProtoBrowserTabsRequest(r)
	if req.Op == "" {
		req.Op = ui.TabsList
	}
	tabs, err := s.cfg.Browser.BrowserTabs(ctx, req)
	if err != nil {
		s.cfg.Log.Error("browser tabs failed", logKeyRequestID, r.GetRequestId(), logKeyError, err)
		return nil, uiStatusError("browser tabs", err)
	}
	return &uiv1.BrowserTabsResponse{Tabs: wire.ToProtoTabs(tabs)}, nil
}

func (s *service) BrowserSnapshot(ctx context.Context, r *uiv1.BrowserSnapshotRequest) (*uiv1.Snapshot, error) {
	if s.cfg.Browser == nil {
		return nil, status.Error(codes.FailedPrecondition, errNestBrowserUnavailable)
	}
	s.cfg.Log.Info("browser snapshot request",
		logKeyRequestID, r.GetRequestId(),
		"tab_id", r.GetTabId(),
		"vision", r.GetVision(),
		"marks", r.GetMarks(),
	)
	snap, err := s.cfg.Browser.BrowserSnapshot(ctx, wire.FromProtoBrowserSnapshotRequest(r))
	if err != nil {
		s.cfg.Log.Error("browser snapshot failed", logKeyRequestID, r.GetRequestId(), logKeyError, err)
		return nil, uiStatusError("browser snapshot", err)
	}
	return wire.ToProtoSnapshot(snap), nil
}

func (s *service) BrowserAct(ctx context.Context, r *uiv1.BrowserActRequest) (*uiv1.ActResult, error) {
	if s.cfg.Browser == nil {
		return nil, status.Error(codes.FailedPrecondition, errNestBrowserUnavailable)
	}
	s.cfg.Log.Info("browser act request", logKeyRequestID, r.GetRequestId(), "tab_id", r.GetTabId(), "steps", len(r.GetSteps()))
	res, err := s.cfg.Browser.BrowserAct(ctx, wire.FromProtoBrowserActRequest(r))
	if err != nil {
		s.cfg.Log.Error("browser act failed", logKeyRequestID, r.GetRequestId(), logKeyError, err)
	}
	return actResultOrError("browser act", res, err)
}

func (s *service) ScreenWindows(ctx context.Context, r *uiv1.ScreenWindowsRequest) (*uiv1.ScreenWindowsResponse, error) {
	if s.cfg.Screen == nil {
		return nil, status.Error(codes.FailedPrecondition, errNestScreenUnavailable)
	}
	s.cfg.Log.Info("screen windows request", logKeyRequestID, r.GetRequestId(), "focus_window_id", r.GetFocusWindowId())
	windows, err := s.cfg.Screen.ScreenWindows(ctx, wire.FromProtoScreenWindowsRequest(r))
	if err != nil {
		s.cfg.Log.Error("screen windows failed", logKeyRequestID, r.GetRequestId(), logKeyError, err)
		return nil, uiStatusError("screen windows", err)
	}
	return &uiv1.ScreenWindowsResponse{Windows: wire.ToProtoWindows(windows)}, nil
}

func (s *service) ScreenSnapshot(ctx context.Context, r *uiv1.ScreenSnapshotRequest) (*uiv1.Snapshot, error) {
	if s.cfg.Screen == nil {
		return nil, status.Error(codes.FailedPrecondition, errNestScreenUnavailable)
	}
	s.cfg.Log.Info("screen snapshot request",
		logKeyRequestID, r.GetRequestId(),
		"window_id", r.GetWindowId(),
		"vision", r.GetVision(),
		"marks", r.GetMarks(),
	)
	snap, err := s.cfg.Screen.ScreenSnapshot(ctx, wire.FromProtoScreenSnapshotRequest(r))
	if err != nil {
		s.cfg.Log.Error("screen snapshot failed", logKeyRequestID, r.GetRequestId(), logKeyError, err)
		return nil, uiStatusError("screen snapshot", err)
	}
	return wire.ToProtoSnapshot(snap), nil
}

func (s *service) ScreenAct(ctx context.Context, r *uiv1.ScreenActRequest) (*uiv1.ActResult, error) {
	if s.cfg.Screen == nil {
		return nil, status.Error(codes.FailedPrecondition, errNestScreenUnavailable)
	}
	s.cfg.Log.Info("screen act request", logKeyRequestID, r.GetRequestId(), "window_id", r.GetWindowId(), "steps", len(r.GetSteps()))
	res, err := s.cfg.Screen.ScreenAct(ctx, wire.FromProtoScreenActRequest(r))
	if err != nil {
		s.cfg.Log.Error("screen act failed", logKeyRequestID, r.GetRequestId(), logKeyError, err)
	}
	return actResultOrError("screen act", res, err)
}

func actResultOrError(op string, res ui.ActResult, err error) (*uiv1.ActResult, error) {
	if err == nil {
		return wire.ToProtoActResult(res), nil
	}
	if partial, ok := res.AbsorbPartialError(err); ok {
		return wire.ToProtoActResult(partial), nil
	}
	return nil, uiStatusError(op, err)
}

func uiStatusError(op string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Errorf(codes.DeadlineExceeded, "%s: %v", op, err)
	}
	if errors.Is(err, context.Canceled) {
		return status.Errorf(codes.Canceled, "%s: %v", op, err)
	}
	if errors.Is(err, ui.ErrUnavailable) {
		return status.Errorf(codes.FailedPrecondition, "%s: %v", op, err)
	}
	if st, ok := status.FromError(err); ok && st.Code() != codes.Unknown {
		return status.Errorf(st.Code(), "%s: %s", op, st.Message())
	}
	return status.Errorf(codes.Internal, "%s: %v", op, err)
}
