package daemon

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/ui"
)

// BrowserRunner executes server host browser operations for NestService.
type BrowserRunner = nest.Browser

// ScreenRunner executes server virtual-display desktop operations for NestService.
type ScreenRunner = nest.Screen

func (s *service) BrowserTabs(ctx context.Context, r *uiv1.BrowserTabsRequest) (*uiv1.BrowserTabsResponse, error) {
	if s.cfg.Browser == nil {
		return nil, status.Error(codes.FailedPrecondition, "browser capability is not available on nest")
	}
	s.cfg.Log.Info("browser tabs request", "request_id", r.GetRequestId(), "op", r.GetOp().String(), "tab_id", r.GetTabId())
	tabs, err := s.cfg.Browser.BrowserTabs(ctx, ui.TabsRequest{
		RequestID: r.GetRequestId(),
		Op:        domainTabsOp(r.GetOp()),
		TabID:     r.GetTabId(),
		URL:       r.GetUrl(),
	})
	if err != nil {
		s.cfg.Log.Error("browser tabs failed", "request_id", r.GetRequestId(), "error", err)
		return nil, uiStatusError("browser tabs", err)
	}
	return &uiv1.BrowserTabsResponse{Tabs: protoTabs(tabs)}, nil
}

func (s *service) BrowserSnapshot(ctx context.Context, r *uiv1.BrowserSnapshotRequest) (*uiv1.Snapshot, error) {
	if s.cfg.Browser == nil {
		return nil, status.Error(codes.FailedPrecondition, "browser capability is not available on nest")
	}
	s.cfg.Log.Info("browser snapshot request",
		"request_id", r.GetRequestId(),
		"tab_id", r.GetTabId(),
		"vision", r.GetVision(),
		"marks", r.GetMarks(),
	)
	snap, err := s.cfg.Browser.BrowserSnapshot(ctx, ui.BrowserSnapshotRequest{
		RequestID: r.GetRequestId(),
		TabID:     r.GetTabId(),
		Vision:    r.GetVision(),
		Marks:     r.GetMarks(),
		MaxEdge:   int(r.GetMaxEdge()),
	})
	if err != nil {
		s.cfg.Log.Error("browser snapshot failed", "request_id", r.GetRequestId(), "error", err)
		return nil, uiStatusError("browser snapshot", err)
	}
	return protoSnapshot(snap), nil
}

func (s *service) BrowserAct(ctx context.Context, r *uiv1.BrowserActRequest) (*uiv1.ActResult, error) {
	if s.cfg.Browser == nil {
		return nil, status.Error(codes.FailedPrecondition, "browser capability is not available on nest")
	}
	s.cfg.Log.Info("browser act request", "request_id", r.GetRequestId(), "tab_id", r.GetTabId(), "steps", len(r.GetSteps()))
	res, err := s.cfg.Browser.BrowserAct(ctx, ui.ActRequest{
		RequestID:  r.GetRequestId(),
		TabID:      r.GetTabId(),
		SnapshotID: r.GetSnapshotId(),
		Steps:      domainActions(r.GetSteps()),
		Vision:     r.GetVision(),
		Marks:      r.GetMarks(),
		MaxEdge:    int(r.GetMaxEdge()),
	})
	if err != nil {
		s.cfg.Log.Error("browser act failed", "request_id", r.GetRequestId(), "error", err)
		return nil, uiStatusError("browser act", err)
	}
	return protoActResult(res), nil
}

func (s *service) ScreenWindows(ctx context.Context, r *uiv1.ScreenWindowsRequest) (*uiv1.ScreenWindowsResponse, error) {
	if s.cfg.Screen == nil {
		return nil, status.Error(codes.FailedPrecondition, "screen capability is not available on nest (no virtual display)")
	}
	s.cfg.Log.Info("screen windows request", "request_id", r.GetRequestId(), "focus_window_id", r.GetFocusWindowId())
	windows, err := s.cfg.Screen.ScreenWindows(ctx, ui.WindowsRequest{
		RequestID:     r.GetRequestId(),
		FocusWindowID: r.GetFocusWindowId(),
	})
	if err != nil {
		s.cfg.Log.Error("screen windows failed", "request_id", r.GetRequestId(), "error", err)
		return nil, uiStatusError("screen windows", err)
	}
	return &uiv1.ScreenWindowsResponse{Windows: protoWindows(windows)}, nil
}

