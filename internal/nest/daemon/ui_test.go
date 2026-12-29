package daemon_test

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"reflect"
	"strings"
	"testing"

	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	nestv1 "github.com/duq-ecosystem/duq/internal/gen/duq/nest/v1"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nest/daemon"
	"github.com/duq-ecosystem/duq/internal/nest/link"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/ui"
)

type fakeBrowserRunner struct {
	tabsFn     func(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error)
	snapshotFn func(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error)
	actFn      func(ctx context.Context, req ui.ActRequest) (ui.ActResult, error)
}

func (f *fakeBrowserRunner) BrowserTabs(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
	return f.tabsFn(ctx, req)
}

func (f *fakeBrowserRunner) BrowserSnapshot(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
	return f.snapshotFn(ctx, req)
}

func (f *fakeBrowserRunner) BrowserAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	return f.actFn(ctx, req)
}

type fakeScreenRunner struct {
	windowsFn  func(ctx context.Context, req ui.WindowsRequest) ([]ui.Window, error)
	snapshotFn func(ctx context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error)
	actFn      func(ctx context.Context, req ui.ActRequest) (ui.ActResult, error)
}

func (f *fakeScreenRunner) ScreenWindows(ctx context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
	return f.windowsFn(ctx, req)
}

func (f *fakeScreenRunner) ScreenSnapshot(ctx context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
	return f.snapshotFn(ctx, req)
}

func (f *fakeScreenRunner) ScreenAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	return f.actFn(ctx, req)
}

type unimplementedNestService struct {
	nestv1.UnimplementedNestServiceServer
	accepted chan struct{}
}

func (u *unimplementedNestService) Accepted(context.Context, *nestv1.AcceptedRequest) (*nestv1.AcceptedResponse, error) {
	select {
	case <-u.accepted:
	default:
		close(u.accepted)
	}
	return &nestv1.AcceptedResponse{}, nil
}

func (u *unimplementedNestService) Info(context.Context, *nestv1.InfoRequest) (*nestv1.InfoResponse, error) {
	return &nestv1.InfoResponse{Version: "legacy"}, nil
}

func startUITunnel(t *testing.T, keyHex string, browser daemon.BrowserRunner, screen daemon.ScreenRunner) *link.Link {
	t.Helper()
	key, err := nest.ParseKey(keyHex)
	if err != nil {
		t.Fatal(err)
	}
	keys := secretstest.New()
	if err := keys.Put(t.Context(), secrets.Nest(), key.Hash()); err != nil {
		t.Fatal(err)
	}
	l := link.New(keys, slog.New(slog.DiscardHandler))
	conn, _ := dialLink(t, l)
	ready := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- daemon.Run(ctx, conn, daemon.Config{
			Revision:     "rev-ui",
			Log:          slog.New(slog.DiscardHandler),
			TellReady:    func(context.Context) error { close(ready); return nil },
			SwitchEngine: func(context.Context, string) error { return nil },
			Browser:      browser,
			Screen:       screen,
		}, key)
	}()
	t.Cleanup(func() {
		cancel()
		if runErr := <-done; runErr != nil {
			t.Errorf("daemon.Run exited with %v", runErr)
		}
	})
	<-ready
	return l
}

func startUnimplementedUITunnel(t *testing.T) *link.Link {
	t.Helper()
	l := link.New(secretstest.New(), slog.New(slog.DiscardHandler))
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	srv.RegisterService(l.Service())
	go func() {
		if err := srv.Serve(lis); err != nil {
			t.Log(err)
		}
	}()
	conn, err := grpc.NewClient("passthrough:///buf",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(chan struct{})
	tunnelSrv := grpctunnel.NewReverseTunnelServer(tunnelpb.NewTunnelServiceClient(conn))
	nestv1.RegisterNestServiceServer(tunnelSrv, &unimplementedNestService{accepted: accepted})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, serveErr := tunnelSrv.Serve(ctx); serveErr != nil && ctx.Err() == nil {
			t.Errorf("tunnelSrv.Serve exited with %v", serveErr)
		}
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		if closeErr := conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		srv.Stop()
	})
	<-accepted
	return l
}

