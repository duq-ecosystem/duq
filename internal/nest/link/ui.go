package link

import (
	"bytes"
	"context"
	"fmt"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/ui"
)

var (
	_ nest.Browser = (*Link)(nil)
	_ nest.Screen  = (*Link)(nil)
)

// BrowserTabs lists, opens, activates, or closes tabs in the connected nest's browser.
func (l *Link) BrowserTabs(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
	client, err := l.client(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := client.BrowserTabs(ctx, &uiv1.BrowserTabsRequest{
		RequestId: req.RequestID,
		Op:        protoTabsOp(req.Op),
		TabId:     req.TabID,
		Url:       req.URL,
	})
	if err != nil {
		return nil, uiAnswered(ctx, "browser", err)
	}
	return domainTabs(resp.GetTabs()), nil
}

// BrowserSnapshot captures the accessibility tree and optional JPEG frame of a browser tab on the nest.
func (l *Link) BrowserSnapshot(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
	client, err := l.client(ctx)
	if err != nil {
		return ui.Snapshot{}, err
	}
	resp, err := client.BrowserSnapshot(ctx, &uiv1.BrowserSnapshotRequest{
		RequestId: req.RequestID,
		TabId:     req.TabID,
		Vision:    req.Vision,
		Marks:     req.Marks,
		MaxEdge:   clampInt32(req.MaxEdge),
	})
	if err != nil {
		return ui.Snapshot{}, uiAnswered(ctx, "browser", err)
	}
	return domainSnapshot(resp), nil
}

// BrowserAct runs a batch of browser UI actions on the nest and returns the updated snapshot.
func (l *Link) BrowserAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	client, err := l.client(ctx)
	if err != nil {
		return ui.ActResult{}, err
	}
	resp, err := client.BrowserAct(ctx, &uiv1.BrowserActRequest{
		RequestId:  req.RequestID,
		TabId:      req.TabID,
		SnapshotId: req.SnapshotID,
		Steps:      protoActions(req.Steps),
		Vision:     req.Vision,
		Marks:      req.Marks,
		MaxEdge:    clampInt32(req.MaxEdge),
	})
	if err != nil {
		return ui.ActResult{}, uiAnswered(ctx, "browser", err)
	}
	return domainActResult(resp), nil
}

// ScreenWindows lists open desktop windows on the connected nest, optionally focusing one.
func (l *Link) ScreenWindows(ctx context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
	client, err := l.client(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := client.ScreenWindows(ctx, &uiv1.ScreenWindowsRequest{
		RequestId:     req.RequestID,
		FocusWindowId: req.FocusWindowID,
	})
	if err != nil {
		return nil, uiAnswered(ctx, "screen", err)
	}
	return domainWindows(resp.GetWindows()), nil
}

// ScreenSnapshot captures the desktop UI tree and optional JPEG frame of a window or screen region on the nest.
func (l *Link) ScreenSnapshot(ctx context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
	client, err := l.client(ctx)
	if err != nil {
		return ui.Snapshot{}, err
	}
	resp, err := client.ScreenSnapshot(ctx, &uiv1.ScreenSnapshotRequest{
		RequestId: req.RequestID,
		WindowId:  req.WindowID,
		Vision:    req.Vision,
		Marks:     req.Marks,
		Crop:      protoOptRect(req.Crop),
		MaxEdge:   clampInt32(req.MaxEdge),
	})
	if err != nil {
		return ui.Snapshot{}, uiAnswered(ctx, "screen", err)
	}
	return domainSnapshot(resp), nil
}

// ScreenAct runs a batch of desktop GUI actions on the nest and returns the updated snapshot.
func (l *Link) ScreenAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	client, err := l.client(ctx)
	if err != nil {
		return ui.ActResult{}, err
	}
	resp, err := client.ScreenAct(ctx, &uiv1.ScreenActRequest{
		RequestId:  req.RequestID,
		WindowId:   req.WindowID,
		SnapshotId: req.SnapshotID,
		Steps:      protoActions(req.Steps),
		Vision:     req.Vision,
		Marks:      req.Marks,
		MaxEdge:    clampInt32(req.MaxEdge),
	})
	if err != nil {
		return ui.ActResult{}, uiAnswered(ctx, "screen", err)
	}
	return domainActResult(resp), nil
}