func (s *service) ScreenSnapshot(ctx context.Context, r *uiv1.ScreenSnapshotRequest) (*uiv1.Snapshot, error) {
	if s.cfg.Screen == nil {
		return nil, status.Error(codes.FailedPrecondition, "screen capability is not available on nest (no virtual display)")
	}
	s.cfg.Log.Info("screen snapshot request",
		"request_id", r.GetRequestId(),
		"window_id", r.GetWindowId(),
		"vision", r.GetVision(),
		"marks", r.GetMarks(),
	)
	snap, err := s.cfg.Screen.ScreenSnapshot(ctx, ui.ScreenSnapshotRequest{
		RequestID: r.GetRequestId(),
		WindowID:  r.GetWindowId(),
		Vision:    r.GetVision(),
		Marks:     r.GetMarks(),
		Crop:      domainOptRect(r.GetCrop()),
		MaxEdge:   int(r.GetMaxEdge()),
	})
	if err != nil {
		s.cfg.Log.Error("screen snapshot failed", "request_id", r.GetRequestId(), "error", err)
		return nil, uiStatusError("screen snapshot", err)
	}
	return protoSnapshot(snap), nil
}

func (s *service) ScreenAct(ctx context.Context, r *uiv1.ScreenActRequest) (*uiv1.ActResult, error) {
	if s.cfg.Screen == nil {
		return nil, status.Error(codes.FailedPrecondition, "screen capability is not available on nest (no virtual display)")
	}
	s.cfg.Log.Info("screen act request", "request_id", r.GetRequestId(), "window_id", r.GetWindowId(), "steps", len(r.GetSteps()))
	res, err := s.cfg.Screen.ScreenAct(ctx, ui.ActRequest{
		RequestID:  r.GetRequestId(),
		WindowID:   r.GetWindowId(),
		SnapshotID: r.GetSnapshotId(),
		Steps:      domainActions(r.GetSteps()),
		Vision:     r.GetVision(),
		Marks:      r.GetMarks(),
		MaxEdge:    int(r.GetMaxEdge()),
	})
	if err != nil {
		s.cfg.Log.Error("screen act failed", "request_id", r.GetRequestId(), "error", err)
		return nil, uiStatusError("screen act", err)
	}
	return protoActResult(res), nil
}

func uiStatusError(op string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Errorf(codes.DeadlineExceeded, "%s: %v", op, err)
	}
	if errors.Is(err, context.Canceled) {
		return status.Errorf(codes.Canceled, "%s: %v", op, err)
	}
	return status.Errorf(codes.FailedPrecondition, "%s: %v", op, err)
}

func clampInt32(n int) int32 {
	const maxI32 = 1<<31 - 1
	const minI32 = -1 << 31
	if n > maxI32 {
		return maxI32
	}
	if n < minI32 {
		return minI32
	}
	return int32(n)
}

func cloneStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func cloneBytes(in []byte) []byte {
	if len(in) == 0 {
		return nil
	}
	out := make([]byte, len(in))
	copy(out, in)
	return out
}

func domainTabsOp(op uiv1.TabsOp) ui.TabsOp {
	switch op {
	case uiv1.TabsOp_TABS_OP_LIST, uiv1.TabsOp_TABS_OP_UNSPECIFIED:
		return ui.TabsList
	case uiv1.TabsOp_TABS_OP_OPEN:
		return ui.TabsOpen
	case uiv1.TabsOp_TABS_OP_ACTIVATE:
		return ui.TabsActivate
	case uiv1.TabsOp_TABS_OP_CLOSE:
		return ui.TabsClose
	default:
		return ui.TabsList
	}
}