func assertUIUnavailable(t *testing.T, err error, substr string) {
	t.Helper()
	if !errors.Is(err, ui.ErrUnavailable) {
		t.Fatalf("err = %v, want ui.ErrUnavailable", err)
	}
	var remoteErr *nest.RemoteError
	if !errors.As(err, &remoteErr) {
		t.Fatalf("err = %v, want wrapped *nest.RemoteError", err)
	}
	if substr != "" && !strings.Contains(remoteErr.Cause, substr) {
		t.Fatalf("RemoteError.Cause = %q, want substring %q", remoteErr.Cause, substr)
	}
}

func assertRemoteErrorNotUnavailable(t *testing.T, err error, substr string) {
	t.Helper()
	if errors.Is(err, ui.ErrUnavailable) {
		t.Fatalf("err = %v, want !errors.Is(ui.ErrUnavailable)", err)
	}
	var remoteErr *nest.RemoteError
	if !errors.As(err, &remoteErr) {
		t.Fatalf("err = %v, want wrapped *nest.RemoteError", err)
	}
	if substr != "" && !strings.Contains(remoteErr.Cause, substr) {
		t.Fatalf("RemoteError.Cause = %q, want substring %q", remoteErr.Cause, substr)
	}
}

// Pipeline: Nest link and daemon serve BrowserTabs, BrowserSnapshot, and BrowserAct
// Pipeline: Browser RPCs round-trip over node and nest reverse tunnels and enforce library isolation
func TestPipelineNestLinkAndDaemonServeBrowserTabsBrowserSnapshotAndBrowserAct(t *testing.T) {
	t.Parallel()

	t.Run("round_trip", func(t *testing.T) {
		t.Parallel()
		var gotTabs []ui.TabsRequest
		var gotSnaps []ui.BrowserSnapshotRequest
		var gotActs []ui.ActRequest

		treeSnap := ui.Snapshot{
			ID:     "snap-1",
			URL:    "https://example.com",
			Title:  "Example",
			Width:  1280,
			Height: 720,
			Elements: []ui.Element{
				{
					Ref:    "@e1",
					Role:   "button",
					Name:   "Sign in",
					Value:  "go",
					States: []string{"enabled", "focused"},
					Bounds: ui.Rect{X: 10, Y: 20, W: 100, H: 40},
				},
			},
		}
		visionSnap := treeSnap
		visionSnap.ID = "snap-2"
		visionSnap.JPEG = []byte{0xff, 0xd8, 0xff, 0xe0}

		l := startUITunnel(t, strings.Repeat("a1", 32), &fakeBrowserRunner{
			tabsFn: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
				gotTabs = append(gotTabs, req)
				return []ui.Tab{{ID: "t1", URL: req.URL, Title: string(req.Op), Active: true}}, nil
			},
			snapshotFn: func(_ context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
				gotSnaps = append(gotSnaps, req)
				if req.Vision {
					return visionSnap, nil
				}
				return treeSnap, nil
			},
			actFn: func(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
				gotActs = append(gotActs, req)
				if req.RequestID == "ba-partial" {
					return ui.ActResult{Completed: 1, Snapshot: visionSnap}, errors.New("step 1: stale ref @e2")
				}
				return ui.ActResult{
					Completed:  len(req.Steps),
					EvalOutput: "ok:42",
					Snapshot:   visionSnap,
				}, nil
			},
		}, nil)

		ops := []ui.TabsRequest{
			{RequestID: "bt1", Op: ui.TabsList},
			{RequestID: "bt2", Op: ui.TabsOpen, URL: "https://example.com"},
			{RequestID: "bt3", Op: ui.TabsActivate, TabID: "t1"},
			{RequestID: "bt4", Op: ui.TabsClose, TabID: "t1"},
		}
		for _, req := range ops {
			tabs, err := l.BrowserTabs(t.Context(), req)
			if err != nil {
				t.Fatalf("BrowserTabs(%s) = %v", req.Op, err)
			}
			want := []ui.Tab{{ID: "t1", URL: req.URL, Title: string(req.Op), Active: true}}
			if !reflect.DeepEqual(tabs, want) {
				t.Fatalf("BrowserTabs(%s) = %+v, want %+v", req.Op, tabs, want)
			}
		}
		if !reflect.DeepEqual(gotTabs, ops) {
			t.Fatalf("runner got tabs requests = %+v, want %+v", gotTabs, ops)
		}

		snapReq1 := ui.BrowserSnapshotRequest{RequestID: "bs1", TabID: "t1"}
		snap1, err := l.BrowserSnapshot(t.Context(), snapReq1)
		if err != nil {
			t.Fatalf("BrowserSnapshot(tree) = %v", err)
		}
		if !reflect.DeepEqual(snap1, treeSnap) {
			t.Fatalf("BrowserSnapshot(tree) = %+v, want %+v", snap1, treeSnap)
		}

		snapReq2 := ui.BrowserSnapshotRequest{RequestID: "bs2", TabID: "t1", Vision: true, Marks: true, MaxEdge: 1280}
		snap2, err := l.BrowserSnapshot(t.Context(), snapReq2)
		if err != nil {
			t.Fatalf("BrowserSnapshot(vision) = %v", err)
		}
		if !reflect.DeepEqual(snap2, visionSnap) {
			t.Fatalf("BrowserSnapshot(vision) = %+v, want %+v", snap2, visionSnap)
		}
		if !reflect.DeepEqual(gotSnaps, []ui.BrowserSnapshotRequest{snapReq1, snapReq2}) {
			t.Fatalf("runner got snapshot requests = %+v", gotSnaps)
		}

		actReq := ui.ActRequest{
			RequestID:  "ba1",
			TabID:      "t1",
			SnapshotID: "snap-2",
			Vision:     true,
			Marks:      true,
			MaxEdge:    1024,
			Steps: []ui.Action{
				{
					Kind:      ui.ActionDrag,
					Ref:       "@e1",
					X:         12,
					Y:         24,
					HasXY:     true,
					ToRef:     "@e2",
					ToX:       200,
					ToY:       300,
					HasToXY:   true,
					Modifiers: []string{"Shift"},
					TimeoutMs: 500,
				},
				{
					Kind:      ui.ActionEvalJS,
					Text:      "document.title",
					Key:       "Enter",
					DeltaX:    10,
					DeltaY:    -20,
					TimeoutMs: 250,
				},
			},
		}
		actRes, err := l.BrowserAct(t.Context(), actReq)
		if err != nil {
			t.Fatalf("BrowserAct() = %v", err)
		}
		wantAct := ui.ActResult{Completed: 2, EvalOutput: "ok:42", Snapshot: visionSnap}
		if !reflect.DeepEqual(actRes, wantAct) {
			t.Fatalf("BrowserAct() = %+v, want %+v", actRes, wantAct)
		}

		partialReq := ui.ActRequest{
			RequestID: "ba-partial",
			TabID:     "t1",
			Steps:     []ui.Action{{Kind: ui.ActionClick, Ref: "@e1"}, {Kind: ui.ActionClick, Ref: "@e2"}},
		}
		partialRes, err := l.BrowserAct(t.Context(), partialReq)
		if err != nil {
			t.Fatalf("BrowserAct(partial) = %v, want nil err preserving partial snapshot", err)
		}
		wantPartial := ui.ActResult{Completed: 1, Snapshot: visionSnap, Error: "step 1: stale ref @e2"}
		if !reflect.DeepEqual(partialRes, wantPartial) {
			t.Fatalf("BrowserAct(partial) = %+v, want %+v", partialRes, wantPartial)
		}
		if !reflect.DeepEqual(gotActs, []ui.ActRequest{actReq, partialReq}) {
			t.Fatalf("runner got act requests = %+v", gotActs)
		}
	})

	t.Run("disconnected", func(t *testing.T) {
		t.Parallel()
		l := link.New(secretstest.New(), slog.New(slog.DiscardHandler))
		if _, err := l.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("BrowserTabs disconnected = %v, want ErrNotConnected", err)
		}
		if _, err := l.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("BrowserSnapshot disconnected = %v, want ErrNotConnected", err)
		}
		if _, err := l.BrowserAct(t.Context(), ui.ActRequest{}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("BrowserAct disconnected = %v, want ErrNotConnected", err)
		}
	})

	t.Run("nil_runner_and_errors", func(t *testing.T) {
		t.Parallel()
		l := startUITunnel(t, strings.Repeat("b2", 32), nil, nil)
		_, err := l.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList})
		assertUIUnavailable(t, err, "browser capability is not available on nest")
		_, err = l.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{})
		assertUIUnavailable(t, err, "browser capability is not available on nest")
		_, err = l.BrowserAct(t.Context(), ui.ActRequest{})
		assertUIUnavailable(t, err, "browser capability is not available on nest")

		lErr := startUITunnel(t, strings.Repeat("c3", 32), &fakeBrowserRunner{
			tabsFn: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
				if req.RequestID == "canceled" {
					return nil, context.Canceled
				}
				return nil, context.DeadlineExceeded
			},
			snapshotFn: func(context.Context, ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
				return ui.Snapshot{}, ui.ErrUnavailable
			},
			actFn: func(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
				if req.RequestID == "unavail-partial" {
					return ui.ActResult{Completed: 1}, ui.ErrUnavailable
				}
				return ui.ActResult{}, errors.New("bad ref")
			},
		}, nil)
		if _, err := lErr.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); err == nil || !strings.Contains(err.Error(), "deadline") {
			t.Fatalf("BrowserTabs(deadline) = %v, want deadline error", err)
		}
		if _, err := lErr.BrowserTabs(t.Context(), ui.TabsRequest{RequestID: "canceled", Op: ui.TabsList}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("BrowserTabs(canceled) = %v, want ErrNotConnected", err)
		}
		_, err = lErr.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{})
		assertUIUnavailable(t, err, ui.ErrUnavailable.Error())
		_, err = lErr.BrowserAct(t.Context(), ui.ActRequest{})
		assertRemoteErrorNotUnavailable(t, err, "bad ref")
		_, err = lErr.BrowserAct(t.Context(), ui.ActRequest{RequestID: "unavail-partial"})
		assertUIUnavailable(t, err, ui.ErrUnavailable.Error())
	})

	t.Run("unimplemented", func(t *testing.T) {
		t.Parallel()
		l := startUnimplementedUITunnel(t)
		_, err := l.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList})
		assertUIUnavailable(t, err, "browser capability is not supported by nest")
	})
}

