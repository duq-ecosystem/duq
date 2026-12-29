package node

import (
	"bytes"
	"context"
	"errors"
	"math"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/ui"
)

func mapUIRunnerError(action string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Errorf(codes.DeadlineExceeded, "%s: %v", action, err)
	}
	if errors.Is(err, context.Canceled) {
		return status.Errorf(codes.Canceled, "%s: %v", action, err)
	}
	return status.Errorf(codes.FailedPrecondition, "%s: %v", action, err)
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

func toProtoRect(r ui.Rect) *uiv1.Rect {
	if r == (ui.Rect{}) {
		return nil
	}
	return &uiv1.Rect{
		X: toInt32(r.X),
		Y: toInt32(r.Y),
		W: toInt32(r.W),
		H: toInt32(r.H),
	}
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

func fromProtoTabsOp(op uiv1.TabsOp) ui.TabsOp {
	switch op {
	case uiv1.TabsOp_TABS_OP_LIST:
		return ui.TabsList
	case uiv1.TabsOp_TABS_OP_OPEN:
		return ui.TabsOpen
	case uiv1.TabsOp_TABS_OP_ACTIVATE:
		return ui.TabsActivate
	case uiv1.TabsOp_TABS_OP_CLOSE:
		return ui.TabsClose
	case uiv1.TabsOp_TABS_OP_UNSPECIFIED:
		return ui.TabsList
	default:
		return ui.TabsList
	}
}

func fromProtoBrowserTabsRequest(req *uiv1.BrowserTabsRequest) ui.TabsRequest {
	return ui.TabsRequest{
		RequestID: req.GetRequestId(),
		Op:        fromProtoTabsOp(req.GetOp()),
		TabID:     req.GetTabId(),
		URL:       req.GetUrl(),
	}
}

func fromProtoBrowserSnapshotRequest(req *uiv1.BrowserSnapshotRequest) ui.BrowserSnapshotRequest {
	return ui.BrowserSnapshotRequest{
		RequestID: req.GetRequestId(),
		TabID:     req.GetTabId(),
		Vision:    req.GetVision(),
		Marks:     req.GetMarks(),
		MaxEdge:   int(req.GetMaxEdge()),
	}
}

func fromProtoActions(steps []*uiv1.Action) []ui.Action {
	if len(steps) == 0 {
		return nil
	}
	out := make([]ui.Action, 0, len(steps))
	for _, s := range steps {
		out = append(out, ui.Action{
			Kind:      ui.ActionKind(s.GetKind()),
			Ref:       s.GetRef(),
			X:         int(s.GetX()),
			Y:         int(s.GetY()),
			HasXY:     s.GetHasXy(),
			ToRef:     s.GetToRef(),
			ToX:       int(s.GetToX()),
			ToY:       int(s.GetToY()),
			HasToXY:   s.GetHasToXy(),
			Text:      s.GetText(),
			Key:       s.GetKey(),
			Modifiers: cloneStrings(s.GetModifiers()),
			DeltaX:    int(s.GetDeltaX()),
			DeltaY:    int(s.GetDeltaY()),
			TimeoutMs: int(s.GetTimeoutMs()),
		})
	}
	return out
}

func fromProtoBrowserActRequest(req *uiv1.BrowserActRequest) ui.ActRequest {
	return ui.ActRequest{
		RequestID:  req.GetRequestId(),
		TabID:      req.GetTabId(),
		SnapshotID: req.GetSnapshotId(),
		Steps:      fromProtoActions(req.GetSteps()),
		Vision:     req.GetVision(),
		Marks:      req.GetMarks(),
		MaxEdge:    int(req.GetMaxEdge()),
	}
}

func fromProtoScreenWindowsRequest(req *uiv1.ScreenWindowsRequest) ui.WindowsRequest {
	return ui.WindowsRequest{
		RequestID:     req.GetRequestId(),
		FocusWindowID: req.GetFocusWindowId(),
	}
}

func fromProtoScreenSnapshotRequest(req *uiv1.ScreenSnapshotRequest) ui.ScreenSnapshotRequest {
	var crop *ui.Rect
	if r := req.GetCrop(); r != nil {
		rect := fromProtoRect(r)
		crop = &rect
	}
	return ui.ScreenSnapshotRequest{
		RequestID: req.GetRequestId(),
		WindowID:  req.GetWindowId(),
		Vision:    req.GetVision(),
		Marks:     req.GetMarks(),
		Crop:      crop,
		MaxEdge:   int(req.GetMaxEdge()),
	}
}

func fromProtoScreenActRequest(req *uiv1.ScreenActRequest) ui.ActRequest {
	return ui.ActRequest{
		RequestID:  req.GetRequestId(),
		WindowID:   req.GetWindowId(),
		SnapshotID: req.GetSnapshotId(),
		Steps:      fromProtoActions(req.GetSteps()),
		Vision:     req.GetVision(),
		Marks:      req.GetMarks(),
		MaxEdge:    int(req.GetMaxEdge()),
	}
}

func toProtoTabs(tabs []ui.Tab) []*uiv1.Tab {
	if len(tabs) == 0 {
		return nil
	}
	out := make([]*uiv1.Tab, 0, len(tabs))
	for _, t := range tabs {
		out = append(out, &uiv1.Tab{
			Id:     t.ID,
			Url:    t.URL,
			Title:  t.Title,
			Active: t.Active,
		})
	}
	return out
}

func toProtoWindows(windows []ui.Window) []*uiv1.Window {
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
			Bounds:  toProtoRect(w.Bounds),
			Monitor: toInt32(w.Monitor),
		})
	}
	return out
}

func toProtoElements(elements []ui.Element) []*uiv1.Element {
	if len(elements) == 0 {
		return nil
	}
	out := make([]*uiv1.Element, 0, len(elements))
	for _, e := range elements {
		out = append(out, &uiv1.Element{
			Ref:    e.Ref,
			Role:   e.Role,
			Name:   e.Name,
			Value:  e.Value,
			States: cloneStrings(e.States),
			Bounds: toProtoRect(e.Bounds),
		})
	}
	return out
}

func toProtoSnapshot(s ui.Snapshot) *uiv1.Snapshot {
	return &uiv1.Snapshot{
		Id:       s.ID,
		Url:      s.URL,
		Title:    s.Title,
		Elements: toProtoElements(s.Elements),
		Jpeg:     bytes.Clone(s.JPEG),
		Width:    toInt32(s.Width),
		Height:   toInt32(s.Height),
	}
}

func toProtoActResult(r ui.ActResult) *uiv1.ActResult {
	return &uiv1.ActResult{
		Completed:       toInt32(r.Completed),
		Interrupted:     r.Interrupted,
		InterruptReason: r.InterruptReason,
		EvalOutput:      r.EvalOutput,
		Snapshot:        toProtoSnapshot(r.Snapshot),
	}
}
