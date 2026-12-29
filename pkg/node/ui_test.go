package node_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/ui"
	"github.com/duq-ecosystem/duq/pkg/node"
)

type fakeBrowserRunner struct {
	tabsReqs []ui.TabsRequest
	snapReqs []ui.BrowserSnapshotRequest
	actReqs  []ui.ActRequest

	tabs    []ui.Tab
	snap    ui.Snapshot
	somSnap ui.Snapshot
	actRes  ui.ActResult
	tabsErr error
	snapErr error
	actErr  error
}

func (f *fakeBrowserRunner) BrowserTabs(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
	f.tabsReqs = append(f.tabsReqs, req)
	if f.tabsErr != nil {
		return nil, f.tabsErr
	}
	return f.tabs, nil
}

func (f *fakeBrowserRunner) BrowserSnapshot(_ context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
	f.snapReqs = append(f.snapReqs, req)
	if f.snapErr != nil {
		return ui.Snapshot{}, f.snapErr
	}
	if req.Vision {
		return f.somSnap, nil
	}
	return f.snap, nil
}

func (f *fakeBrowserRunner) BrowserAct(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
	f.actReqs = append(f.actReqs, req)
	if f.actErr != nil {
		return f.actRes, f.actErr
	}
	return f.actRes, nil
}

type fakeScreenRunner struct {
	windowsReqs []ui.WindowsRequest
	snapReqs    []ui.ScreenSnapshotRequest
	actReqs     []ui.ActRequest

	windows    []ui.Window
	fullSnap   ui.Snapshot
	cropSnap   ui.Snapshot
	actRes     ui.ActResult
	windowsErr error
	snapErr    error
	actErr     error
}

func (f *fakeScreenRunner) ScreenWindows(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
	f.windowsReqs = append(f.windowsReqs, req)
	if f.windowsErr != nil {
		return nil, f.windowsErr
	}
	return f.windows, nil
}

func (f *fakeScreenRunner) ScreenSnapshot(_ context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
	f.snapReqs = append(f.snapReqs, req)
	if f.snapErr != nil {
		return ui.Snapshot{}, f.snapErr
	}
	if req.Crop != nil {
		return f.cropSnap, nil
	}
	return f.fullSnap, nil
}

func (f *fakeScreenRunner) ScreenAct(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
	f.actReqs = append(f.actReqs, req)
	if f.actErr != nil {
		return f.actRes, f.actErr
	}
	return f.actRes, nil
}

func startUITestNode(t *testing.T, nodeName string, browser node.BrowserRunner, screen node.ScreenRunner) (*link.Link, nodes.Name) {
	t.Helper()
	keys := secretstest.New()
	key := mustKey(t, strings.Repeat("e7", 32))
	if err := keys.Put(t.Context(), secrets.Node(nodeName), key.Hash()); err != nil {
		t.Fatal(err)
	}
	c := newIdleCore()
	l := link.New(keys, slog.New(slog.DiscardHandler))
	desc, impl := l.Service()
	c.serve(t, l.Authenticate, desc, impl)

	ready := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	conn := dialCoreConn(t, c)
	n := nodestest.Name(t, nodeName)
	go func() {
		done <- node.Run(ctx, conn, node.Node{
			Name:      node.FromNodesName(n),
			Revision:  "test",
			Log:       slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error { ready <- struct{}{}; return nil },
			Browser:   browser,
			Screen:    screen,
		}, node.FromNodesKey(key))
	}()
	<-ready
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("node %s Run: %v", nodeName, err)
		}
	})
	return l, n
}

