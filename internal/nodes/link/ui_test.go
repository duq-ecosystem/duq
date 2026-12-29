package link

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jhump/grpctunnel"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/tunnel"
	"github.com/duq-ecosystem/duq/internal/ui"
)

type fakeUINode struct {
	nodev1.UnimplementedNodeServiceServer

	browserTabsReq     *uiv1.BrowserTabsRequest
	browserSnapshotReq *uiv1.BrowserSnapshotRequest
	browserActReq      *uiv1.BrowserActRequest
	screenWindowsReq   *uiv1.ScreenWindowsRequest
	screenSnapshotReq  *uiv1.ScreenSnapshotRequest
	screenActReq       *uiv1.ScreenActRequest

	tabsResp        *uiv1.BrowserTabsResponse
	browserSnapResp *uiv1.Snapshot
	browserActResp  *uiv1.ActResult
	windowsResp     *uiv1.ScreenWindowsResponse
	screenSnapResp  *uiv1.Snapshot
	screenActResp   *uiv1.ActResult
	browserErr      error
	screenErr       error
}

func (f *fakeUINode) Accepted(context.Context, *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	return &nodev1.AcceptedResponse{}, nil
}

func (f *fakeUINode) BrowserTabs(_ context.Context, req *uiv1.BrowserTabsRequest) (*uiv1.BrowserTabsResponse, error) {
	f.browserTabsReq = req
	if f.browserErr != nil {
		return nil, f.browserErr
	}
	return f.tabsResp, nil
}

func (f *fakeUINode) BrowserSnapshot(_ context.Context, req *uiv1.BrowserSnapshotRequest) (*uiv1.Snapshot, error) {
	f.browserSnapshotReq = req
	if f.browserErr != nil {
		return nil, f.browserErr
	}
	return f.browserSnapResp, nil
}

func (f *fakeUINode) BrowserAct(_ context.Context, req *uiv1.BrowserActRequest) (*uiv1.ActResult, error) {
	f.browserActReq = req
	if f.browserErr != nil {
		return nil, f.browserErr
	}
	return f.browserActResp, nil
}

func (f *fakeUINode) ScreenWindows(_ context.Context, req *uiv1.ScreenWindowsRequest) (*uiv1.ScreenWindowsResponse, error) {
	f.screenWindowsReq = req
	if f.screenErr != nil {
		return nil, f.screenErr
	}
	return f.windowsResp, nil
}

func (f *fakeUINode) ScreenSnapshot(_ context.Context, req *uiv1.ScreenSnapshotRequest) (*uiv1.Snapshot, error) {
	f.screenSnapshotReq = req
	if f.screenErr != nil {
		return nil, f.screenErr
	}
	return f.screenSnapResp, nil
}

func (f *fakeUINode) ScreenAct(_ context.Context, req *uiv1.ScreenActRequest) (*uiv1.ActResult, error) {
	f.screenActReq = req
	if f.screenErr != nil {
		return nil, f.screenErr
	}
	return f.screenActResp, nil
}

func connectFakeUINode(t *testing.T, svc nodev1.NodeServiceServer) (core, nodes.Name) {
	t.Helper()
	c := newCore(t, nil)
	ctx, cancel := context.WithCancel(metadata.NewOutgoingContext(t.Context(), metadata.Pairs(
		tunnel.NameHeader, "alpha",
		tunnel.KeyHeader, tunnel.KeyScheme+alphaKey,
	)))
	rev := grpctunnel.NewReverseTunnelServer(c.stub)
	nodev1.RegisterNodeServiceServer(rev, svc)
	done := make(chan error, 1)
	go func() {
		_, err := rev.Serve(ctx)
		done <- err
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) && status.Code(err) != codes.Canceled {
			t.Errorf("rev.Serve: %v", err)
		}
	})
	for !c.link.Connected()["alpha"] {
		if t.Context().Err() != nil {
			t.Fatal("timeout waiting for alpha tunnel")
		}
	}
	return c, nodestest.Name(t, "alpha")
}

