// Package wire converts UI domain values to and from duq.ui.v1 protobuf messages.
package wire

import (
	"bytes"
	"math"
	"slices"

	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/ui"
)

// ToInt32 converts n to int32, clamping values outside [math.MinInt32, math.MaxInt32].
func ToInt32(n int) int32 {
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	if n < math.MinInt32 {
		return math.MinInt32
	}
	return int32(n)
}

// ToProtoRect converts a non-zero ui.Rect to protobuf, returning nil for a zero Rect.
func ToProtoRect(r ui.Rect) *uiv1.Rect {
	if r == (ui.Rect{}) {
		return nil
	}
	return ToProtoOptRect(&r)
}

// ToProtoOptRect converts an optional *ui.Rect to protobuf, preserving a non-nil zero Rect.
func ToProtoOptRect(r *ui.Rect) *uiv1.Rect {
	if r == nil {
		return nil
	}
	return &uiv1.Rect{
		X: ToInt32(r.X),
		Y: ToInt32(r.Y),
		W: ToInt32(r.W),
		H: ToInt32(r.H),
	}
}

// FromProtoRect converts a protobuf Rect to ui.Rect, returning a zero Rect when r is nil.
func FromProtoRect(r *uiv1.Rect) ui.Rect {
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

// FromProtoOptRect converts an optional protobuf Rect to *ui.Rect, returning nil when r is nil.
func FromProtoOptRect(r *uiv1.Rect) *ui.Rect {
	if r == nil {
		return nil
	}
	out := FromProtoRect(r)
	return &out
}

// ToProtoTabsOp converts a domain ui.TabsOp to its protobuf TabsOp enum.
func ToProtoTabsOp(op ui.TabsOp) uiv1.TabsOp {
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

// FromProtoTabsOp converts a protobuf TabsOp enum to ui.TabsOp.
func FromProtoTabsOp(op uiv1.TabsOp) ui.TabsOp {
	switch op {
	case uiv1.TabsOp_TABS_OP_UNSPECIFIED:
		return ""
	case uiv1.TabsOp_TABS_OP_LIST:
		return ui.TabsList
	case uiv1.TabsOp_TABS_OP_OPEN:
		return ui.TabsOpen
	case uiv1.TabsOp_TABS_OP_ACTIVATE:
		return ui.TabsActivate
	case uiv1.TabsOp_TABS_OP_CLOSE:
		return ui.TabsClose
	default:
		return ""
	}
}

// ToProtoBrowserTabsRequest converts a domain TabsRequest to protobuf.
func ToProtoBrowserTabsRequest(req ui.TabsRequest) *uiv1.BrowserTabsRequest {
	return &uiv1.BrowserTabsRequest{
		RequestId:  req.RequestID,
		Op:         ToProtoTabsOp(req.Op),
		TabId:      req.TabID,
		Url:        req.URL,
		EndSession: req.EndSession,
	}
}

// FromProtoBrowserTabsRequest converts a protobuf BrowserTabsRequest to ui.TabsRequest.
func FromProtoBrowserTabsRequest(req *uiv1.BrowserTabsRequest) ui.TabsRequest {
	if req == nil {
		return ui.TabsRequest{}
	}
	return ui.TabsRequest{
		RequestID:  req.GetRequestId(),
		Op:         FromProtoTabsOp(req.GetOp()),
		TabID:      req.GetTabId(),
		URL:        req.GetUrl(),
		EndSession: req.GetEndSession(),
	}
}

// ToProtoTabs converts a slice of domain ui.Tab values to protobuf.
func ToProtoTabs(tabs []ui.Tab) []*uiv1.Tab {
	if len(tabs) == 0 {
		return nil
	}
	out := make([]*uiv1.Tab, len(tabs))
	for i, t := range tabs {
		out[i] = &uiv1.Tab{
			Id:     t.ID,
			Url:    t.URL,
			Title:  t.Title,
			Active: t.Active,
		}
	}
	return out
}

// FromProtoTabs converts a slice of protobuf Tab messages to domain ui.Tab values.
func FromProtoTabs(raw []*uiv1.Tab) []ui.Tab {
	if len(raw) == 0 {
		return nil
	}
	out := make([]ui.Tab, len(raw))
	for i, t := range raw {
		out[i] = ui.Tab{
			ID:     t.GetId(),
			URL:    t.GetUrl(),
			Title:  t.GetTitle(),
			Active: t.GetActive(),
		}
	}
	return out
}

// ToProtoBrowserSnapshotRequest converts a domain BrowserSnapshotRequest to protobuf.
func ToProtoBrowserSnapshotRequest(req ui.BrowserSnapshotRequest) *uiv1.BrowserSnapshotRequest {
	return &uiv1.BrowserSnapshotRequest{
		RequestId: req.RequestID,
		TabId:     req.TabID,
		Vision:    req.Vision,
		Marks:     req.Marks,
		MaxEdge:   ToInt32(req.MaxEdge),
	}
}

// FromProtoBrowserSnapshotRequest converts a protobuf BrowserSnapshotRequest to domain.
func FromProtoBrowserSnapshotRequest(req *uiv1.BrowserSnapshotRequest) ui.BrowserSnapshotRequest {
	if req == nil {
		return ui.BrowserSnapshotRequest{}
	}
	return ui.BrowserSnapshotRequest{
		RequestID: req.GetRequestId(),
		TabID:     req.GetTabId(),
		Vision:    req.GetVision(),
		Marks:     req.GetMarks(),
		MaxEdge:   int(req.GetMaxEdge()),
	}
}

// ToProtoActions converts a slice of domain ui.Action values to protobuf.
func ToProtoActions(steps []ui.Action) []*uiv1.Action {
	if len(steps) == 0 {
		return nil
	}
	out := make([]*uiv1.Action, len(steps))
	for i, a := range steps {
		out[i] = &uiv1.Action{
			Kind:      string(a.Kind),
			Ref:       a.Ref,
			X:         ToInt32(a.X),
			Y:         ToInt32(a.Y),
			HasXy:     a.HasXY,
			ToRef:     a.ToRef,
			ToX:       ToInt32(a.ToX),
			ToY:       ToInt32(a.ToY),
			HasToXy:   a.HasToXY,
			Text:      a.Text,
			Key:       a.Key,
			Modifiers: slices.Clone(a.Modifiers),
			DeltaX:    ToInt32(a.DeltaX),
			DeltaY:    ToInt32(a.DeltaY),
			TimeoutMs: ToInt32(a.TimeoutMs),
		}
	}
	return out
}

// FromProtoActions converts a slice of protobuf Action messages to domain ui.Action values.
func FromProtoActions(steps []*uiv1.Action) []ui.Action {
	if len(steps) == 0 {
		return nil
	}
	out := make([]ui.Action, len(steps))
	for i, a := range steps {
		out[i] = ui.Action{
			Kind:      ui.ActionKind(a.GetKind()),
			Ref:       a.GetRef(),
			X:         int(a.GetX()),
			Y:         int(a.GetY()),
			HasXY:     a.GetHasXy(),
			ToRef:     a.GetToRef(),
			ToX:       int(a.GetToX()),
			ToY:       int(a.GetToY()),
			HasToXY:   a.GetHasToXy(),
			Text:      a.GetText(),
			Key:       a.GetKey(),
			Modifiers: slices.Clone(a.GetModifiers()),
			DeltaX:    int(a.GetDeltaX()),
			DeltaY:    int(a.GetDeltaY()),
			TimeoutMs: int(a.GetTimeoutMs()),
		}
	}
	return out
}

// ToProtoBrowserActRequest converts a domain ActRequest to a protobuf BrowserActRequest.
func ToProtoBrowserActRequest(req ui.ActRequest) *uiv1.BrowserActRequest {
	return &uiv1.BrowserActRequest{
		RequestId:  req.RequestID,
		TabId:      req.TabID,
		SnapshotId: req.SnapshotID,
		Steps:      ToProtoActions(req.Steps),
		Vision:     req.Vision,
		Marks:      req.Marks,
		MaxEdge:    ToInt32(req.MaxEdge),
	}
}

// FromProtoBrowserActRequest converts a protobuf BrowserActRequest to a domain ActRequest.
func FromProtoBrowserActRequest(req *uiv1.BrowserActRequest) ui.ActRequest {
	if req == nil {
		return ui.ActRequest{}
	}
	return ui.ActRequest{
		RequestID:  req.GetRequestId(),
		TabID:      req.GetTabId(),
		SnapshotID: req.GetSnapshotId(),
		Steps:      FromProtoActions(req.GetSteps()),
		Vision:     req.GetVision(),
		Marks:      req.GetMarks(),
		MaxEdge:    int(req.GetMaxEdge()),
	}
}

// ToProtoScreenWindowsRequest converts a domain WindowsRequest to protobuf.
func ToProtoScreenWindowsRequest(req ui.WindowsRequest) *uiv1.ScreenWindowsRequest {
	return &uiv1.ScreenWindowsRequest{
		RequestId:      req.RequestID,
		FocusWindowId:  req.FocusWindowID,
		CloseWindowIds: slices.Clone(req.CloseWindowIDs),
		EndSession:     req.EndSession,
	}
}

// FromProtoScreenWindowsRequest converts a protobuf ScreenWindowsRequest to domain.
func FromProtoScreenWindowsRequest(req *uiv1.ScreenWindowsRequest) ui.WindowsRequest {
	if req == nil {
		return ui.WindowsRequest{}
	}
	return ui.WindowsRequest{
		RequestID:      req.GetRequestId(),
		FocusWindowID:  req.GetFocusWindowId(),
		CloseWindowIDs: slices.Clone(req.GetCloseWindowIds()),
		EndSession:     req.GetEndSession(),
	}
}

// ToProtoWindows converts a slice of domain ui.Window values to protobuf.
func ToProtoWindows(windows []ui.Window) []*uiv1.Window {
	if len(windows) == 0 {
		return nil
	}
	out := make([]*uiv1.Window, len(windows))
	for i, w := range windows {
		out[i] = &uiv1.Window{
			Id:      w.ID,
			Title:   w.Title,
			App:     w.App,
			Focused: w.Focused,
			Bounds:  ToProtoRect(w.Bounds),
			Monitor: ToInt32(w.Monitor),
		}
	}
	return out
}

// FromProtoWindows converts a slice of protobuf Window messages to domain ui.Window values.
func FromProtoWindows(raw []*uiv1.Window) []ui.Window {
	if len(raw) == 0 {
		return nil
	}
	out := make([]ui.Window, len(raw))
	for i, w := range raw {
		out[i] = ui.Window{
			ID:      w.GetId(),
			Title:   w.GetTitle(),
			App:     w.GetApp(),
			Focused: w.GetFocused(),
			Bounds:  FromProtoRect(w.GetBounds()),
			Monitor: int(w.GetMonitor()),
		}
	}
	return out
}

// ToProtoScreenSnapshotRequest converts a domain ScreenSnapshotRequest to protobuf.
func ToProtoScreenSnapshotRequest(req ui.ScreenSnapshotRequest) *uiv1.ScreenSnapshotRequest {
	return &uiv1.ScreenSnapshotRequest{
		RequestId: req.RequestID,
		WindowId:  req.WindowID,
		Vision:    req.Vision,
		Marks:     req.Marks,
		Crop:      ToProtoOptRect(req.Crop),
		MaxEdge:   ToInt32(req.MaxEdge),
	}
}

// FromProtoScreenSnapshotRequest converts a protobuf ScreenSnapshotRequest to domain.
func FromProtoScreenSnapshotRequest(req *uiv1.ScreenSnapshotRequest) ui.ScreenSnapshotRequest {
	if req == nil {
		return ui.ScreenSnapshotRequest{}
	}
	return ui.ScreenSnapshotRequest{
		RequestID: req.GetRequestId(),
		WindowID:  req.GetWindowId(),
		Vision:    req.GetVision(),
		Marks:     req.GetMarks(),
		Crop:      FromProtoOptRect(req.GetCrop()),
		MaxEdge:   int(req.GetMaxEdge()),
	}
}

// ToProtoScreenActRequest converts a domain ActRequest to a protobuf ScreenActRequest.
func ToProtoScreenActRequest(req ui.ActRequest) *uiv1.ScreenActRequest {
	return &uiv1.ScreenActRequest{
		RequestId:  req.RequestID,
		WindowId:   req.WindowID,
		SnapshotId: req.SnapshotID,
		Steps:      ToProtoActions(req.Steps),
		Vision:     req.Vision,
		Marks:      req.Marks,
		MaxEdge:    ToInt32(req.MaxEdge),
	}
}

// FromProtoScreenActRequest converts a protobuf ScreenActRequest to a domain ActRequest.
func FromProtoScreenActRequest(req *uiv1.ScreenActRequest) ui.ActRequest {
	if req == nil {
		return ui.ActRequest{}
	}
	return ui.ActRequest{
		RequestID:  req.GetRequestId(),
		WindowID:   req.GetWindowId(),
		SnapshotID: req.GetSnapshotId(),
		Steps:      FromProtoActions(req.GetSteps()),
		Vision:     req.GetVision(),
		Marks:      req.GetMarks(),
		MaxEdge:    int(req.GetMaxEdge()),
	}
}

// ToProtoSnapshot converts a domain ui.Snapshot to protobuf, cloning element states and JPEG bytes.
func ToProtoSnapshot(s ui.Snapshot) *uiv1.Snapshot {
	var elements []*uiv1.Element
	if len(s.Elements) > 0 {
		elements = make([]*uiv1.Element, len(s.Elements))
		for i, el := range s.Elements {
			elements[i] = &uiv1.Element{
				Ref:    el.Ref,
				Role:   el.Role,
				Name:   el.Name,
				Value:  el.Value,
				States: slices.Clone(el.States),
				Bounds: ToProtoRect(el.Bounds),
			}
		}
	}
	return &uiv1.Snapshot{
		Id:       s.ID,
		Url:      s.URL,
		Title:    s.Title,
		Elements: elements,
		Jpeg:     bytes.Clone(s.JPEG),
		Width:    ToInt32(s.Width),
		Height:   ToInt32(s.Height),
	}
}

// FromProtoSnapshot converts a protobuf Snapshot to ui.Snapshot, cloning element states and JPEG bytes.
func FromProtoSnapshot(s *uiv1.Snapshot) ui.Snapshot {
	if s == nil {
		return ui.Snapshot{}
	}
	raw := s.GetElements()
	var elements []ui.Element
	if len(raw) > 0 {
		elements = make([]ui.Element, len(raw))
		for i, el := range raw {
			elements[i] = ui.Element{
				Ref:    el.GetRef(),
				Role:   el.GetRole(),
				Name:   el.GetName(),
				Value:  el.GetValue(),
				States: slices.Clone(el.GetStates()),
				Bounds: FromProtoRect(el.GetBounds()),
			}
		}
	}
	return ui.Snapshot{
		ID:       s.GetId(),
		URL:      s.GetUrl(),
		Title:    s.GetTitle(),
		Elements: elements,
		JPEG:     bytes.Clone(s.GetJpeg()),
		Width:    int(s.GetWidth()),
		Height:   int(s.GetHeight()),
	}
}

// ToProtoActResult converts a domain ui.ActResult to protobuf.
func ToProtoActResult(r ui.ActResult) *uiv1.ActResult {
	return &uiv1.ActResult{
		Completed:       ToInt32(r.Completed),
		Interrupted:     r.Interrupted,
		InterruptReason: r.InterruptReason,
		EvalOutput:      r.EvalOutput,
		Snapshot:        ToProtoSnapshot(r.Snapshot),
		Error:           r.Error,
	}
}

// FromProtoActResult converts a protobuf ActResult to ui.ActResult, returning a zero value when r is nil.
func FromProtoActResult(r *uiv1.ActResult) ui.ActResult {
	if r == nil {
		return ui.ActResult{}
	}
	return ui.ActResult{
		Completed:       int(r.GetCompleted()),
		Interrupted:     r.GetInterrupted(),
		InterruptReason: r.GetInterruptReason(),
		EvalOutput:      r.GetEvalOutput(),
		Snapshot:        FromProtoSnapshot(r.GetSnapshot()),
		Error:           r.GetError(),
	}
}