func startDirectUIService(t *testing.T, browser node.BrowserRunner, screen node.ScreenRunner) nodev1.NodeServiceClient {
	t.Helper()
	srv := grpc.NewServer()
	nodev1.RegisterNodeServiceServer(srv, node.NewUIServiceForTest(browser, screen, slog.New(slog.DiscardHandler)))
	c := newIdleCore()
	go func() {
		if err := srv.Serve(c.listener.Load()); err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()
	t.Cleanup(srv.Stop)
	return nodev1.NewNodeServiceClient(dialCoreConn(t, c))
}

// Pipeline: Browser RPCs round-trip over node and nest reverse tunnels and enforce library isolation
func TestPipelineBrowserRPCsRoundTripOverNodeAndNestReverseTunnelsAndEnforceLibraryIsolation(t *testing.T) {
	t.Parallel()

	somJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}
	runner := &fakeBrowserRunner{
		tabs: []ui.Tab{
			{ID: "tab-1", URL: "https://example.com", Title: "Example", Active: true},
			{ID: "tab-2", URL: "https://duq.dev", Title: "Duq", Active: false},
		},
		snap: ui.Snapshot{
			ID:     "bs-text",
			URL:    "https://example.com",
			Title:  "Example",
			Width:  1280,
			Height: 800,
			Elements: []ui.Element{
				{Ref: "@e1", Role: "textbox", Name: "Email", Value: "", Bounds: ui.Rect{X: 20, Y: 30, W: 200, H: 36}},
				{Ref: "@e2", Role: "button", Name: "Sign in", States: []string{"enabled"}, Bounds: ui.Rect{X: 20, Y: 80, W: 120, H: 36}},
			},
		},
		somSnap: ui.Snapshot{
			ID:     "bs-som",
			URL:    "https://example.com",
			Title:  "Example",
			JPEG:   somJPEG,
			Width:  1280,
			Height: 800,
			Elements: []ui.Element{
				{Ref: "@e1", Role: "textbox", Name: "Email", Bounds: ui.Rect{X: 20, Y: 30, W: 200, H: 36}},
				{Ref: "@e2", Role: "button", Name: "Sign in", States: []string{"enabled"}, Bounds: ui.Rect{X: 20, Y: 80, W: 120, H: 36}},
			},
		},
		actRes: ui.ActResult{
			Completed:  2,
			EvalOutput: "submitted",
			Snapshot: ui.Snapshot{
				ID:     "bs-after",
				URL:    "https://example.com/home",
				Title:  "Home",
				JPEG:   somJPEG,
				Width:  1280,
				Height: 800,
				Elements: []ui.Element{
					{Ref: "@e1", Role: "heading", Name: "Welcome"},
				},
			},
		},
	}

	l, desktop := startUITestNode(t, "desktop", runner, nil)

	for _, op := range []ui.TabsOp{ui.TabsList, ui.TabsOpen, ui.TabsActivate, ui.TabsClose} {
		tabs, err := l.BrowserTabs(t.Context(), desktop, ui.TabsRequest{
			RequestID: "req-tabs-" + string(op),
			Op:        op,
			TabID:     "tab-1",
			URL:       "https://example.com",
		})
		if err != nil || len(tabs) != 2 || tabs[0].ID != "tab-1" || !tabs[0].Active {
			t.Fatalf("BrowserTabs(%q) = (%+v, %v)", op, tabs, err)
		}
		lastReq := runner.tabsReqs[len(runner.tabsReqs)-1]
		if lastReq.Op != op || lastReq.TabID != "tab-1" || lastReq.URL != "https://example.com" {
			t.Fatalf("runner BrowserTabs req = %+v, want Op=%q", lastReq, op)
		}
	}

	textSnap, err := l.BrowserSnapshot(t.Context(), desktop, ui.BrowserSnapshotRequest{
		RequestID: "req-bs-text",
		TabID:     "tab-1",
		Vision:    false,
		Marks:     false,
		MaxEdge:   1024,
	})
	if err != nil || textSnap.ID != "bs-text" || len(textSnap.JPEG) != 0 || len(textSnap.Elements) != 2 {
		t.Fatalf("BrowserSnapshot(Vision:false) = (%+v, %v)", textSnap, err)
	}

	visionSnap, err := l.BrowserSnapshot(t.Context(), desktop, ui.BrowserSnapshotRequest{
		RequestID: "req-bs-vision",
		TabID:     "tab-1",
		Vision:    true,
		Marks:     true,
		MaxEdge:   1280,
	})
	if err != nil || visionSnap.ID != "bs-som" || !bytes.Equal(visionSnap.JPEG, somJPEG) ||
		len(visionSnap.Elements) != 2 || visionSnap.Elements[0].Ref != "@e1" || visionSnap.Elements[1].Ref != "@e2" {
		t.Fatalf("BrowserSnapshot(Vision:true) = (%+v, %v)", visionSnap, err)
	}

	actRes, err := l.BrowserAct(t.Context(), desktop, ui.ActRequest{
		RequestID:  "req-ba",
		TabID:      "tab-1",
		SnapshotID: "bs-som",
		Steps: []ui.Action{
			{Kind: ui.ActionFill, Ref: "@e1", Text: "user@example.com"},
			{Kind: ui.ActionClick, Ref: "@e2", X: 50, Y: 90, HasXY: true, Modifiers: []string{"Shift"}},
		},
		Vision:  true,
		Marks:   true,
		MaxEdge: 1280,
	})
	if err != nil || actRes.Completed != 2 || actRes.EvalOutput != "submitted" ||
		actRes.Snapshot.ID != "bs-after" || !bytes.Equal(actRes.Snapshot.JPEG, somJPEG) {
		t.Fatalf("BrowserAct() = (%+v, %v)", actRes, err)
	}
	if got := runner.actReqs[0]; len(got.Steps) != 2 || got.Steps[0].Kind != ui.ActionFill || got.Steps[1].Kind != ui.ActionClick || !got.Steps[1].HasXY {
		t.Fatalf("runner BrowserAct req = %+v", got)
	}

	// Mid-batch step failure (RF-1) preserves Completed, Error, and refreshed Snapshot + JPEG across unary gRPC.
	freshJPEG := []byte{0xff, 0xd8, 0xff, 0xaa, 0xbb}
	runner.actRes = ui.ActResult{
		Completed: 1,
		Snapshot: ui.Snapshot{
			ID:     "bs-mid-fail",
			URL:    "https://example.com/step1",
			Title:  "Step 1",
			JPEG:   freshJPEG,
			Width:  1280,
			Height: 800,
			Elements: []ui.Element{
				{Ref: "@e3", Role: "button", Name: "Retry"},
			},
		},
	}
	runner.actErr = errors.New("stale ref @e2")
	partialRes, err := l.BrowserAct(t.Context(), desktop, ui.ActRequest{
		RequestID: "req-ba-partial",
		TabID:     "tab-1",
		Steps: []ui.Action{
			{Kind: ui.ActionClick, Ref: "@e1"},
			{Kind: ui.ActionClick, Ref: "@e2"},
		},
		Vision: true,
	})
	if err != nil || partialRes.Completed != 1 || partialRes.Error != "stale ref @e2" ||
		partialRes.Snapshot.ID != "bs-mid-fail" || !bytes.Equal(partialRes.Snapshot.JPEG, freshJPEG) ||
		len(partialRes.Snapshot.Elements) != 1 || partialRes.Snapshot.Elements[0].Ref != "@e3" {
		t.Fatalf("BrowserAct(mid-batch failure) = (%+v, %v)", partialRes, err)
	}
	runner.actRes = ui.ActResult{}

	// Unconfigured Browser == nil returns codes.FailedPrecondition and maps to ui.ErrUnavailable over Link.
	nilClient := startDirectUIService(t, nil, nil)
	if _, err := nilClient.BrowserTabs(t.Context(), &uiv1.BrowserTabsRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("direct BrowserTabs(nil) code = %v, want FailedPrecondition", status.Code(err))
	}
	if _, err := nilClient.BrowserSnapshot(t.Context(), &uiv1.BrowserSnapshotRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("direct BrowserSnapshot(nil) code = %v, want FailedPrecondition", status.Code(err))
	}
	if _, err := nilClient.BrowserAct(t.Context(), &uiv1.BrowserActRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("direct BrowserAct(nil) code = %v, want FailedPrecondition", status.Code(err))
	}
	// Raw gRPC call omitting TabsOp normalizes to ui.TabsList.
	normRunner := &fakeBrowserRunner{tabs: []ui.Tab{{ID: "t-norm"}}}
	normClient := startDirectUIService(t, normRunner, nil)
	if _, err := normClient.BrowserTabs(t.Context(), &uiv1.BrowserTabsRequest{RequestId: "r-unspec"}); err != nil {
		t.Fatalf("direct BrowserTabs(unspecified op) error = %v", err)
	}
	if normRunner.tabsReqs[0].Op != ui.TabsList {
		t.Fatalf("BrowserTabs(unspecified op) passed %q, want %q", normRunner.tabsReqs[0].Op, ui.TabsList)
	}

	unconfiguredLink, unconfiguredNode := startUITestNode(t, "no-browser", nil, nil)
	if _, err := unconfiguredLink.BrowserTabs(t.Context(), unconfiguredNode, ui.TabsRequest{RequestID: "r-unconf"}); !errors.Is(err, ui.ErrUnavailable) {
		t.Fatalf("BrowserTabs(unconfigured node) = %v, want errors.Is(ui.ErrUnavailable)", err)
	}
	if _, err := unconfiguredLink.BrowserTabs(t.Context(), nodestest.Name(t, "missing"), ui.TabsRequest{RequestID: "r-missing"}); !errors.Is(err, nodes.ErrNotConnected) {
		t.Fatalf("BrowserTabs(disconnected node) = %v, want nodes.ErrNotConnected", err)
	}

	// Ordinary runtime errors surface as *nodes.RemoteError without ui.ErrUnavailable; ui.ErrUnavailable maps to ui.ErrUnavailable.
	runner.actErr = errors.New("bad ref")
	var remote *nodes.RemoteError
	_, err = l.BrowserAct(t.Context(), desktop, ui.ActRequest{})
	if errors.Is(err, ui.ErrUnavailable) || !errors.As(err, &remote) || !strings.Contains(remote.Cause, "bad ref") {
		t.Fatalf("BrowserAct(ordinary error) = %v, want *nodes.RemoteError without ui.ErrUnavailable", err)
	}
	runner.tabsErr = errors.New("tab crashed")
	remote = nil
	_, err = l.BrowserTabs(t.Context(), desktop, ui.TabsRequest{})
	if errors.Is(err, ui.ErrUnavailable) || !errors.As(err, &remote) || !strings.Contains(remote.Cause, "tab crashed") {
		t.Fatalf("BrowserTabs(ordinary error) = %v, want *nodes.RemoteError without ui.ErrUnavailable", err)
	}
	runner.tabsErr = context.DeadlineExceeded
	if _, err := l.BrowserTabs(t.Context(), desktop, ui.TabsRequest{}); err == nil || errors.Is(err, ui.ErrUnavailable) {
		t.Fatalf("BrowserTabs(DeadlineExceeded) = %v, want non-unavailable error", err)
	}
	runner.snapErr = context.Canceled
	if _, err := l.BrowserSnapshot(t.Context(), desktop, ui.BrowserSnapshotRequest{}); !errors.Is(err, nodes.ErrDisconnected) {
		t.Fatalf("BrowserSnapshot(Canceled) = %v, want nodes.ErrDisconnected", err)
	}
	runner.actErr = ui.ErrUnavailable
	if _, err := l.BrowserAct(t.Context(), desktop, ui.ActRequest{}); !errors.Is(err, ui.ErrUnavailable) {
		t.Fatalf("BrowserAct(ErrUnavailable) = %v, want ui.ErrUnavailable", err)
	}
}