func TestLinkUIAllRPCs(t *testing.T) {
	t.Parallel()

	sampleSnap := &uiv1.Snapshot{
		Id:     "snap-1",
		Url:    "https://example.com",
		Title:  "Example",
		Jpeg:   []byte{0xff, 0xd8, 0xff},
		Width:  1280,
		Height: 720,
		Elements: []*uiv1.Element{
			{
				Ref:    "@e1",
				Role:   "button",
				Name:   "Submit",
				Value:  "go",
				States: []string{"enabled", "focused"},
				Bounds: &uiv1.Rect{X: 10, Y: 20, W: 100, H: 40},
			},
		},
	}

	svc := &fakeUINode{
		tabsResp: &uiv1.BrowserTabsResponse{
			Tabs: []*uiv1.Tab{
				{Id: "t1", Url: "https://example.com", Title: "Example", Active: true},
			},
		},
		browserSnapResp: sampleSnap,
		browserActResp: &uiv1.ActResult{
			Completed:       2,
			Interrupted:     true,
			InterruptReason: "dialog opened",
			EvalOutput:      "42",
			Snapshot:        sampleSnap,
		},
		windowsResp: &uiv1.ScreenWindowsResponse{
			Windows: []*uiv1.Window{
				{
					Id:      "w1",
					Title:   "Editor",
					App:     "code",
					Focused: true,
					Bounds:  &uiv1.Rect{X: 0, Y: 0, W: 1920, H: 1080},
					Monitor: 1,
				},
			},
		},
		screenSnapResp: sampleSnap,
		screenActResp: &uiv1.ActResult{
			Completed:       1,
			Interrupted:     true,
			InterruptReason: "mouse takeover",
			Snapshot:        sampleSnap,
		},
	}

	c, alpha := connectFakeUINode(t, svc)

	tabs, err := c.link.BrowserTabs(t.Context(), alpha, ui.TabsRequest{
		RequestID: "req-tabs",
		Op:        ui.TabsOpen,
		TabID:     "t0",
		URL:       "https://example.com",
	})
	if err != nil || len(tabs) != 1 || tabs[0].ID != "t1" || !tabs[0].Active {
		t.Fatalf("BrowserTabs() = (%+v, %v)", tabs, err)
	}
	if svc.browserTabsReq.GetOp() != uiv1.TabsOp_TABS_OP_OPEN || svc.browserTabsReq.GetRequestId() != "req-tabs" {
		t.Fatalf("BrowserTabs wire req = %+v", svc.browserTabsReq)
	}

	bs, err := c.link.BrowserSnapshot(t.Context(), alpha, ui.BrowserSnapshotRequest{
		RequestID: "req-bs",
		TabID:     "t1",
		Vision:    true,
		Marks:     true,
		MaxEdge:   1024,
	})
	if err != nil || bs.ID != "snap-1" || !bytes.Equal(bs.JPEG, []byte{0xff, 0xd8, 0xff}) ||
		bs.Width != 1280 || bs.Height != 720 || len(bs.Elements) != 1 ||
		bs.Elements[0].Bounds != (ui.Rect{X: 10, Y: 20, W: 100, H: 40}) ||
		!slices.Equal(bs.Elements[0].States, []string{"enabled", "focused"}) {
		t.Fatalf("BrowserSnapshot() = (%+v, %v)", bs, err)
	}
	if !svc.browserSnapshotReq.GetVision() || !svc.browserSnapshotReq.GetMarks() || svc.browserSnapshotReq.GetMaxEdge() != 1024 {
		t.Fatalf("BrowserSnapshot wire req = %+v", svc.browserSnapshotReq)
	}

	actSteps := []ui.Action{
		{
			Kind:      ui.ActionDrag,
			Ref:       "@e1",
			X:         15,
			Y:         25,
			HasXY:     true,
			ToRef:     "@e2",
			ToX:       200,
			ToY:       300,
			HasToXY:   true,
			Text:      "hi",
			Key:       "Enter",
			Modifiers: []string{"Ctrl", "Shift"},
			DeltaX:    -10,
			DeltaY:    40,
			TimeoutMs: 500,
		},
	}
	ba, err := c.link.BrowserAct(t.Context(), alpha, ui.ActRequest{
		RequestID:  "req-ba",
		TabID:      "t1",
		SnapshotID: "snap-1",
		Steps:      actSteps,
		Vision:     true,
		Marks:      true,
		MaxEdge:    800,
	})
	if err != nil || ba.Completed != 2 || !ba.Interrupted || ba.InterruptReason != "dialog opened" || ba.EvalOutput != "42" || ba.Snapshot.ID != "snap-1" {
		t.Fatalf("BrowserAct() = (%+v, %v)", ba, err)
	}
	wireStep := svc.browserActReq.GetSteps()[0]
	if wireStep.GetKind() != "drag" || !wireStep.GetHasXy() || !wireStep.GetHasToXy() ||
		wireStep.GetToRef() != "@e2" || wireStep.GetToX() != 200 || wireStep.GetToY() != 300 ||
		wireStep.GetText() != "hi" || wireStep.GetKey() != "Enter" ||
		!slices.Equal(wireStep.GetModifiers(), []string{"Ctrl", "Shift"}) ||
		wireStep.GetDeltaX() != -10 || wireStep.GetDeltaY() != 40 || wireStep.GetTimeoutMs() != 500 {
		t.Fatalf("BrowserAct wire step = %+v", wireStep)
	}

	wins, err := c.link.ScreenWindows(t.Context(), alpha, ui.WindowsRequest{
		RequestID:     "req-sw",
		FocusWindowID: "w1",
	})
	if err != nil || len(wins) != 1 || wins[0].ID != "w1" || wins[0].App != "code" || !wins[0].Focused ||
		wins[0].Monitor != 1 || wins[0].Bounds != (ui.Rect{X: 0, Y: 0, W: 1920, H: 1080}) {
		t.Fatalf("ScreenWindows() = (%+v, %v)", wins, err)
	}
	if svc.screenWindowsReq.GetFocusWindowId() != "w1" {
		t.Fatalf("ScreenWindows wire req = %+v", svc.screenWindowsReq)
	}

	ss, err := c.link.ScreenSnapshot(t.Context(), alpha, ui.ScreenSnapshotRequest{
		RequestID: "req-ss",
		WindowID:  "w1",
		Vision:    true,
		Marks:     true,
		Crop:      &ui.Rect{X: 1, Y: 2, W: 300, H: 400},
		MaxEdge:   1600,
	})
	if err != nil || ss.ID != "snap-1" {
		t.Fatalf("ScreenSnapshot() = (%+v, %v)", ss, err)
	}
	if crop := svc.screenSnapshotReq.GetCrop(); crop == nil || crop.GetX() != 1 || crop.GetY() != 2 || crop.GetW() != 300 || crop.GetH() != 400 {
		t.Fatalf("ScreenSnapshot wire crop = %+v", crop)
	}

	sa, err := c.link.ScreenAct(t.Context(), alpha, ui.ActRequest{
		RequestID:  "req-sa",
		WindowID:   "w1",
		SnapshotID: "snap-1",
		Steps:      actSteps,
		Vision:     true,
		Marks:      false,
		MaxEdge:    1000,
	})
	if err != nil || sa.Completed != 1 || !sa.Interrupted || sa.InterruptReason != "mouse takeover" {
		t.Fatalf("ScreenAct() = (%+v, %v)", sa, err)
	}
	if svc.screenActReq.GetWindowId() != "w1" || len(svc.screenActReq.GetSteps()) != 1 {
		t.Fatalf("ScreenAct wire req = %+v", svc.screenActReq)
	}
}

