package link

import (
	"bytes"
	"context"
	"fmt"
	"math"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/ui"
)

func uiAnswered(ctx context.Context, capability string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s := status.Convert(err)
	if s.Code() == codes.Canceled {
		return nodes.ErrDisconnected
	}
	if s.Code() == codes.Unavailable {
		return nodes.ErrNotConnected
	}
	if s.Code() == codes.FailedPrecondition {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, &nodes.RemoteError{Cause: s.Message()})
	}
	if s.Code() == codes.Unimplemented {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, &nodes.RemoteError{
			Cause: fmt.Sprintf("%s capability is not supported by this node (upgrade duq-node): %s", capability, s.Message()),
		})
	}
	return &nodes.RemoteError{Cause: s.Message()}
}

func toInt32(v int) int32 {
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	if v < math.MinInt32 {
		return math.MinInt32
	}
	return int32(v)
}

func cloneStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func fromProtoRect(r *uiv1.Rect) ui.Rect {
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

func toProtoTabsOp(op ui.TabsOp) uiv1.TabsOp {
	switch op {
	case ui.TabsList:
		return uiv1.TabsOp_TABS_OP_LIST
	case ui.TabsOpen:
		return uiv1.TabsOp_TABS_OP_OPEN
	case ui.TabsActivate:
		return uiv1.TabsOp_TABS_OP_ACTIVATE
	case ui.TabsClose:
		return uiv1.TabsOp_TABS_OP_CLOSE
	default:
		return uiv1.TabsOp_TABS_OP_UNSPECIFIED
	}
}

func toProtoBrowserTabsRequest(req ui.TabsRequest) *uiv1.BrowserTabsRequest {
	return &uiv1.BrowserTabsRequest{
		RequestId: req.RequestID,
		Op:        toProtoTabsOp(req.Op),
		TabId:     req.TabID,
		Url:       req.URL,
	}
}

func toProtoBrowserSnapshotRequest(req ui.BrowserSnapshotRequest) *uiv1.BrowserSnapshotRequest {
	return &uiv1.BrowserSnapshotRequest{
		RequestId: req.RequestID,
		TabId:     req.TabID,
		Vision:    req.Vision,
		Marks:     req.Marks,
		MaxEdge:   toInt32(req.MaxEdge),
	}
}

func toProtoActions(steps []ui.Action) []*uiv1.Action {
	if len(steps) == 0 {
		return nil
	}
	out := make([]*uiv1.Action, 0, len(steps))
	for _, s := range steps {
		out = append(out, &uiv1.Action{
			Kind:      string(s.Kind),
			Ref:       s.Ref,
			X:         toInt32(s.X),
			Y:         toInt32(s.Y),
			HasXy:     s.HasXY,
			ToRef:     s.ToRef,
			ToX:       toInt32(s.ToX),
			ToY:       toInt32(s.ToY),
			HasToXy:   s.HasToXY,
			Text:      s.Text,
			Key:       s.Key,
			Modifiers: cloneStrings(s.Modifiers),
			DeltaX:    toInt32(s.DeltaX),
			DeltaY:    toInt32(s.DeltaY),
			TimeoutMs: toInt32(s.TimeoutMs),
		})
	}
	return out
}

func toProtoBrowserActRequest(req ui.ActRequest) *uiv1.BrowserActRequest {
	return &uiv1.BrowserActRequest{
		RequestId:  req.RequestID,
		TabId:      req.TabID,
		SnapshotId: req.SnapshotID,
		Steps:      toProtoActions(req.Steps),
		Vision:     req.Vision,
		Marks:      req.Marks,
		MaxEdge:    toInt32(req.MaxEdge),
	}
}

func toProtoScreenWindowsRequest(req ui.WindowsRequest) *uiv1.ScreenWindowsRequest {
	return &uiv1.ScreenWindowsRequest{
		RequestId:     req.RequestID,
		FocusWindowId: req.FocusWindowID,
	}
}

func toProtoScreenSnapshotRequest(req ui.ScreenSnapshotRequest) *uiv1.ScreenSnapshotRequest {
	var crop *uiv1.Rect
	if req.Crop != nil {
		crop = &uiv1.Rect{
			X: toInt32(req.Crop.X),
			Y: toInt32(req.Crop.Y),
			W: toInt32(req.Crop.W),
			H: toInt32(req.Crop.H),
		}
	}
	return &uiv1.ScreenSnapshotRequest{
		RequestId: req.RequestID,
		WindowId:  req.WindowID,
		Vision:    req.Vision,
		Marks:     req.Marks,
		Crop:      crop,
		MaxEdge:   toInt32(req.MaxEdge),
	}
}

func toProtoScreenActRequest(req ui.ActRequest) *uiv1.ScreenActRequest {
	return &uiv1.ScreenActRequest{
		RequestId:  req.RequestID,
		WindowId:   req.WindowID,
		SnapshotId: req.SnapshotID,
		Steps:      toProtoActions(req.Steps),
		Vision:     req.Vision,
		Marks:      req.Marks,
		MaxEdge:    toInt32(req.MaxEdge),
	}
}

func fromProtoTabs(tabs []*uiv1.Tab) []ui.Tab {
	if len(tabs) == 0 {
		return nil
	}
	out := make([]ui.Tab, 0, len(tabs))
	for _, t := range tabs {
		out = append(out, ui.Tab{
			ID:     t.GetId(),
			URL:    t.GetUrl(),
			Title:  t.GetTitle(),
			Active: t.GetActive(),
		})
	}
	return out
}

func fromProtoWindows(windows []*uiv1.Window) []ui.Window {
	if len(windows) == 0 {
		return nil
	}
	out := make([]ui.Window, 0, len(windows))
	for _, w := range windows {
		out = append(out, ui.Window{
			ID:      w.GetId(),
			Title:   w.GetTitle(),
			App:     w.GetApp(),
			Focused: w.GetFocused(),
			Bounds:  fromProtoRect(w.GetBounds()),
			Monitor: int(w.GetMonitor()),
		})
	}
	return out
}

func fromProtoElements(elements []*uiv1.Element) []ui.Element {
	if len(elements) == 0 {
		return nil
	}
	out := make([]ui.Element, 0, len(elements))
	for _, e := range elements {
		out = append(out, ui.Element{
			Ref:    e.GetRef(),
			Role:   e.GetRole(),
			Name:   e.GetName(),
			Value:  e.GetValue(),
			States: cloneStrings(e.GetStates()),
			Bounds: fromProtoRect(e.GetBounds()),
		})
	}
	return out
}

func fromProtoSnapshot(s *uiv1.Snapshot) ui.Snapshot {
	if s == nil {
		return ui.Snapshot{}
	}
	return ui.Snapshot{
		ID:       s.GetId(),
		URL:      s.GetUrl(),
		Title:    s.GetTitle(),
		Elements: fromProtoElements(s.GetElements()),
		JPEG:     bytes.Clone(s.GetJpeg()),
		Width:    int(s.GetWidth()),
		Height:   int(s.GetHeight()),
	}
}

func fromProtoActResult(r *uiv1.ActResult) ui.ActResult {
	if r == nil {
		return ui.ActResult{}
	}
	return ui.ActResult{
		Completed:       int(r.GetCompleted()),
		Interrupted:     r.GetInterrupted(),
		InterruptReason: r.GetInterruptReason(),
		EvalOutput:      r.GetEvalOutput(),
		Snapshot:        fromProtoSnapshot(r.GetSnapshot()),
	}
}