func uiAnswered(ctx context.Context, capability string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s, ok := status.FromError(err)
	if !ok {
		return err
	}
	code := s.Code()
	if code == codes.Unavailable || code == codes.Canceled {
		return nest.ErrNotConnected
	}
	if code == codes.FailedPrecondition {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, &nest.RemoteError{Cause: s.Message()})
	}
	if code == codes.Unimplemented {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, &nest.RemoteError{
			Cause: fmt.Sprintf("%s capability is not supported by nest: %s", capability, s.Message()),
		})
	}
	return &nest.RemoteError{Cause: s.Message()}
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

func protoTabsOp(op ui.TabsOp) uiv1.TabsOp {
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

func protoRect(r ui.Rect) *uiv1.Rect {
	return &uiv1.Rect{
		X: clampInt32(r.X),
		Y: clampInt32(r.Y),
		W: clampInt32(r.W),
		H: clampInt32(r.H),
	}
}

func protoOptRect(r *ui.Rect) *uiv1.Rect {
	if r == nil {
		return nil
	}
	return protoRect(*r)
}

func protoActions(steps []ui.Action) []*uiv1.Action {
	if len(steps) == 0 {
		return nil
	}
	out := make([]*uiv1.Action, 0, len(steps))
	for _, step := range steps {
		out = append(out, &uiv1.Action{
			Kind:      string(step.Kind),
			Ref:       step.Ref,
			X:         clampInt32(step.X),
			Y:         clampInt32(step.Y),
			HasXy:     step.HasXY,
			ToRef:     step.ToRef,
			ToX:       clampInt32(step.ToX),
			ToY:       clampInt32(step.ToY),
			HasToXy:   step.HasToXY,
			Text:      step.Text,
			Key:       step.Key,
			Modifiers: slices.Clone(step.Modifiers),
			DeltaX:    clampInt32(step.DeltaX),
			DeltaY:    clampInt32(step.DeltaY),
			TimeoutMs: clampInt32(step.TimeoutMs),
		})
	}
	return out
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

func domainTabs(raw []*uiv1.Tab) []ui.Tab {
	if len(raw) == 0 {
		return nil
	}
	out := make([]ui.Tab, 0, len(raw))
	for _, t := range raw {
		out = append(out, ui.Tab{
			ID:     t.GetId(),
			URL:    t.GetUrl(),
			Title:  t.GetTitle(),
			Active: t.GetActive(),
		})
	}
	return out
}

func domainWindows(raw []*uiv1.Window) []ui.Window {
	if len(raw) == 0 {
		return nil
	}
	out := make([]ui.Window, 0, len(raw))
	for _, w := range raw {
		out = append(out, ui.Window{
			ID:      w.GetId(),
			Title:   w.GetTitle(),
			App:     w.GetApp(),
			Focused: w.GetFocused(),
			Bounds:  domainRect(w.GetBounds()),
			Monitor: int(w.GetMonitor()),
		})
	}
	return out
}

func domainSnapshot(s *uiv1.Snapshot) ui.Snapshot {
	if s == nil {
		return ui.Snapshot{}
	}
	var elems []ui.Element
	if raw := s.GetElements(); len(raw) > 0 {
		elems = make([]ui.Element, 0, len(raw))
		for _, el := range raw {
			elems = append(elems, ui.Element{
				Ref:    el.GetRef(),
				Role:   el.GetRole(),
				Name:   el.GetName(),
				Value:  el.GetValue(),
				States: slices.Clone(el.GetStates()),
				Bounds: domainRect(el.GetBounds()),
			})
		}
	}
	return ui.Snapshot{
		ID:       s.GetId(),
		URL:      s.GetUrl(),
		Title:    s.GetTitle(),
		Elements: elems,
		JPEG:     bytes.Clone(s.GetJpeg()),
		Width:    int(s.GetWidth()),
		Height:   int(s.GetHeight()),
	}
}

func domainActResult(r *uiv1.ActResult) ui.ActResult {
	if r == nil {
		return ui.ActResult{}
	}
	return ui.ActResult{
		Completed:       int(r.GetCompleted()),
		Interrupted:     r.GetInterrupted(),
		InterruptReason: r.GetInterruptReason(),
		EvalOutput:      r.GetEvalOutput(),
		Snapshot:        domainSnapshot(r.GetSnapshot()),
	}
}