func TestLinkUIErrorsAndTabsOps(t *testing.T) {
	t.Parallel()

	t.Run("disconnected_node", func(t *testing.T) {
		t.Parallel()
		c := newCore(t, nil)
		alpha := nodestest.Name(t, "alpha")
		for _, err := range []error{
			func() error { _, e := c.link.BrowserTabs(t.Context(), alpha, ui.TabsRequest{}); return e }(),
			func() error {
				_, e := c.link.BrowserSnapshot(t.Context(), alpha, ui.BrowserSnapshotRequest{})
				return e
			}(),
			func() error { _, e := c.link.BrowserAct(t.Context(), alpha, ui.ActRequest{}); return e }(),
			func() error { _, e := c.link.ScreenWindows(t.Context(), alpha, ui.WindowsRequest{}); return e }(),
			func() error { _, e := c.link.ScreenSnapshot(t.Context(), alpha, ui.ScreenSnapshotRequest{}); return e }(),
			func() error { _, e := c.link.ScreenAct(t.Context(), alpha, ui.ActRequest{}); return e }(),
		} {
			if !errors.Is(err, nodes.ErrNotConnected) {
				t.Errorf("err = %v, want nodes.ErrNotConnected", err)
			}
		}
	})

	t.Run("status_error_mapping", func(t *testing.T) {
		t.Parallel()
		svc := &fakeUINode{}
		c, alpha := connectFakeUINode(t, svc)

		svc.browserErr = status.Error(codes.FailedPrecondition, "no chromium")
		_, err := c.link.BrowserTabs(t.Context(), alpha, ui.TabsRequest{})
		var remote *nodes.RemoteError
		if !errors.Is(err, ui.ErrUnavailable) || !errors.As(err, &remote) || !strings.Contains(remote.Cause, "no chromium") {
			t.Fatalf("BrowserTabs(FailedPrecondition) = %v, want ui.ErrUnavailable + *nodes.RemoteError", err)
		}

		svc.screenErr = status.Error(codes.Unimplemented, "method ScreenWindows not implemented")
		_, err = c.link.ScreenWindows(t.Context(), alpha, ui.WindowsRequest{})
		remote = nil
		if !errors.Is(err, ui.ErrUnavailable) || !errors.As(err, &remote) ||
			!strings.Contains(remote.Cause, "screen capability is not supported by this node (upgrade duq-node)") {
			t.Fatalf("ScreenWindows(Unimplemented) = %v, want ui.ErrUnavailable + upgrade message", err)
		}

		svc.browserErr = status.Error(codes.Canceled, "tunnel closed")
		if _, err := c.link.BrowserSnapshot(t.Context(), alpha, ui.BrowserSnapshotRequest{}); !errors.Is(err, nodes.ErrDisconnected) {
			t.Fatalf("BrowserSnapshot(Canceled) = %v, want nodes.ErrDisconnected", err)
		}

		svc.screenErr = status.Error(codes.DeadlineExceeded, "timed out")
		remote = nil
		if _, err := c.link.ScreenAct(t.Context(), alpha, ui.ActRequest{}); !errors.As(err, &remote) || !strings.Contains(remote.Cause, "timed out") {
			t.Fatalf("ScreenAct(DeadlineExceeded) = %v, want *nodes.RemoteError", err)
		}
	})

	t.Run("canceled_context", func(t *testing.T) {
		t.Parallel()
		svc := &fakeUINode{}
		c, alpha := connectFakeUINode(t, svc)
		canceled, cancel := context.WithCancel(t.Context())
		cancel()

		for _, err := range []error{
			func() error { _, e := c.link.BrowserTabs(canceled, alpha, ui.TabsRequest{}); return e }(),
			func() error { _, e := c.link.BrowserSnapshot(canceled, alpha, ui.BrowserSnapshotRequest{}); return e }(),
			func() error { _, e := c.link.BrowserAct(canceled, alpha, ui.ActRequest{}); return e }(),
			func() error { _, e := c.link.ScreenWindows(canceled, alpha, ui.WindowsRequest{}); return e }(),
			func() error { _, e := c.link.ScreenSnapshot(canceled, alpha, ui.ScreenSnapshotRequest{}); return e }(),
			func() error { _, e := c.link.ScreenAct(canceled, alpha, ui.ActRequest{}); return e }(),
		} {
			if !errors.Is(err, context.Canceled) {
				t.Errorf("err = %v, want context.Canceled", err)
			}
		}
	})

	t.Run("tabs_op_mapping", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			in   ui.TabsOp
			want uiv1.TabsOp
		}{
			{in: ui.TabsList, want: uiv1.TabsOp_TABS_OP_LIST},
			{in: ui.TabsOpen, want: uiv1.TabsOp_TABS_OP_OPEN},
			{in: ui.TabsActivate, want: uiv1.TabsOp_TABS_OP_ACTIVATE},
			{in: ui.TabsClose, want: uiv1.TabsOp_TABS_OP_CLOSE},
			{in: "", want: uiv1.TabsOp_TABS_OP_UNSPECIFIED},
		} {
			if got := toProtoTabsOp(tc.in); got != tc.want {
				t.Errorf("toProtoTabsOp(%q) = %v, want %v", tc.in, got, tc.want)
			}
		}
	})
}