func domainRect(r *uiv1.Rect) ui.Rect {
	if r == nil {
		return ui.Rect{}
	}
	return ui.Rect{
		X: int(r.GetX()),
		Y: int(r.GetY()),
		W: int(r.GetW()),
		H: int(r.GetH()),
	}
}

func domainOptRect(r *uiv1.Rect) *ui.Rect {
	if r == nil {
		return nil
	}
	out := domainRect(r)
	return &out
}

func domainActions(steps []*uiv1.Action) []ui.Action {
	if len(steps) == 0 {
		return nil
	}
	out := make([]ui.Action, 0, len(steps))
	for _, step := range steps {
		out = append(out, ui.Action{
			Kind:      ui.ActionKind(step.GetKind()),
			Ref:       step.GetRef(),
			X:         int(step.GetX()),
			Y:         int(step.GetY()),
			HasXY:     step.GetHasXy(),
			ToRef:     step.GetToRef(),
			ToX:       int(step.GetToX()),
			ToY:       int(step.GetToY()),
			HasToXY:   step.GetHasToXy(),
			Text:      step.GetText(),
			Key:       step.GetKey(),
			Modifiers: cloneStrings(step.GetModifiers()),
			DeltaX:    int(step.GetDeltaX()),
			DeltaY:    int(step.GetDeltaY()),
			TimeoutMs: int(step.GetTimeoutMs()),
		})
	}
	return out
}

func protoRect(r ui.Rect) *uiv1.Rect {
	if r == (ui.Rect{}) {
		return nil
	}
	return &uiv1.Rect{
		X: clampInt32(r.X),
		Y: clampInt32(r.Y),
		W: clampInt32(r.W),
		H: clampInt32(r.H),
	}
}

func protoTabs(tabs []ui.Tab) []*uiv1.Tab {
	if len(tabs) == 0 {
		return nil
	}
	out := make([]*uiv1.Tab, 0, len(tabs))
	for _, tab := range tabs {
		out = append(out, &uiv1.Tab{
			Id:     tab.ID,
			Url:    tab.URL,
			Title:  tab.Title,
			Active: tab.Active,
		})
	}
	return out
}

func protoWindows(windows []ui.Window) []*uiv1.Window {
	if len(windows) == 0 {
		return nil
	}
	out := make([]*uiv1.Window, 0, len(windows))
	for _, w := range windows {
		out = append(out, &uiv1.Window{
			Id:      w.ID,
			Title:   w.Title,
			App:     w.App,
			Focused: w.Focused,
			Bounds:  protoRect(w.Bounds),
			Monitor: clampInt32(w.Monitor),
		})
	}
	return out
}

func protoSnapshot(s ui.Snapshot) *uiv1.Snapshot {
	var elems []*uiv1.Element
	if len(s.Elements) > 0 {
		elems = make([]*uiv1.Element, 0, len(s.Elements))
		for _, el := range s.Elements {
			elems = append(elems, &uiv1.Element{
				Ref:    el.Ref,
				Role:   el.Role,
				Name:   el.Name,
				Value:  el.Value,
				States: cloneStrings(el.States),
				Bounds: protoRect(el.Bounds),
			})
		}
	}
	return &uiv1.Snapshot{
		Id:       s.ID,
		Url:      s.URL,
		Title:    s.Title,
		Elements: elems,
		Jpeg:     cloneBytes(s.JPEG),
		Width:    clampInt32(s.Width),
		Height:   clampInt32(s.Height),
	}
}

func protoActResult(r ui.ActResult) *uiv1.ActResult {
	return &uiv1.ActResult{
		Completed:       clampInt32(r.Completed),
		Interrupted:     r.Interrupted,
		InterruptReason: r.InterruptReason,
		EvalOutput:      r.EvalOutput,
		Snapshot:        protoSnapshot(r.Snapshot),
	}
}