// Pipeline: Nest link and daemon serve ScreenWindows, ScreenSnapshot, and ScreenAct
// Pipeline: Screen RPCs round-trip over node and nest tunnels and report headless hosts honestly
func TestPipelineNestLinkAndDaemonServeScreenWindowsScreenSnapshotAndScreenAct(t *testing.T) {
	t.Parallel()

	t.Run("round_trip", func(t *testing.T) {
		t.Parallel()
		var gotWins []ui.WindowsRequest
		var gotSnaps []ui.ScreenSnapshotRequest
		var gotActs []ui.ActRequest

		fullSnap := ui.Snapshot{
			ID:     "scr-1",
			Title:  "Terminal",
			Width:  1920,
			Height: 1080,
			Elements: []ui.Element{
				{
					Ref:    "@e1",
					Role:   "window",
					Name:   "Terminal",
					States: []string{"focused"},
					Bounds: ui.Rect{X: 0, Y: 0, W: 800, H: 600},
				},
			},
		}
		croppedSnap := fullSnap
		croppedSnap.ID = "scr-2"
		croppedSnap.Width = 400
		croppedSnap.Height = 300
		croppedSnap.JPEG = []byte{0xff, 0xd8, 0xff, 0xdb}

		l := startUITunnel(t, strings.Repeat("d4", 32), nil, &fakeScreenRunner{
			windowsFn: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
				gotWins = append(gotWins, req)
				return []ui.Window{{
					ID:      "win-1",
					Title:   "Terminal",
					App:     "xterm",
					Focused: true,
					Bounds:  ui.Rect{X: 100, Y: 50, W: 800, H: 600},
					Monitor: 1,
				}}, nil
			},
			snapshotFn: func(_ context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
				gotSnaps = append(gotSnaps, req)
				if req.Crop != nil || req.Vision {
					return croppedSnap, nil
				}
				return fullSnap, nil
			},
			actFn: func(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
				gotActs = append(gotActs, req)
				if req.RequestID == "sa-partial" {
					return ui.ActResult{Completed: 1, Snapshot: croppedSnap}, errors.New("step 1: stale ref @e2")
				}
				return ui.ActResult{
					Completed:       1,
					Interrupted:     true,
					InterruptReason: "focus changed",
					Snapshot:        croppedSnap,
				}, nil
			},
		})

		winReq := ui.WindowsRequest{RequestID: "sw1", FocusWindowID: "win-1"}
		wins, err := l.ScreenWindows(t.Context(), winReq)
		if err != nil {
			t.Fatalf("ScreenWindows() = %v", err)
		}
		wantWins := []ui.Window{{
			ID:      "win-1",
			Title:   "Terminal",
			App:     "xterm",
			Focused: true,
			Bounds:  ui.Rect{X: 100, Y: 50, W: 800, H: 600},
			Monitor: 1,
		}}
		if !reflect.DeepEqual(wins, wantWins) {
			t.Fatalf("ScreenWindows() = %+v, want %+v", wins, wantWins)
		}
		if !reflect.DeepEqual(gotWins, []ui.WindowsRequest{winReq}) {
			t.Fatalf("runner got windows requests = %+v", gotWins)
		}

		snapReq1 := ui.ScreenSnapshotRequest{RequestID: "ss1", WindowID: "win-1"}
		snap1, err := l.ScreenSnapshot(t.Context(), snapReq1)
		if err != nil {
			t.Fatalf("ScreenSnapshot(full) = %v", err)
		}
		if !reflect.DeepEqual(snap1, fullSnap) {
			t.Fatalf("ScreenSnapshot(full) = %+v, want %+v", snap1, fullSnap)
		}

		crop := ui.Rect{X: 10, Y: 20, W: 400, H: 300}
		snapReq2 := ui.ScreenSnapshotRequest{
			RequestID: "ss2",
			WindowID:  "win-1",
			Vision:    true,
			Marks:     true,
			Crop:      &crop,
			MaxEdge:   1024,
		}
		snap2, err := l.ScreenSnapshot(t.Context(), snapReq2)
		if err != nil {
			t.Fatalf("ScreenSnapshot(crop) = %v", err)
		}
		if !reflect.DeepEqual(snap2, croppedSnap) {
			t.Fatalf("ScreenSnapshot(crop) = %+v, want %+v", snap2, croppedSnap)
		}
		if !reflect.DeepEqual(gotSnaps, []ui.ScreenSnapshotRequest{snapReq1, snapReq2}) {
			t.Fatalf("runner got snapshot requests = %+v", gotSnaps)
		}

		actReq := ui.ActRequest{
			RequestID:  "sa1",
			WindowID:   "win-1",
			SnapshotID: "scr-2",
			Vision:     true,
			MaxEdge:    800,
			Steps: []ui.Action{
				{Kind: ui.ActionClick, Ref: "@e1", X: 50, Y: 60, HasXY: true},
				{Kind: ui.ActionPress, Key: "Return", Modifiers: []string{"Ctrl"}},
			},
		}
		actRes, err := l.ScreenAct(t.Context(), actReq)
		if err != nil {
			t.Fatalf("ScreenAct() = %v", err)
		}
		wantAct := ui.ActResult{
			Completed:       1,
			Interrupted:     true,
			InterruptReason: "focus changed",
			Snapshot:        croppedSnap,
		}
		if !reflect.DeepEqual(actRes, wantAct) {
			t.Fatalf("ScreenAct() = %+v, want %+v", actRes, wantAct)
		}

		partialReq := ui.ActRequest{
			RequestID: "sa-partial",
			WindowID:  "win-1",
			Steps:     []ui.Action{{Kind: ui.ActionClick, Ref: "@e1"}, {Kind: ui.ActionClick, Ref: "@e2"}},
		}
		partialRes, err := l.ScreenAct(t.Context(), partialReq)
		if err != nil {
			t.Fatalf("ScreenAct(partial) = %v, want nil err preserving partial snapshot", err)
		}
		wantPartial := ui.ActResult{Completed: 1, Snapshot: croppedSnap, Error: "step 1: stale ref @e2"}
		if !reflect.DeepEqual(partialRes, wantPartial) {
			t.Fatalf("ScreenAct(partial) = %+v, want %+v", partialRes, wantPartial)
		}
		if !reflect.DeepEqual(gotActs, []ui.ActRequest{actReq, partialReq}) {
			t.Fatalf("runner got act requests = %+v", gotActs)
		}
	})

	t.Run("displayless_host_and_errors", func(t *testing.T) {
		t.Parallel()
		lNil := startUITunnel(t, strings.Repeat("e5", 32), nil, nil)
		_, err := lNil.ScreenWindows(t.Context(), ui.WindowsRequest{})
		assertUIUnavailable(t, err, "no virtual display")
		_, err = lNil.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{})
		assertUIUnavailable(t, err, "no virtual display")
		_, err = lNil.ScreenAct(t.Context(), ui.ActRequest{})
		assertUIUnavailable(t, err, "no virtual display")

		lUnavail := startUITunnel(t, strings.Repeat("f6", 32), nil, &fakeScreenRunner{
			windowsFn: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
				if req.RequestID == "deadline" {
					return nil, context.DeadlineExceeded
				}
				return nil, ui.ErrUnavailable
			},
			snapshotFn: func(context.Context, ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
				return ui.Snapshot{}, ui.ErrUnavailable
			},
			actFn: func(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
				switch req.RequestID {
				case "canceled":
					return ui.ActResult{}, context.Canceled
				case "bad-ref":
					return ui.ActResult{}, errors.New("bad ref")
				default:
					return ui.ActResult{}, ui.ErrUnavailable
				}
			},
		})
		_, err = lUnavail.ScreenWindows(t.Context(), ui.WindowsRequest{})
		assertUIUnavailable(t, err, ui.ErrUnavailable.Error())
		if _, err := lUnavail.ScreenWindows(t.Context(), ui.WindowsRequest{RequestID: "deadline"}); err == nil || !strings.Contains(err.Error(), "deadline") {
			t.Fatalf("ScreenWindows(deadline) = %v, want deadline error", err)
		}
		_, err = lUnavail.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{})
		assertUIUnavailable(t, err, ui.ErrUnavailable.Error())
		_, err = lUnavail.ScreenAct(t.Context(), ui.ActRequest{})
		assertUIUnavailable(t, err, ui.ErrUnavailable.Error())
		_, err = lUnavail.ScreenAct(t.Context(), ui.ActRequest{RequestID: "bad-ref"})
		assertRemoteErrorNotUnavailable(t, err, "bad ref")
		if _, err := lUnavail.ScreenAct(t.Context(), ui.ActRequest{RequestID: "canceled"}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("ScreenAct(canceled) = %v, want ErrNotConnected", err)
		}
	})

	t.Run("disconnected", func(t *testing.T) {
		t.Parallel()
		l := link.New(secretstest.New(), slog.New(slog.DiscardHandler))
		if _, err := l.ScreenWindows(t.Context(), ui.WindowsRequest{}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("ScreenWindows disconnected = %v, want ErrNotConnected", err)
		}
		if _, err := l.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("ScreenSnapshot disconnected = %v, want ErrNotConnected", err)
		}
		if _, err := l.ScreenAct(t.Context(), ui.ActRequest{}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("ScreenAct disconnected = %v, want ErrNotConnected", err)
		}
	})

	t.Run("unimplemented", func(t *testing.T) {
		t.Parallel()
		l := startUnimplementedUITunnel(t)
		_, err := l.ScreenWindows(t.Context(), ui.WindowsRequest{})
		assertUIUnavailable(t, err, "screen capability is not supported by nest")
	})
}