// Pipeline: Screen RPCs round-trip over node and nest tunnels and report headless hosts honestly
func TestPipelineScreenRPCsRoundTripOverNodeAndNestTunnelsAndReportHeadlessHostsHonestly(t *testing.T) {
	t.Parallel()

	fullJPEG := []byte{0xff, 0xd8, 0xff, 0x01}
	cropJPEG := []byte{0xff, 0xd8, 0xff, 0x02}
	runner := &fakeScreenRunner{
		windows: []ui.Window{
			{
				ID:      "win-1",
				Title:   "Terminal",
				App:     "alacritty",
				Focused: true,
				Bounds:  ui.Rect{X: 100, Y: 50, W: 900, H: 600},
				Monitor: 0,
			},
		},
		fullSnap: ui.Snapshot{
			ID:     "ss-full",
			Title:  "Terminal",
			Width:  1920,
			Height: 1080,
			Elements: []ui.Element{
				{Ref: "@e1", Role: "window", Name: "Terminal", Bounds: ui.Rect{X: 100, Y: 50, W: 900, H: 600}},
			},
		},
		cropSnap: ui.Snapshot{
			ID:     "ss-crop",
			Title:  "Terminal",
			JPEG:   cropJPEG,
			Width:  400,
			Height: 300,
			Elements: []ui.Element{
				{Ref: "@e1", Role: "button", Name: "Close", Bounds: ui.Rect{X: 10, Y: 10, W: 24, H: 24}},
			},
		},
		actRes: ui.ActResult{
			Completed:       1,
			Interrupted:     true,
			InterruptReason: "mouse takeover",
			Snapshot: ui.Snapshot{
				ID:     "ss-after",
				Title:  "Terminal",
				JPEG:   fullJPEG,
				Width:  1920,
				Height: 1080,
			},
		},
	}

	l, desktop := startUITestNode(t, "workstation", nil, runner)

	wins, err := l.ScreenWindows(t.Context(), desktop, ui.WindowsRequest{
		RequestID:     "req-sw",
		FocusWindowID: "win-1",
	})
	if err != nil || len(wins) != 1 || wins[0].ID != "win-1" || wins[0].App != "alacritty" || !wins[0].Focused {
		t.Fatalf("ScreenWindows() = (%+v, %v)", wins, err)
	}
	if runner.windowsReqs[0].FocusWindowID != "win-1" {
		t.Fatalf("runner ScreenWindows req = %+v, want FocusWindowID=win-1", runner.windowsReqs[0])
	}

	fullSnap, err := l.ScreenSnapshot(t.Context(), desktop, ui.ScreenSnapshotRequest{
		RequestID: "req-ss-full",
		WindowID:  "win-1",
		Vision:    false,
		Marks:     false,
		MaxEdge:   1600,
	})
	if err != nil || fullSnap.ID != "ss-full" || len(fullSnap.JPEG) != 0 || runner.snapReqs[0].Crop != nil {
		t.Fatalf("ScreenSnapshot(full) = (%+v, %v)", fullSnap, err)
	}

	cropSnap, err := l.ScreenSnapshot(t.Context(), desktop, ui.ScreenSnapshotRequest{
		RequestID: "req-ss-crop",
		WindowID:  "win-1",
		Vision:    true,
		Marks:     true,
		Crop:      &ui.Rect{X: 100, Y: 50, W: 400, H: 300},
		MaxEdge:   800,
	})
	if err != nil || cropSnap.ID != "ss-crop" || !bytes.Equal(cropSnap.JPEG, cropJPEG) {
		t.Fatalf("ScreenSnapshot(crop) = (%+v, %v)", cropSnap, err)
	}
	if gotCrop := runner.snapReqs[1].Crop; gotCrop == nil || *gotCrop != (ui.Rect{X: 100, Y: 50, W: 400, H: 300}) {
		t.Fatalf("runner ScreenSnapshot crop = %+v", gotCrop)
	}

	actRes, err := l.ScreenAct(t.Context(), desktop, ui.ActRequest{
		RequestID:  "req-sa",
		WindowID:   "win-1",
		SnapshotID: "ss-crop",
		Steps: []ui.Action{
			{Kind: ui.ActionClick, Ref: "@e1"},
			{Kind: ui.ActionPress, Key: "Return"},
		},
		Vision:  true,
		Marks:   false,
		MaxEdge: 1600,
	})
	if err != nil || actRes.Completed != 1 || !actRes.Interrupted || actRes.InterruptReason != "mouse takeover" ||
		!bytes.Equal(actRes.Snapshot.JPEG, fullJPEG) {
		t.Fatalf("ScreenAct() = (%+v, %v)", actRes, err)
	}

	// Mid-batch step failure (RF-1) preserves Completed, Error, and refreshed Snapshot + JPEG across unary gRPC.
	freshScreenJPEG := []byte{0xff, 0xd8, 0xff, 0x09, 0x08}
	runner.actRes = ui.ActResult{
		Completed: 1,
		Snapshot: ui.Snapshot{
			ID:     "ss-mid-fail",
			Title:  "Terminal",
			JPEG:   freshScreenJPEG,
			Width:  1920,
			Height: 1080,
			Elements: []ui.Element{
				{Ref: "@e4", Role: "menuitem", Name: "Cancel"},
			},
		},
	}
	runner.actErr = errors.New("stale ref @e2")
	partialRes, err := l.ScreenAct(t.Context(), desktop, ui.ActRequest{
		RequestID: "req-sa-partial",
		WindowID:  "win-1",
		Steps: []ui.Action{
			{Kind: ui.ActionClick, Ref: "@e1"},
			{Kind: ui.ActionClick, Ref: "@e2"},
		},
		Vision: true,
	})
	if err != nil || partialRes.Completed != 1 || partialRes.Error != "stale ref @e2" ||
		partialRes.Snapshot.ID != "ss-mid-fail" || !bytes.Equal(partialRes.Snapshot.JPEG, freshScreenJPEG) ||
		len(partialRes.Snapshot.Elements) != 1 || partialRes.Snapshot.Elements[0].Ref != "@e4" {
		t.Fatalf("ScreenAct(mid-batch failure) = (%+v, %v)", partialRes, err)
	}
	runner.actRes = ui.ActResult{}

	// Headless node: Screen == nil returns codes.FailedPrecondition and maps to descriptive ui.ErrUnavailable.
	nilClient := startDirectUIService(t, nil, nil)
	if _, err := nilClient.ScreenWindows(t.Context(), &uiv1.ScreenWindowsRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("direct ScreenWindows(nil) code = %v, want FailedPrecondition", status.Code(err))
	}
	if _, err := nilClient.ScreenSnapshot(t.Context(), &uiv1.ScreenSnapshotRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("direct ScreenSnapshot(nil) code = %v, want FailedPrecondition", status.Code(err))
	}
	if _, err := nilClient.ScreenAct(t.Context(), &uiv1.ScreenActRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("direct ScreenAct(nil) code = %v, want FailedPrecondition", status.Code(err))
	}

	headlessLink, headlessNode := startUITestNode(t, "headless", nil, nil)
	err = func() error {
		_, e := headlessLink.ScreenWindows(t.Context(), headlessNode, ui.WindowsRequest{})
		return e
	}()
	var remote *nodes.RemoteError
	if !errors.Is(err, ui.ErrUnavailable) || !errors.As(err, &remote) || !strings.Contains(remote.Cause, "no graphical display") {
		t.Fatalf("ScreenWindows(headless) = %v, want ui.ErrUnavailable + descriptive RemoteError", err)
	}

	// Ordinary runtime errors surface as *nodes.RemoteError without ui.ErrUnavailable; ui.ErrUnavailable maps cleanly.
	runner.actErr = errors.New("bad ref")
	remote = nil
	_, err = l.ScreenAct(t.Context(), desktop, ui.ActRequest{})
	if errors.Is(err, ui.ErrUnavailable) || !errors.As(err, &remote) || !strings.Contains(remote.Cause, "bad ref") {
		t.Fatalf("ScreenAct(ordinary error) = %v, want *nodes.RemoteError without ui.ErrUnavailable", err)
	}
	runner.snapErr = ui.ErrUnavailable
	err = func() error { _, e := l.ScreenSnapshot(t.Context(), desktop, ui.ScreenSnapshotRequest{}); return e }()
	if !errors.Is(err, ui.ErrUnavailable) {
		t.Fatalf("ScreenSnapshot(runner ErrUnavailable) = %v, want ui.ErrUnavailable", err)
	}
	runner.windowsErr = context.DeadlineExceeded
	if _, err := l.ScreenWindows(t.Context(), desktop, ui.WindowsRequest{}); err == nil || errors.Is(err, ui.ErrUnavailable) {
		t.Fatalf("ScreenWindows(DeadlineExceeded) = %v, want non-unavailable error", err)
	}
	runner.actErr = context.Canceled
	if _, err := l.ScreenAct(t.Context(), desktop, ui.ActRequest{}); !errors.Is(err, nodes.ErrDisconnected) {
		t.Fatalf("ScreenAct(Canceled) = %v, want nodes.ErrDisconnected", err)
	}
}
