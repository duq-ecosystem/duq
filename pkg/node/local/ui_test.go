package local

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/duq-ecosystem/cua"
	"github.com/duq-ecosystem/cua/browser"
	"github.com/duq-ecosystem/cua/desktop"

	"github.com/duq-ecosystem/duq/internal/node/host"
	"github.com/duq-ecosystem/duq/internal/ui"
)

type sseRecorder struct {
	header http.Header
	code   int
	chunks chan string
}

func (w *sseRecorder) Header() http.Header { return w.header }
func (w *sseRecorder) WriteHeader(c int)   { w.code = c }
func (w *sseRecorder) Write(p []byte) (int, error) {
	w.chunks <- string(p)
	return len(p), nil
}
func (w *sseRecorder) Flush() {}

type fakeDesktopDriver struct {
	mu          sync.Mutex
	windows     []desktop.Window
	focusCalls  []string
	snapReqs    []desktop.SnapshotOptions
	snap        cua.Snapshot
	postActSnap cua.Snapshot
	windowsErr  error
	focusErr    error
	snapErr     error
	actErr      error
	closed      bool

	cursorX  int
	cursorY  int
	cursorOK bool

	softPause       bool
	interruptReason string
	executed        []int
	onStep          func(idx int, step cua.Action, bounds *cua.Rect)
}

func (f *fakeDesktopDriver) Windows(context.Context) ([]desktop.Window, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.windowsErr != nil {
		return nil, f.windowsErr
	}
	return slices.Clone(f.windows), nil
}

func (f *fakeDesktopDriver) FocusWindow(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.focusCalls = append(f.focusCalls, id)
	return f.focusErr
}

func (f *fakeDesktopDriver) CloseWindow(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.windows = slices.DeleteFunc(f.windows, func(w desktop.Window) bool { return w.ID == id })
	return nil
}

func (f *fakeDesktopDriver) Snapshot(_ context.Context, opts desktop.SnapshotOptions) (cua.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snapReqs = append(f.snapReqs, opts)
	if f.snapErr != nil {
		return cua.Snapshot{}, f.snapErr
	}
	return f.snap, nil
}

func (f *fakeDesktopDriver) CursorPos() (int, int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cursorX, f.cursorY, f.cursorOK
}

func (f *fakeDesktopDriver) Act(_ context.Context, snapshotID string, steps []cua.Action, _ bool, hooks cua.Hooks) (cua.ActResult, error) {
	f.mu.Lock()
	snap := f.snap
	postSnap := f.postActSnap
	if postSnap.ID == "" {
		postSnap = snap
	}
	onStep := f.onStep
	actErr := f.actErr
	softPause := f.softPause
	interruptReason := f.interruptReason
	f.mu.Unlock()

	elemBounds := make(map[string]cua.Rect, len(snap.Elements))
	for _, el := range snap.Elements {
		elemBounds[normalizeRef(el.Ref)] = el.Bounds
	}
	_ = snapshotID

	for i, step := range steps {
		if i == 1 && interruptReason != "" {
			return cua.ActResult{
				Completed:       i,
				Interrupted:     true,
				InterruptReason: interruptReason,
				Snapshot:        postSnap,
			}, nil
		}
		if hooks.ShouldInterrupt != nil {
			if reason, stop := hooks.ShouldInterrupt(); stop {
				return cua.ActResult{
					Completed:       i,
					Interrupted:     true,
					InterruptReason: reason,
					Snapshot:        postSnap,
				}, nil
			}
		}

		var boundsPtr *cua.Rect
		if ref := normalizeRef(step.Ref); ref != "" {
			if b, ok := elemBounds[ref]; ok {
				cp := b
				boundsPtr = &cp
			}
		} else if step.X != 0 || step.Y != 0 {
			cp := cua.Rect{X: step.X, Y: step.Y, W: 1, H: 1}
			boundsPtr = &cp
		}

		if hooks.OnStep != nil {
			hooks.OnStep(i, step, boundsPtr)
		}
		if i == 0 && softPause && hooks.OnPause != nil {
			hooks.OnPause(true, "physical mouse moved")
			hooks.OnPause(false, "")
		}
		if onStep != nil {
			onStep(i, step, boundsPtr)
		}

		f.mu.Lock()
		f.executed = append(f.executed, i)
		f.mu.Unlock()

		if actErr != nil && i == 1 {
			return cua.ActResult{
				Completed: i,
				Snapshot:  postSnap,
			}, actErr
		}
	}
	return cua.ActResult{
		Completed: len(steps),
		Snapshot:  postSnap,
	}, nil
}

func (f *fakeDesktopDriver) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

type fakeBrowserBackend struct {
	mu          sync.Mutex
	tabs        []browser.Tab
	openTab     browser.Tab
	openCalls   []string
	actCalls    []string
	closeCalls  []string
	snapOpts    []browser.SnapshotOptions
	actSteps    []browser.Action
	actVision   bool
	actSnapID   string
	snap        cua.Snapshot
	postActSnap cua.Snapshot
	tabsErr     error
	openErr     error
	snapErr     error
	actErr      error
	actRes      browser.ActResult
	onActStep   func(idx int, step browser.Action)
	endSessions int
	closed      bool
}

func (f *fakeBrowserBackend) Tabs(context.Context) ([]browser.Tab, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tabsErr != nil {
		return nil, f.tabsErr
	}
	return slices.Clone(f.tabs), nil
}

func (f *fakeBrowserBackend) OpenTab(_ context.Context, rawURL string) (browser.Tab, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openCalls = append(f.openCalls, rawURL)
	if f.openErr != nil {
		return browser.Tab{}, f.openErr
	}
	return f.openTab, nil
}

func (f *fakeBrowserBackend) ActivateTab(_ context.Context, tabID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actCalls = append(f.actCalls, tabID)
	for i := range f.tabs {
		f.tabs[i].Active = f.tabs[i].ID == tabID
	}
	return nil
}

func (f *fakeBrowserBackend) CloseTab(_ context.Context, tabID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeCalls = append(f.closeCalls, tabID)
	kept := f.tabs[:0]
	for _, tab := range f.tabs {
		if tab.ID != tabID {
			kept = append(kept, tab)
		}
	}
	f.tabs = kept
	return nil
}

func (f *fakeBrowserBackend) Snapshot(_ context.Context, opts browser.SnapshotOptions) (cua.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.snapOpts = append(f.snapOpts, opts)
	if f.snapErr != nil {
		return cua.Snapshot{}, f.snapErr
	}
	return f.snap, nil
}

func (f *fakeBrowserBackend) Act(_ context.Context, _ string, snapshotID string, steps []browser.Action, vision bool, hooks browser.Hooks) (browser.ActResult, error) {
	f.mu.Lock()
	f.actSnapID = snapshotID
	f.actSteps = slices.Clone(steps)
	f.actVision = vision
	snap := f.snap
	postSnap := f.postActSnap
	actErr := f.actErr
	actRes := f.actRes
	onStep := f.onActStep
	f.mu.Unlock()

	if actErr != nil {
		return actRes, actErr
	}
	if actRes.Snapshot.ID != "" || actRes.Completed > 0 || actRes.EvalOutput != "" {
		return actRes, nil
	}

	elemBounds := make(map[string]cua.Rect, len(snap.Elements))
	for _, el := range snap.Elements {
		elemBounds[normalizeRef(el.Ref)] = el.Bounds
	}
	for i, step := range steps {
		if hooks.ShouldInterrupt != nil {
			if reason, stop := hooks.ShouldInterrupt(); stop {
				return browser.ActResult{
					Completed:       i,
					Interrupted:     true,
					InterruptReason: reason,
					Snapshot:        postSnap,
				}, nil
			}
		}
		var boundsPtr *cua.Rect
		if ref := normalizeRef(step.Ref); ref != "" {
			if b, ok := elemBounds[ref]; ok {
				cp := b
				boundsPtr = &cp
			}
		}
		if hooks.OnStep != nil {
			hooks.OnStep(i, step, boundsPtr)
		}
		if onStep != nil {
			onStep(i, step)
		}
	}
	return browser.ActResult{
		Completed: len(steps),
		Snapshot:  postSnap,
	}, nil
}

func (f *fakeBrowserBackend) EndSession(context.Context) {
	f.mu.Lock()
	f.endSessions++
	f.mu.Unlock()
}

func (f *fakeBrowserBackend) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func (f *fakeBrowserBackend) backend() *browserBackend {
	return &browserBackend{
		tabs:        f.Tabs,
		openTab:     f.OpenTab,
		activateTab: f.ActivateTab,
		closeTab:    f.CloseTab,
		endSession:  f.EndSession,
		snapshot:    f.Snapshot,
		act:         f.Act,
		close:       f.Close,
	}
}

func startHudSSESubscription(t *testing.T, srv *host.HudServer) (*sseRecorder, func()) {
	t.Helper()
	tok := strings.Trim(srv.PathPrefix(), "/")
	sseCtx, sseCancel := context.WithCancel(t.Context())
	sw := &sseRecorder{header: make(http.Header), chunks: make(chan string, 16)}
	sseDone := make(chan struct{})
	go func() {
		defer close(sseDone)
		srv.Handler().ServeHTTP(sw, httptest.NewRequestWithContext(sseCtx, http.MethodGet, "/"+tok+"/events", nil))
	}()
	initChunk := <-sw.chunks
	if !strings.Contains(initChunk, `"phase":"idle"`) {
		t.Fatalf("initial SSE chunk = %q, want idle", initChunk)
	}
	return sw, func() {
		sseCancel()
		<-sseDone
	}
}

func decodeSSEHudView(t *testing.T, chunk string) host.HudView {
	t.Helper()
	payload := strings.TrimSpace(strings.TrimPrefix(chunk, "data: "))
	var view host.HudView
	if err := json.Unmarshal([]byte(payload), &view); err != nil {
		t.Fatalf("unmarshal SSE chunk %q: %v", chunk, err)
	}
	return view
}

// Pipeline: Duck HUD broadcasts step highlights and halts ScreenAct on human takeover signal
func TestPipelineDuckHUDBroadcastsStepHighlightsAndHaltsScreenActOnHumanTakeoverSignal(t *testing.T) {
	t.Parallel()

	threeSteps := []ui.Action{
		{Kind: ui.ActionClick, Ref: "@e1"},
		{Kind: ui.ActionFill, Ref: "@e2", Text: "hello"},
		{Kind: ui.ActionPress, Key: "Return"},
	}

	t.Run("physical_mouse_displacement", func(t *testing.T) {
		t.Parallel()
		srv, err := host.NewHudServer(host.HudConfig{NodeName: "workstation"})
		if err != nil {
			t.Fatalf("NewHudServer: %v", err)
		}
		sw, stopSSE := startHudSSESubscription(t, srv)
		defer stopSSE()

		drv := &fakeDesktopDriver{
			cursorX:         10,
			cursorY:         10,
			cursorOK:        true,
			interruptReason: "owner moved mouse",
			snap: cua.Snapshot{
				ID: "ss-1",
				Elements: []cua.Element{
					{Ref: "e1", Role: "button", Name: "Go", Bounds: cua.Rect{X: 100, Y: 100, W: 80, H: 30}},
					{Ref: "e2", Role: "textbox", Name: "Input", Bounds: cua.Rect{X: 200, Y: 200, W: 120, H: 32}},
				},
			},
			postActSnap: cua.Snapshot{
				ID: "ss-after-mouse",
				Elements: []cua.Element{
					{Ref: "e1", Role: "button", Name: "Go", Bounds: cua.Rect{X: 100, Y: 100, W: 80, H: 30}},
				},
			},
		}

		scr := newScreenWithOpen(func() (desktop.Driver, error) { return drv, nil }, srv)
		if _, err := scr.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{}); err != nil {
			t.Fatalf("ScreenSnapshot: %v", err)
		}
		snapStepView := decodeSSEHudView(t, <-sw.chunks)
		if snapStepView.ActStep != "Capture screen snapshot" || snapStepView.ActDomain != host.ActDomainScreen {
			t.Fatalf("snapshot SSE view = %+v", snapStepView)
		}
		if snapClearView := decodeSSEHudView(t, <-sw.chunks); snapClearView.ActStep != "" {
			t.Fatalf("snapshot clear SSE view = %+v", snapClearView)
		}

		res, err := scr.ScreenAct(t.Context(), ui.ActRequest{
			SnapshotID: "ss-1",
			Steps:      threeSteps,
		})
		if err != nil {
			t.Fatalf("ScreenAct: %v", err)
		}
		if res.Completed != 1 || !res.Interrupted || res.InterruptReason != "owner moved mouse" || res.Snapshot.ID != "ss-after-mouse" {
			t.Fatalf("ScreenAct result = %+v, want Completed=1 Interrupted=true owner moved mouse", res)
		}
		if !slices.Equal(drv.executed, []int{0}) {
			t.Fatalf("executed steps = %v, want [0]", drv.executed)
		}

		stepView := decodeSSEHudView(t, <-sw.chunks)
		if !strings.Contains(stepView.ActStep, "Step 1/3:") || stepView.ActTarget == nil ||
			*stepView.ActTarget != (host.HudRect{X: 100, Y: 100, W: 80, H: 30}) {
			t.Fatalf("step SSE view = %+v", stepView)
		}
		clearView := decodeSSEHudView(t, <-sw.chunks)
		if clearView.ActStep != "" || clearView.ActTarget != nil {
			t.Fatalf("exit SSE view did not clear HUD highlight: %+v", clearView)
		}
	})

	t.Run("soft_pause_auto_resume", func(t *testing.T) {
		t.Parallel()
		srv, err := host.NewHudServer(host.HudConfig{NodeName: "workstation"})
		if err != nil {
			t.Fatalf("NewHudServer: %v", err)
		}
		sw, stopSSE := startHudSSESubscription(t, srv)
		defer stopSSE()

		drv := &fakeDesktopDriver{
			softPause: true,
			snap: cua.Snapshot{
				ID: "ss-soft",
				Elements: []cua.Element{
					{Ref: "e1", Role: "button", Name: "Go", Bounds: cua.Rect{X: 100, Y: 100, W: 80, H: 30}},
					{Ref: "e2", Role: "textbox", Name: "Input", Bounds: cua.Rect{X: 200, Y: 200, W: 120, H: 32}},
				},
			},
			postActSnap: cua.Snapshot{ID: "ss-soft-done"},
		}
		scr := newScreenWithOpen(func() (desktop.Driver, error) { return drv, nil }, srv)
		res, err := scr.ScreenAct(t.Context(), ui.ActRequest{SnapshotID: "ss-soft", Steps: threeSteps})
		if err != nil || res.Completed != 3 || res.Interrupted || res.Snapshot.ID != "ss-soft-done" {
			t.Fatalf("soft-pause ScreenAct = (%+v, %v), want Completed=3 Interrupted=false", res, err)
		}
		_ = decodeSSEHudView(t, <-sw.chunks) // Step 1/3
		pausedView := decodeSSEHudView(t, <-sw.chunks)
		if pausedView.ActState != host.ActStatePaused || pausedView.ActStep != "Mouse moved — resuming when idle…" {
			t.Fatalf("paused SSE view = %+v", pausedView)
		}
		resumedView := decodeSSEHudView(t, <-sw.chunks)
		if resumedView.ActState != host.ActStateActive || !strings.Contains(resumedView.ActStep, "Step 1/3:") {
			t.Fatalf("resumed SSE view = %+v", resumedView)
		}
	})

	t.Run("hud_stop_act", func(t *testing.T) {
		t.Parallel()
		srv, err := host.NewHudServer(host.HudConfig{NodeName: "workstation"})
		if err != nil {
			t.Fatalf("NewHudServer: %v", err)
		}
		sw, stopSSE := startHudSSESubscription(t, srv)
		defer stopSSE()

		drv := &fakeDesktopDriver{
			cursorX:  50,
			cursorY:  50,
			cursorOK: true,
			snap: cua.Snapshot{
				ID: "ss-2",
				Elements: []cua.Element{
					{Ref: "e1", Role: "button", Name: "Go", Bounds: cua.Rect{X: 120, Y: 140, W: 60, H: 24}},
					{Ref: "e2", Role: "textbox", Name: "Input", Bounds: cua.Rect{X: 200, Y: 200, W: 120, H: 32}},
				},
			},
			postActSnap: cua.Snapshot{ID: "ss-after-stop"},
		}
		drv.onStep = func(idx int, _ cua.Action, _ *cua.Rect) {
			if idx == 0 {
				srv.ApplyAction("stop_act")
			}
		}

		scr := newScreenWithOpen(func() (desktop.Driver, error) { return drv, nil }, srv)
		if _, err := scr.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{}); err != nil {
			t.Fatalf("ScreenSnapshot: %v", err)
		}
		if snapStepView := decodeSSEHudView(t, <-sw.chunks); snapStepView.ActStep != "Capture screen snapshot" {
			t.Fatalf("snapshot SSE view = %+v", snapStepView)
		}
		if snapClearView := decodeSSEHudView(t, <-sw.chunks); snapClearView.ActStep != "" {
			t.Fatalf("snapshot clear SSE view = %+v", snapClearView)
		}

		res, err := scr.ScreenAct(t.Context(), ui.ActRequest{
			SnapshotID: "ss-2",
			Steps:      threeSteps,
		})
		if err != nil {
			t.Fatalf("ScreenAct: %v", err)
		}
		if res.Completed != 1 || !res.Interrupted || res.InterruptReason != "stopped from Duck HUD" || res.Snapshot.ID != "ss-after-stop" {
			t.Fatalf("ScreenAct result = %+v, want Completed=1 Interrupted=true stopped from Duck HUD", res)
		}
		if !slices.Equal(drv.executed, []int{0}) {
			t.Fatalf("executed steps = %v, want [0]", drv.executed)
		}

		stepView := decodeSSEHudView(t, <-sw.chunks)
		if !strings.Contains(stepView.ActStep, "Step 1/3:") || stepView.ActTarget == nil ||
			*stepView.ActTarget != (host.HudRect{X: 120, Y: 140, W: 60, H: 24}) {
			t.Fatalf("step SSE view = %+v", stepView)
		}
		clearView := decodeSSEHudView(t, <-sw.chunks)
		if clearView.ActStep != "" || clearView.ActTarget != nil {
			t.Fatalf("exit SSE view did not clear HUD highlight: %+v", clearView)
		}
	})
}

func TestScreenUnavailableRecoveryAndOperations(t *testing.T) {
	t.Parallel()

	t.Run("displayless_env_unavailable", func(t *testing.T) {
		t.Parallel()
		noDisplayEnv := func(string) (string, bool) { return "", false }
		scr := NewScreen(t.TempDir(), noDisplayEnv, nil)
		if _, err := scr.ScreenWindows(t.Context(), ui.WindowsRequest{}); !errors.Is(err, ui.ErrUnavailable) {
			t.Fatalf("ScreenWindows(displayless) = %v, want ui.ErrUnavailable", err)
		}
		if _, err := scr.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{}); !errors.Is(err, ui.ErrUnavailable) {
			t.Fatalf("ScreenSnapshot(displayless) = %v, want ui.ErrUnavailable", err)
		}
		if _, err := scr.ScreenAct(t.Context(), ui.ActRequest{Steps: []ui.Action{{Kind: ui.ActionWaitSettle}}}); !errors.Is(err, ui.ErrUnavailable) {
			t.Fatalf("ScreenAct(displayless) = %v, want ui.ErrUnavailable", err)
		}
	})

	t.Run("lazy_recovery_windows_snapshot_partial_act_close", func(t *testing.T) {
		t.Parallel()
		drv := &fakeDesktopDriver{
			windows: []desktop.Window{
				{ID: "w1", Title: "Editor", App: "code", Focused: true, Monitor: 1, Bounds: cua.Rect{X: 10, Y: 20, W: 800, H: 600}},
			},
			snap: cua.Snapshot{
				ID:     "ss-1",
				Title:  "Editor",
				JPEG:   []byte{0xff, 0xd8},
				Width:  800,
				Height: 600,
				Elements: []cua.Element{
					{Ref: "e1", Role: "button", Name: "Save", States: []string{"enabled"}, Bounds: cua.Rect{X: 50, Y: 60, W: 70, H: 28}},
					{Ref: "e2", Role: "panel", Name: "DropZone", Bounds: cua.Rect{X: 300, Y: 400, W: 100, H: 40}},
				},
			},
			postActSnap: cua.Snapshot{
				ID:    "ss-partial",
				Title: "Partial",
				JPEG:  []byte{0xff, 0xd9},
			},
		}

		attempts := 0
		scr := newScreenWithOpen(func() (desktop.Driver, error) {
			attempts++
			if attempts == 1 {
				return nil, fmt.Errorf("display missing: %w", desktop.ErrNoDisplay)
			}
			return drv, nil
		}, nil)

		if _, err := scr.ScreenWindows(t.Context(), ui.WindowsRequest{}); !errors.Is(err, ui.ErrUnavailable) {
			t.Fatalf("first ScreenWindows = %v, want ui.ErrUnavailable", err)
		}
		wins, err := scr.ScreenWindows(t.Context(), ui.WindowsRequest{FocusWindowID: "w1"})
		if err != nil || len(wins) != 1 || wins[0].ID != "w1" || !slices.Equal(drv.focusCalls, []string{"w1"}) {
			t.Fatalf("second ScreenWindows = (%+v, %v), focus=%v", wins, err, drv.focusCalls)
		}

		snap, err := scr.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{
			WindowID: "w1",
			Vision:   true,
			Marks:    true,
			Crop:     &ui.Rect{X: 1, Y: 2, W: 300, H: 200},
			MaxEdge:  1024,
		})
		if err != nil || snap.ID != "ss-1" || snap.Elements[0].Ref != "@e1" || len(drv.snapReqs) != 1 ||
			drv.snapReqs[0].Crop == nil || *drv.snapReqs[0].Crop != (cua.Rect{X: 1, Y: 2, W: 300, H: 200}) {
			t.Fatalf("ScreenSnapshot = (%+v, %v), reqs=%+v", snap, err, drv.snapReqs)
		}

		drv.actErr = errors.New("stale ref @e2")
		res, err := scr.ScreenAct(t.Context(), ui.ActRequest{
			WindowID:   "w1",
			SnapshotID: "ss-1",
			Steps: []ui.Action{
				{Kind: ui.ActionClick, Ref: "@e1"},
				{Kind: ui.ActionClick, Ref: "@e2"},
			},
			Vision: true,
		})
		if err == nil || !strings.Contains(err.Error(), "stale ref @e2") || res.Completed != 1 || res.Snapshot.ID != "ss-partial" || len(res.Snapshot.JPEG) == 0 {
			t.Fatalf("ScreenAct mid-batch failure = (%+v, %v)", res, err)
		}

		// ScreenAct rejects browser-only action kinds and unknown drag ToRef before execution.
		if _, err := scr.ScreenAct(t.Context(), ui.ActRequest{Steps: []ui.Action{{Kind: ui.ActionNavigate, Text: "https://duq.dev"}}}); err == nil {
			t.Fatal("expected ScreenAct to reject browser-only ActionNavigate")
		}
		if _, err := scr.ScreenAct(t.Context(), ui.ActRequest{SnapshotID: "ss-1", Steps: []ui.Action{{Kind: ui.ActionDrag, Ref: "@e1", ToRef: "@missing"}}}); err == nil {
			t.Fatal("expected ScreenAct to reject unknown drag ToRef")
		}

		if err := scr.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if !drv.closed {
			t.Fatalf("expected underlying driver to be closed")
		}
		if _, err := scr.ScreenWindows(t.Context(), ui.WindowsRequest{}); err == nil {
			t.Fatalf("ScreenWindows after Close = nil, want error")
		}
	})
}

func TestBrowserConfigResolutionAndHelpers(t *testing.T) {
	t.Parallel()

	t.Run("mode_resolution", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name     string
			cfg      BrowserConfig
			goos     string
			wantMode browser.Mode
			wantErr  bool
		}{
			{name: "explicit_attach", cfg: BrowserConfig{Mode: " ATTACH ", CDPEndpoint: "ws://127.0.0.1:9222/devtools/browser/1"}, goos: "linux", wantMode: browser.ModeAttach},
			{name: "explicit_managed", cfg: BrowserConfig{Mode: "Managed", ProfileDir: t.TempDir()}, goos: "linux", wantMode: browser.ModeManaged},
			{name: "explicit_auto", cfg: BrowserConfig{Mode: " AUTO ", ProfileDir: t.TempDir()}, goos: "linux", wantMode: browser.ModeAuto},
			{name: "auto_with_endpoint", cfg: BrowserConfig{CDPEndpoint: "http://127.0.0.1:9222"}, goos: "linux", wantMode: browser.ModeAttach},
			{name: "auto_headless_without_endpoint", cfg: BrowserConfig{ProfileDir: t.TempDir()}, goos: "linux", wantMode: browser.ModeManaged},
			{name: "auto_headed_linux_display", cfg: BrowserConfig{ProfileDir: t.TempDir(), Env: func(k string) (string, bool) { return ":0", k == "DISPLAY" }}, goos: "linux", wantMode: browser.ModeAuto},
			{name: "auto_headed_windows", cfg: BrowserConfig{ProfileDir: t.TempDir()}, goos: "windows", wantMode: browser.ModeAuto},
			{name: "auto_headed_darwin", cfg: BrowserConfig{ProfileDir: t.TempDir()}, goos: "darwin", wantMode: browser.ModeAuto},
			{name: "invalid_mode", cfg: BrowserConfig{Mode: "bogus"}, goos: "linux", wantErr: true},
		} {
			got, err := resolveBrowserConfig(tc.cfg, tc.goos, os.UserConfigDir)
			if tc.wantErr {
				if !errors.Is(err, ui.ErrUnavailable) {
					t.Errorf("%s: err = %v, want ui.ErrUnavailable", tc.name, err)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s: resolveBrowserConfig = %v", tc.name, err)
			}
			if got.Mode != tc.wantMode {
				t.Errorf("%s: Mode = %q, want %q", tc.name, got.Mode, tc.wantMode)
			}
		}
	})

	t.Run("attach_devtools_active_port_and_recovery", func(t *testing.T) {
		t.Parallel()
		profileDir := t.TempDir()
		var opened []browser.Config
		fb := &fakeBrowserBackend{tabs: []browser.Tab{{ID: "t1", Active: true}}}
		b := newBrowserWithOpen(BrowserConfig{Mode: "attach", ProfileDir: profileDir}, func(cfg browser.Config) *browserBackend {
			opened = append(opened, cfg)
			return fb.backend()
		})

		_, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList})
		if !errors.Is(err, ui.ErrUnavailable) || !strings.Contains(err.Error(), "chrome://inspect/#remote-debugging") {
			t.Fatalf("missing DevToolsActivePort err = %v, want ui.ErrUnavailable with chrome://inspect/#remote-debugging", err)
		}

		portFile := filepath.Join(profileDir, "DevToolsActivePort")
		if err := os.WriteFile(portFile, []byte("9222\n/devtools/browser/abc\n"), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		tabs, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList})
		if err != nil || len(tabs) != 1 || tabs[0].ID != "t1" {
			t.Fatalf("BrowserTabs after writing DevToolsActivePort = (%+v, %v)", tabs, err)
		}
		if len(opened) != 1 || opened[0].CDPEndpoint != "" || opened[0].UserDataDir != profileDir {
			t.Fatalf("opened configs = %+v, want CDPEndpoint empty and UserDataDir=%q", opened, profileDir)
		}

		// Runtime DevToolsActivePort / remote-debugging failures also map to ui.ErrUnavailable.
		fb.mu.Lock()
		fb.tabsErr = errors.New("browser: read /tmp/DevToolsActivePort (enable remote debugging at chrome://inspect/#remote-debugging): file does not exist")
		fb.mu.Unlock()
		if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); !errors.Is(err, ui.ErrUnavailable) {
			t.Fatalf("runtime DevToolsActivePort err = %v, want ui.ErrUnavailable", err)
		}
	})

	t.Run("default_attach_profile_dirs", func(t *testing.T) {
		t.Parallel()
		cfgDir := func() (string, error) { return "/cfg", nil }
		xdgEnv := func(k string) (string, bool) {
			if k == "XDG_CONFIG_HOME" {
				return "/xdg", true
			}
			return "", false
		}
		homeEnv := func(k string) (string, bool) {
			if k == "HOME" {
				return "/home/alice", true
			}
			return "", false
		}
		winEnv := func(k string) (string, bool) {
			if k == "LOCALAPPDATA" {
				return `C:\Users\Alice\AppData\Local`, true
			}
			return "", false
		}
		emptyEnv := func(string) (string, bool) { return "", false }

		if got := defaultAttachProfileDir("linux", xdgEnv, cfgDir); got != filepath.Join("/xdg", "google-chrome") {
			t.Errorf("linux xdg = %q", got)
		}
		if got := defaultAttachProfileDir("linux", homeEnv, cfgDir); got != filepath.Join("/home/alice", ".config", "google-chrome") {
			t.Errorf("linux home = %q", got)
		}
		if got := defaultAttachProfileDir("linux", emptyEnv, cfgDir); got != filepath.Join("/cfg", "google-chrome") {
			t.Errorf("linux fallback = %q", got)
		}
		if got := defaultAttachProfileDir("darwin", homeEnv, nil); got != filepath.Join("/home/alice", "Library", "Application Support", "Google", "Chrome") {
			t.Errorf("darwin home = %q", got)
		}
		if got := defaultAttachProfileDir("darwin", emptyEnv, cfgDir); got != filepath.Join("/cfg", "Google", "Chrome") {
			t.Errorf("darwin = %q", got)
		}
		if got := defaultAttachProfileDir("windows", winEnv, cfgDir); got != filepath.Join(`C:\Users\Alice\AppData\Local`, "Google", "Chrome", "User Data") {
			t.Errorf("windows env = %q", got)
		}
		if got := defaultAttachProfileDir("windows", emptyEnv, cfgDir); got != filepath.Join("/cfg", "Google", "Chrome", "User Data") {
			t.Errorf("windows fallback = %q", got)
		}
	})

	t.Run("managed_headless_and_default_profile", func(t *testing.T) {
		t.Parallel()
		displayEnv := func(k string) (string, bool) {
			if k == "DISPLAY" {
				return ":0", true
			}
			return "", false
		}
		waylandEnv := func(k string) (string, bool) {
			if k == "WAYLAND_DISPLAY" {
				return "wayland-0", true
			}
			return "", false
		}
		emptyEnv := func(string) (string, bool) { return "", false }

		if defaultManagedHeadless("windows", emptyEnv) {
			t.Errorf("windows headless = true, want false")
		}
		if defaultManagedHeadless("linux", displayEnv) {
			t.Errorf("linux DISPLAY headless = true, want false")
		}
		if defaultManagedHeadless("linux", waylandEnv) {
			t.Errorf("linux WAYLAND_DISPLAY headless = true, want false")
		}
		if !defaultManagedHeadless("linux", emptyEnv) {
			t.Errorf("linux displayless headless = false, want true")
		}

		got, err := resolveBrowserConfig(BrowserConfig{Mode: "managed", Env: emptyEnv}, "linux", func() (string, error) { return "/uconf", nil })
		if err != nil {
			t.Fatalf("resolveBrowserConfig(managed): %v", err)
		}
		if got.UserDataDir != filepath.Join("/uconf", "duq-node", "browser-profile") || !got.Headless {
			t.Fatalf("managed config = %+v", got)
		}
	})
}

func TestBrowserTabsSnapshotActAndErrorMapping(t *testing.T) {
	t.Parallel()

	fb := &fakeBrowserBackend{
		tabs: []browser.Tab{
			{ID: "t1", URL: "https://a.test", Title: "A", Active: true},
		},
		openTab: browser.Tab{ID: "t2", URL: "https://b.test", Title: "B"},
		snap: cua.Snapshot{
			ID:     "bs-1",
			URL:    "https://a.test",
			Title:  "A",
			JPEG:   []byte{0xff, 0xd8},
			Width:  1280,
			Height: 800,
			Elements: []cua.Element{
				{Ref: "e1", Role: "button", Name: "DragSource", States: []string{"enabled"}, Bounds: cua.Rect{X: 10, Y: 20, W: 40, H: 20}},
				{Ref: "e2", Role: "region", Name: "DropTarget", Bounds: cua.Rect{X: 100, Y: 200, W: 60, H: 40}},
			},
		},
		postActSnap: cua.Snapshot{
			ID: "bs-2",
			Elements: []cua.Element{
				{Ref: "@e3", Role: "status", Name: "Done"},
			},
		},
	}

	b := newBrowserWithOpen(BrowserConfig{Mode: "managed", ProfileDir: t.TempDir()}, func(browser.Config) *browserBackend {
		return fb.backend()
	})

	// TabsList and empty Op.
	for _, op := range []ui.TabsOp{"", ui.TabsList} {
		tabs, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: op})
		if err != nil || len(tabs) != 1 || tabs[0].ID != "t1" {
			t.Fatalf("BrowserTabs(%q) = (%+v, %v)", op, tabs, err)
		}
	}

	// TabsOpen when opened tab is not yet in Tabs list preserves existing tabs and appends opened tab active.
	appended, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOpen, URL: "https://b.test"})
	if err != nil || len(appended) != 2 || appended[0].Active || appended[1].ID != "t2" || !appended[1].Active || appended[1].URL != "https://b.test" {
		t.Fatalf("BrowserTabs(Open appended) = (%+v, %v)", appended, err)
	}

	// TabsOpen falls back to [opened] when Tabs() fails transiently while ctx is still alive.
	fb.mu.Lock()
	fb.tabsErr = errors.New("targets transient glitch")
	fb.mu.Unlock()
	fallbackOpened, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOpen, URL: "https://b.test"})
	fb.mu.Lock()
	fb.tabsErr = nil
	fb.mu.Unlock()
	if err != nil || len(fallbackOpened) != 1 || fallbackOpened[0].ID != "t2" || !fallbackOpened[0].Active {
		t.Fatalf("BrowserTabs(Open fallback) = (%+v, %v)", fallbackOpened, err)
	}

	// TabsOpen when opened tab IS in Tabs list overlays URL/Title/Active=true.
	fb.mu.Lock()
	fb.tabs = append(fb.tabs, browser.Tab{ID: "t2", URL: "about:blank", Title: "", Active: false})
	fb.mu.Unlock()
	overlaid, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOpen, URL: "https://b.test"})
	if err != nil || len(overlaid) != 2 || overlaid[0].Active || !overlaid[1].Active || overlaid[1].Title != "B" {
		t.Fatalf("BrowserTabs(Open overlaid) = (%+v, %v)", overlaid, err)
	}

	// TabsActivate & TabsClose.
	activated, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsActivate, TabID: "t1"})
	if err != nil || !activated[0].Active || activated[1].Active {
		t.Fatalf("BrowserTabs(Activate) = (%+v, %v)", activated, err)
	}
	closed, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsClose, TabID: "t2"})
	if err != nil || len(closed) != 1 || closed[0].ID != "t1" {
		t.Fatalf("BrowserTabs(Close) = (%+v, %v)", closed, err)
	}
	if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOp("invalid")}); err == nil {
		t.Fatalf("BrowserTabs(invalid) = nil, want error")
	}

	// Snapshot caches @e1 and @e2 bounds and prefixes @.
	snap, err := b.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{TabID: "t1", Vision: true, Marks: true, MaxEdge: 1280})
	if err != nil || snap.ID != "bs-1" || len(snap.Elements) != 2 || snap.Elements[0].Ref != "@e1" {
		t.Fatalf("BrowserSnapshot = (%+v, %v)", snap, err)
	}

	// Modifiers joining & ToRef center resolution on drag + all 13 action kinds.
	allSteps := []ui.Action{
		{Kind: ui.ActionPress, Key: "a", Modifiers: []string{"Control", "Shift"}},
		{Kind: ui.ActionPress, Key: "k", Modifiers: []string{"Command", "Option"}},
		{Kind: ui.ActionDrag, Ref: "@e1", ToRef: "@e2"},
		{Kind: ui.ActionClick, Ref: "@e1", Modifiers: []string{"Shift"}},
		{Kind: ui.ActionPress, Text: "z", Modifiers: []string{"Ctrl"}},
		{Kind: ui.ActionDrag, Ref: "@e1", ToRef: "@e2", ToX: 55, ToY: 66, HasToXY: true},
		{Kind: ui.ActionDoubleClick, Ref: "@e1"},
		{Kind: ui.ActionRightClick, Ref: "@e1"},
		{Kind: ui.ActionHover, Ref: "@e1"},
		{Kind: ui.ActionFill, Ref: "@e1", Text: "x"},
		{Kind: ui.ActionType, Text: "y"},
		{Kind: ui.ActionSelect, Ref: "@e1", Text: "opt"},
		{Kind: ui.ActionScroll, DeltaY: 120},
		{Kind: ui.ActionNavigate, Text: "https://a.test"},
		{Kind: ui.ActionEvalJS, Text: "1+1"},
		{Kind: ui.ActionWaitSettle, TimeoutMs: 50},
	}
	actRes, err := b.BrowserAct(t.Context(), ui.ActRequest{TabID: "t1", Steps: allSteps, Vision: true})
	if err != nil || actRes.Completed != len(allSteps) || actRes.Snapshot.ID != "bs-2" || actRes.Snapshot.Elements[0].Ref != "@e3" {
		t.Fatalf("BrowserAct = (%+v, %v)", actRes, err)
	}
	if fb.actSteps[0].Key != "Ctrl+Shift+a" || fb.actSteps[1].Key != "Meta+Alt+k" {
		t.Fatalf("joined modifier chords = (%q, %q)", fb.actSteps[0].Key, fb.actSteps[1].Key)
	}
	if fb.actSteps[2].ToX != 130 || fb.actSteps[2].ToY != 220 {
		t.Fatalf("drag ToRef center = (%d,%d), want (130,220)", fb.actSteps[2].ToX, fb.actSteps[2].ToY)
	}
	if fb.actSteps[3].Key != "" || fb.actSteps[4].Key != "Ctrl+z" {
		t.Fatalf("modifier fallback keys = (%q, %q), want (\"\", \"Ctrl+z\")", fb.actSteps[3].Key, fb.actSteps[4].Key)
	}
	if fb.actSteps[5].ToX != 55 || fb.actSteps[5].ToY != 66 {
		t.Fatalf("explicit HasToXY drag = (%d,%d), want (55,66)", fb.actSteps[5].ToX, fb.actSteps[5].ToY)
	}

	fb.mu.Lock()
	fb.actRes = browser.ActResult{
		Completed:       2,
		Interrupted:     true,
		InterruptReason: "user paused",
		EvalOutput:      "eval-42",
		Snapshot:        cua.Snapshot{ID: "bs-int"},
	}
	fb.mu.Unlock()
	intRes, err := b.BrowserAct(t.Context(), ui.ActRequest{TabID: "t1", Steps: []ui.Action{{Kind: ui.ActionClick, Ref: "@e1"}}})
	if err != nil || intRes.Completed != 2 || !intRes.Interrupted || intRes.InterruptReason != "user paused" || intRes.EvalOutput != "eval-42" || intRes.Snapshot.ID != "bs-int" {
		t.Fatalf("BrowserAct interrupted/eval mapping = (%+v, %v)", intRes, err)
	}

	// Invalid action kind and unknown ToRef fail fast.
	if _, err := b.BrowserAct(t.Context(), ui.ActRequest{TabID: "t1", Steps: []ui.Action{{Kind: ui.ActionKind("bogus")}}}); err == nil {
		t.Fatal("BrowserAct(invalid kind) = nil, want error")
	}
	if _, err := b.BrowserAct(t.Context(), ui.ActRequest{TabID: "t1", Steps: []ui.Action{{Kind: ui.ActionDrag, Ref: "@e1", ToRef: "@missing"}}}); err == nil {
		t.Fatal("BrowserAct(missing ToRef) = nil, want error")
	}

	// Partial ActResult preservation + missing browser binary (exec.ErrNotFound -> ui.ErrUnavailable).
	fb.mu.Lock()
	fb.actRes = browser.ActResult{Completed: 1, Snapshot: cua.Snapshot{ID: "bs-partial", JPEG: []byte{1, 2}}}
	fb.actErr = errors.New("step 1 failed")
	fb.mu.Unlock()
	partialRes, err := b.BrowserAct(t.Context(), ui.ActRequest{
		TabID: "t1",
		Steps: []ui.Action{{Kind: ui.ActionClick, Ref: "@e1"}},
	})
	if err == nil || !strings.Contains(err.Error(), "step 1 failed") || partialRes.Completed != 1 || partialRes.Snapshot.ID != "bs-partial" {
		t.Fatalf("BrowserAct(partial) = (%+v, %v)", partialRes, err)
	}

	missingBin := newBrowserWithOpen(BrowserConfig{Mode: "managed", ProfileDir: t.TempDir()}, func(browser.Config) *browserBackend {
		return newEngineBackend(browser.New(browser.Config{
			Mode:        browser.ModeManaged,
			BinaryPath:  "duq-nonexistent-chrome-binary",
			UserDataDir: t.TempDir(),
			Headless:    true,
		}))
	})
	t.Cleanup(func() {
		if cErr := missingBin.Close(); cErr != nil {
			t.Errorf("missingBin.Close: %v", cErr)
		}
	})
	if idleTabs, err := missingBin.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); err != nil || len(idleTabs) != 0 {
		t.Fatalf("BrowserTabs(idle list) = (%+v, %v), want empty nil", idleTabs, err)
	}
	if _, err := missingBin.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOpen, URL: "about:blank"}); !errors.Is(err, ui.ErrUnavailable) {
		t.Fatalf("BrowserTabs(open missing binary) = %v, want ui.ErrUnavailable", err)
	}

	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !fb.closed {
		t.Fatalf("expected backend Close to be called")
	}
	if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); err == nil {
		t.Fatalf("BrowserTabs after Close = nil, want error")
	}
}

func TestScreenHelperBranchesAndCacheEviction(t *testing.T) {
	t.Parallel()

	rect := &cua.Rect{X: 10, Y: 20, W: 40, H: 60}
	for _, tc := range []struct {
		name   string
		act    cua.Action
		bounds *cua.Rect
		wantX  int
		wantY  int
		wantOK bool
		label  string
	}{
		{name: "drag", act: cua.Action{Kind: cua.ActDrag, X: 1, Y: 2, ToX: 90, ToY: 95}, bounds: nil, wantX: 90, wantY: 95, wantOK: true, label: "drag (1,2)->(90,95)"},
		{name: "click_with_bounds", act: cua.Action{Kind: cua.ActClick, Ref: "e1"}, bounds: rect, wantX: 30, wantY: 50, wantOK: true, label: "click @e1"},
		{name: "hover_xy", act: cua.Action{Kind: cua.ActHover, X: 15, Y: 25}, bounds: nil, wantX: 15, wantY: 25, wantOK: true, label: "hover (15,25)"},
		{name: "scroll_untargeted", act: cua.Action{Kind: cua.ActScroll, DeltaY: 50}, bounds: nil, wantX: 0, wantY: 0, wantOK: false, label: "scroll"},
		{name: "fill_targeted", act: cua.Action{Kind: cua.ActFill, Ref: "@e2"}, bounds: rect, wantX: 30, wantY: 50, wantOK: true, label: "fill @e2"},
		{name: "press_key_only", act: cua.Action{Kind: cua.ActPress, Key: "Return"}, bounds: nil, wantX: 0, wantY: 0, wantOK: false, label: "press Return"},
		{name: "wait_settle", act: cua.Action{Kind: cua.ActWaitSettle}, bounds: nil, wantX: 0, wantY: 0, wantOK: false, label: "wait_settle"},
		{name: "unknown_kind", act: cua.Action{Kind: cua.ActionKind("other")}, bounds: nil, wantX: 0, wantY: 0, wantOK: false, label: "other"},
	} {
		x, y, ok := agentCursorTarget(tc.act, tc.bounds)
		if x != tc.wantX || y != tc.wantY || ok != tc.wantOK {
			t.Errorf("%s: agentCursorTarget = (%d, %d, %v), want (%d, %d, %v)", tc.name, x, y, ok, tc.wantX, tc.wantY, tc.wantOK)
		}
		if gotLabel := formatStepLabel(tc.act); gotLabel != tc.label {
			t.Errorf("%s: formatStepLabel = %q, want %q", tc.name, gotLabel, tc.label)
		}
	}

	if toHudRect(nil) != nil {
		t.Fatal("toHudRect(nil) != nil")
	}

	cache := newSnapshotCache()
	for i := range maxCachedUISnapshots + 4 {
		cache.record(cua.Snapshot{
			ID:       fmt.Sprintf("snap-%d", i),
			Elements: []cua.Element{{Ref: "e1", Bounds: cua.Rect{X: i, Y: i, W: 10, H: 10}}},
		})
	}
	if _, ok := cache.lookupBounds("snap-0", "@e1"); ok {
		t.Fatal("expected snap-0 to be evicted")
	}
	if b, ok := cache.lookupBounds("", "@e1"); !ok || b.X != maxCachedUISnapshots+3 {
		t.Fatalf("latest lookupBounds = (%+v, %v)", b, ok)
	}

	nilEnvScreen := NewScreen(t.TempDir(), nil, nil)
	if _, err := nilEnvScreen.ScreenWindows(t.Context(), ui.WindowsRequest{}); !errors.Is(err, ui.ErrUnavailable) {
		t.Fatalf("NewScreen(nil env) = %v, want ui.ErrUnavailable", err)
	}
	if err := nilEnvScreen.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := nilEnvScreen.Close(); err != nil {
		t.Fatalf("idempotent second Close: %v", err)
	}

	idleBrowser := NewBrowser(BrowserConfig{ProfileDir: t.TempDir()})
	if err := idleBrowser.Close(); err != nil {
		t.Fatalf("first Browser.Close: %v", err)
	}
	if err := idleBrowser.Close(); err != nil {
		t.Fatalf("second Browser.Close: %v", err)
	}
}

func TestScreenFocusAndBrowserHudActivityAndStopTakeover(t *testing.T) {
	t.Parallel()
	srv, err := host.NewHudServer(host.HudConfig{NodeName: "laptop"})
	if err != nil {
		t.Fatalf("NewHudServer: %v", err)
	}
	sw, stopSSE := startHudSSESubscription(t, srv)
	defer stopSSE()

	// 1. ScreenWindows(FocusWindowID) emits "Focus window <id>" in SCREEN domain, while plain list emits nothing.
	drv := &fakeDesktopDriver{
		windows: []desktop.Window{{ID: "0x42", Title: "Terminal", Focused: true}},
	}
	scr := newScreenWithOpen(func() (desktop.Driver, error) { return drv, nil }, srv)
	if _, err := scr.ScreenWindows(t.Context(), ui.WindowsRequest{FocusWindowID: "0x42"}); err != nil {
		t.Fatalf("ScreenWindows(focus): %v", err)
	}
	focusStep := decodeSSEHudView(t, <-sw.chunks)
	if focusStep.ActDomain != host.ActDomainScreen || focusStep.ActState != host.ActStateActive || focusStep.ActStep != "Focus window 0x42" {
		t.Fatalf("focus SSE view = %+v", focusStep)
	}
	if focusClear := decodeSSEHudView(t, <-sw.chunks); focusClear.ActStep != "" {
		t.Fatalf("focus clear SSE view = %+v", focusClear)
	}

	// 2. BrowserTabs(TabsOpen) emits "Open tab <url>" in BROWSER domain, and BrowserAct supports HUD stop_act takeover.
	fb := &fakeBrowserBackend{
		openTab: browser.Tab{ID: "t1", URL: "https://duq.dev", Title: "Duq", Active: true},
		snap: cua.Snapshot{
			ID: "bs-hud",
			Elements: []cua.Element{
				{Ref: "e1", Role: "button", Name: "Submit", Bounds: cua.Rect{X: 30, Y: 40, W: 90, H: 28}},
			},
		},
		postActSnap: cua.Snapshot{ID: "bs-stopped"},
	}
	fb.onActStep = func(idx int, _ browser.Action) {
		if idx == 0 {
			srv.ApplyAction("stop_act")
		}
	}
	b := newBrowserWithOpen(BrowserConfig{Mode: "managed", ProfileDir: t.TempDir(), Hud: srv}, func(browser.Config) *browserBackend {
		return fb.backend()
	})
	if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOpen, URL: "https://duq.dev"}); err != nil {
		t.Fatalf("BrowserTabs(Open): %v", err)
	}
	openStep := decodeSSEHudView(t, <-sw.chunks)
	if openStep.ActDomain != host.ActDomainBrowser || openStep.ActState != host.ActStateActive || openStep.ActStep != "Open tab https://duq.dev" {
		t.Fatalf("browser open SSE view = %+v", openStep)
	}
	if openClear := decodeSSEHudView(t, <-sw.chunks); openClear.ActStep != "" {
		t.Fatalf("browser open clear SSE view = %+v", openClear)
	}

	if _, err := b.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{TabID: "t1"}); err != nil {
		t.Fatalf("BrowserSnapshot: %v", err)
	}
	res, err := b.BrowserAct(t.Context(), ui.ActRequest{
		TabID:      "t1",
		SnapshotID: "bs-hud",
		Steps: []ui.Action{
			{Kind: ui.ActionNavigate, Text: "https://duq.dev/docs"},
			{Kind: ui.ActionClick, Ref: "@e1"},
		},
	})
	if err != nil {
		t.Fatalf("BrowserAct: %v", err)
	}
	if res.Completed != 1 || !res.Interrupted || res.InterruptReason != "stopped from Duck HUD" || res.Snapshot.ID != "bs-stopped" {
		t.Fatalf("BrowserAct stop_act takeover = %+v", res)
	}
	bStep := decodeSSEHudView(t, <-sw.chunks)
	if bStep.ActDomain != host.ActDomainBrowser || bStep.ActState != host.ActStateActive || bStep.ActStep != "Step 1/2: navigate https://duq.dev/docs" {
		t.Fatalf("browser act step SSE view = %+v", bStep)
	}
	if bClear := decodeSSEHudView(t, <-sw.chunks); bClear.ActStep != "" {
		t.Fatalf("browser act clear SSE view = %+v", bClear)
	}

	// 3. Empty TabsOpen URL defaults to about:blank, TabsList emits no HUD step, and formatBrowserStepLabel covers all branches.
	fb.onActStep = nil
	if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); err != nil {
		t.Fatalf("BrowserTabs(List): %v", err)
	}
	if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOpen}); err != nil {
		t.Fatalf("BrowserTabs(Open blank): %v", err)
	}
	if blankStep := decodeSSEHudView(t, <-sw.chunks); blankStep.ActStep != "Open tab about:blank" {
		t.Fatalf("blank open SSE view = %+v", blankStep)
	}
	if blankClear := decodeSSEHudView(t, <-sw.chunks); blankClear.ActStep != "" {
		t.Fatalf("blank open clear SSE view = %+v", blankClear)
	}
	if got := formatBrowserStepLabel(browser.Action{Kind: browser.ActionKind(ui.ActionNavigate)}); got != "navigate" {
		t.Fatalf("formatBrowserStepLabel(empty navigate) = %q", got)
	}
	if got := formatBrowserStepLabel(browser.Action{Kind: browser.ActionKind(ui.ActionEvalJS), Text: "1+1"}); got != "eval_js" {
		t.Fatalf("formatBrowserStepLabel(eval_js) = %q", got)
	}
	if got := formatBrowserStepLabel(browser.Action{Kind: browser.ActionKind(ui.ActionClick), Ref: "e1"}); got != "click @e1" {
		t.Fatalf("formatBrowserStepLabel(click) = %q", got)
	}
	if got := formatBrowserStepLabel(browser.Action{Kind: browser.ActionKind(ui.ActionWait), TimeoutMs: 2500}); got != "wait 2500ms" {
		t.Fatalf("formatBrowserStepLabel(wait) = %q", got)
	}
	if _, _, ok := agentCursorTarget(cua.Action{Kind: cua.ActionKind(ui.ActionWait), TimeoutMs: 2500}, nil); ok {
		t.Fatal("expected wait action not to move agent cursor target")
	}
}

// Pipeline: Headed node browser configures Duq presence overlay while headless browser leaves presence unset
func TestPipelineHeadedNodeBrowserConfiguresDuqPresenceOverlayWhileHeadlessBrowserLeavesPresenceUnset(t *testing.T) {
	t.Parallel()

	displayEnv := func(k string) (string, bool) {
		if k == "DISPLAY" {
			return ":0", true
		}
		return "", false
	}
	emptyEnv := func(string) (string, bool) { return "", false }
	cfgDir := func() (string, error) { return "/uconf", nil }

	headedManaged, err := resolveBrowserConfig(BrowserConfig{Mode: "managed", Env: displayEnv}, "linux", cfgDir)
	if err != nil {
		t.Fatalf("resolveBrowserConfig(headed managed): %v", err)
	}
	if headedManaged.Headless || headedManaged.PresenceLabel != "Duq" || headedManaged.PresenceColor != "#FACC15" {
		t.Fatalf("headedManaged = %+v, want Headless=false PresenceLabel=Duq PresenceColor=#FACC15", headedManaged)
	}

	winManaged, err := resolveBrowserConfig(BrowserConfig{Mode: "managed", Env: emptyEnv}, "windows", cfgDir)
	if err != nil {
		t.Fatalf("resolveBrowserConfig(windows managed): %v", err)
	}
	if winManaged.Headless || winManaged.PresenceLabel != "Duq" || winManaged.PresenceColor != "#FACC15" {
		t.Fatalf("winManaged = %+v, want Headless=false PresenceLabel=Duq PresenceColor=#FACC15", winManaged)
	}

	attached, err := resolveBrowserConfig(BrowserConfig{Mode: "attach", CDPEndpoint: "http://127.0.0.1:9222"}, "linux", cfgDir)
	if err != nil {
		t.Fatalf("resolveBrowserConfig(attach): %v", err)
	}
	if attached.PresenceLabel != "Duq" || attached.PresenceColor != "#FACC15" {
		t.Fatalf("attached = %+v, want PresenceLabel=Duq PresenceColor=#FACC15", attached)
	}

	headlessManaged, err := resolveBrowserConfig(BrowserConfig{Mode: "managed", Env: emptyEnv}, "linux", cfgDir)
	if err != nil {
		t.Fatalf("resolveBrowserConfig(headless managed): %v", err)
	}
	if !headlessManaged.Headless || headlessManaged.PresenceLabel != "" || headlessManaged.PresenceColor != "" {
		t.Fatalf("headlessManaged = %+v, want Headless=true and empty PresenceLabel/PresenceColor", headlessManaged)
	}

	// Verify persistent BROWSER · WORKING session refresh on Snapshot/Activate and immediate conclusion on Close.
	srv, err := host.NewHudServer(host.HudConfig{
		NodeName:       "laptop",
		ActNoticeHold:  host.DefaultActNoticeHold,
		ActSessionHold: host.DefaultActSessionHold,
	})
	if err != nil {
		t.Fatalf("NewHudServer: %v", err)
	}
	t.Cleanup(func() {
		if cErr := srv.Close(); cErr != nil {
			t.Errorf("srv.Close: %v", cErr)
		}
	})
	fb := &fakeBrowserBackend{
		tabs:    []browser.Tab{{ID: "t1", URL: "https://duq.dev", Active: true}},
		openTab: browser.Tab{ID: "t1", URL: "https://duq.dev", Active: true},
		snap:    cua.Snapshot{ID: "bs-1"},
	}
	b := newBrowserWithOpen(BrowserConfig{Mode: "managed", ProfileDir: t.TempDir(), Hud: srv}, func(browser.Config) *browserBackend {
		return fb.backend()
	})
	if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOpen, URL: "https://duq.dev"}); err != nil {
		t.Fatalf("BrowserTabs(Open): %v", err)
	}
	if _, err := b.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{TabID: "t1"}); err != nil {
		t.Fatalf("BrowserSnapshot: %v", err)
	}
	if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsActivate, TabID: "t1"}); err != nil {
		t.Fatalf("BrowserTabs(Activate): %v", err)
	}
	if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsClose, TabID: "t1"}); err != nil {
		t.Fatalf("BrowserTabs(Close): %v", err)
	}
	tok := strings.Trim(srv.PathPrefix(), "/")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/state", nil))
	var v host.HudView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode HudView: %v", err)
	}
	if v.ActDomain != host.ActDomainBrowser || v.ActState != host.ActStateDone {
		t.Fatalf("after TabsClose HudView = %+v, want BROWSER · done", v)
	}
}

// Pipeline: ScreenWindows and BrowserTabs start UI session presence on entry and end it immediately on end_session.
func TestPipelineScreenWindowsAndBrowserTabsStartUISessionPresenceOnEntryAndEndItImmediatelyOnEndSession(t *testing.T) {
	t.Parallel()

	readHudState := func(srv *host.HudServer) host.HudView {
		tok := strings.Trim(srv.PathPrefix(), "/")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/state", nil))
		var v host.HudView
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
			t.Fatalf("decode HudView: %v", err)
		}
		return v
	}

	srv, err := host.NewHudServer(host.HudConfig{
		NodeName:       "laptop",
		ActNoticeHold:  host.DefaultActNoticeHold,
		ActSessionHold: host.DefaultActSessionHold,
	})
	if err != nil {
		t.Fatalf("NewHudServer: %v", err)
	}
	t.Cleanup(func() {
		if cErr := srv.Close(); cErr != nil {
			t.Errorf("srv.Close: %v", cErr)
		}
	})

	// EndSession on unopened Screen and Browser returns (nil, nil) without opening drivers.
	var screenOpenCalls, browserOpenCalls int
	unopenedScreen := newScreenWithOpen(func() (desktop.Driver, error) {
		screenOpenCalls++
		return nil, errors.New("should not open")
	}, srv)
	if wins, err := unopenedScreen.ScreenWindows(t.Context(), ui.WindowsRequest{EndSession: true}); err != nil || wins != nil || screenOpenCalls != 0 {
		t.Fatalf("unopened ScreenWindows(EndSession) = (%v, %v), openCalls=%d", wins, err, screenOpenCalls)
	}
	unopenedBrowser := newBrowserWithOpen(BrowserConfig{Mode: "managed", Hud: srv}, func(browser.Config) *browserBackend {
		browserOpenCalls++
		return nil
	})
	if tabs, err := unopenedBrowser.BrowserTabs(t.Context(), ui.TabsRequest{EndSession: true}); err != nil || tabs != nil || browserOpenCalls != 0 {
		t.Fatalf("unopened BrowserTabs(EndSession) = (%v, %v), openCalls=%d", tabs, err, browserOpenCalls)
	}

	// 1. Standalone ScreenSnapshot outside a session concludes directly to SCREEN · DONE (no 12s Working linger).
	fd := &fakeDesktopDriver{
		windows: []desktop.Window{{ID: "0x41", Title: "IDE"}, {ID: "0x42", Title: "Calculator"}},
		snap:    cua.Snapshot{ID: "s1", Title: "IDE"},
	}
	scr := newScreenWithOpen(func() (desktop.Driver, error) { return fd, nil }, srv)
	if _, err := scr.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{}); err != nil {
		t.Fatalf("standalone ScreenSnapshot: %v", err)
	}
	if v := readHudState(srv); v.ActDomain != host.ActDomainScreen || v.ActState != host.ActStateDone {
		t.Fatalf("after standalone ScreenSnapshot HudView = %+v, want SCREEN · done", v)
	}

	// 2. ScreenWindows starts SCREEN · WORKING, ScreenSnapshot inside session keeps WORKING, and CloseWindowIDs + EndSession closes temporary windows and concludes to DONE.
	if _, err := scr.ScreenWindows(t.Context(), ui.WindowsRequest{}); err != nil {
		t.Fatalf("ScreenWindows: %v", err)
	}
	if v := readHudState(srv); v.ActDomain != host.ActDomainScreen || v.ActState != host.ActStateWorking {
		t.Fatalf("after ScreenWindows HudView = %+v, want SCREEN · working", v)
	}
	if _, err := scr.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{}); err != nil {
		t.Fatalf("in-session ScreenSnapshot: %v", err)
	}
	if v := readHudState(srv); v.ActDomain != host.ActDomainScreen || v.ActState != host.ActStateWorking {
		t.Fatalf("after in-session ScreenSnapshot HudView = %+v, want SCREEN · working", v)
	}
	if _, err := scr.ScreenWindows(t.Context(), ui.WindowsRequest{CloseWindowIDs: []string{"0x42"}, EndSession: true}); err != nil {
		t.Fatalf("ScreenWindows(CloseWindowIDs+EndSession): %v", err)
	}
	if v := readHudState(srv); v.ActDomain != host.ActDomainScreen || v.ActState != host.ActStateDone {
		t.Fatalf("after ScreenWindows(EndSession) HudView = %+v, want SCREEN · done", v)
	}
	if rem, err := scr.ScreenWindows(t.Context(), ui.WindowsRequest{}); err != nil || len(rem) != 1 || rem[0].ID != "0x41" {
		t.Fatalf("remaining windows after CloseWindowIDs = %+v, err=%v, want [0x41]", rem, err)
	}
	if _, err := scr.ScreenWindows(t.Context(), ui.WindowsRequest{EndSession: true}); err != nil {
		t.Fatalf("ScreenWindows(EndSession): %v", err)
	}

	// 3. BrowserTabs(TabsList) starts BROWSER · WORKING immediately, BrowserSnapshot refreshes it, and BrowserTabs(EndSession: true) concludes to BROWSER · DONE.
	fb := &fakeBrowserBackend{snap: cua.Snapshot{ID: "b1", URL: "https://duq.dev"}}
	br := newBrowserWithOpen(BrowserConfig{Mode: "managed", ProfileDir: t.TempDir(), Hud: srv}, func(browser.Config) *browserBackend {
		return fb.backend()
	})
	if _, err := br.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); err != nil {
		t.Fatalf("BrowserTabs(TabsList): %v", err)
	}
	if v := readHudState(srv); v.ActDomain != host.ActDomainBrowser || v.ActState != host.ActStateWorking {
		t.Fatalf("after BrowserTabs(TabsList) HudView = %+v, want BROWSER · working", v)
	}
	if _, err := br.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{}); err != nil {
		t.Fatalf("in-session BrowserSnapshot: %v", err)
	}
	if v := readHudState(srv); v.ActDomain != host.ActDomainBrowser || v.ActState != host.ActStateWorking {
		t.Fatalf("after in-session BrowserSnapshot HudView = %+v, want BROWSER · working", v)
	}
	if _, err := br.BrowserTabs(t.Context(), ui.TabsRequest{EndSession: true}); err != nil {
		t.Fatalf("BrowserTabs(EndSession): %v", err)
	}
	if fb.endSessions != 1 {
		t.Fatalf("fb.endSessions = %d, want 1", fb.endSessions)
	}
	if v := readHudState(srv); v.ActDomain != host.ActDomainBrowser || v.ActState != host.ActStateDone {
		t.Fatalf("after BrowserTabs(EndSession) HudView = %+v, want BROWSER · done", v)
	}
	if err := br.Close(); err != nil {
		t.Fatalf("br.Close: %v", err)
	}
	if _, err := br.BrowserTabs(t.Context(), ui.TabsRequest{EndSession: true}); err != nil || fb.endSessions != 1 {
		t.Fatalf("after br.Close BrowserTabs(EndSession) = %v, endSessions=%d, want 1", err, fb.endSessions)
	}
	nilEndSessionBr := newBrowserWithOpen(BrowserConfig{Mode: "managed", ProfileDir: t.TempDir(), Hud: srv}, func(browser.Config) *browserBackend {
		return &browserBackend{tabs: fb.Tabs}
	})
	if _, err := nilEndSessionBr.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); err != nil {
		t.Fatalf("nilEndSessionBr.BrowserTabs(TabsList): %v", err)
	}
	if _, err := nilEndSessionBr.BrowserTabs(t.Context(), ui.TabsRequest{EndSession: true}); err != nil {
		t.Fatalf("nilEndSessionBr.BrowserTabs(EndSession): %v", err)
	}
}

// Pipeline: Headed node browser defaults to ModeAuto and installs Chrome extension bridge
func TestBrowserExtensionInstallBridgeStdioAndAutoConfig(t *testing.T) {
	t.Parallel()

	// 1. Error paths on empty executable and unresolvable config dir.
	emptyEnv := func(string) (string, bool) { return "", false }
	failCfgDir := func() (string, error) { return "", errors.New("no config dir") }
	if _, err := installBrowserExtensionForOS("   ", "linux", emptyEnv, os.UserConfigDir, true); err == nil {
		t.Fatal("expected error for empty executable")
	}
	if _, err := installBrowserExtensionForOS("/opt/duq/duq-node", "linux", emptyEnv, failCfgDir, true); err == nil {
		t.Fatal("expected error when config dir cannot be resolved")
	}
	if err := serveBrowserBridgeForOS(t.Context(), "linux", emptyEnv, failCfgDir, strings.NewReader(""), io.Discard); err == nil {
		t.Fatal("expected ServeBrowserBridge error when config dir cannot be resolved")
	}

	// 2. Cross-OS unpacked extension and Native Messaging host installation (Linux, macOS, Windows).
	for _, tc := range []struct {
		goos      string
		env       func(string) map[string]string
		wantHosts int
	}{
		{
			goos:      "linux",
			env:       func(base string) map[string]string { return map[string]string{"XDG_CONFIG_HOME": base} },
			wantHosts: 4,
		},
		{
			goos:      "darwin",
			env:       func(base string) map[string]string { return map[string]string{"HOME": base} },
			wantHosts: 4,
		},
		{
			goos:      "windows",
			env:       func(base string) map[string]string { return map[string]string{"APPDATA": base, "USERPROFILE": base} },
			wantHosts: 1,
		},
	} {
		t.Run(tc.goos, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			envMap := tc.env(base)
			lookup := func(k string) (string, bool) {
				v, ok := envMap[k]
				return v, ok
			}
			inst, err := installBrowserExtensionForOS("/opt/duq/duq-node", tc.goos, lookup, failCfgDir, true)
			if err != nil {
				t.Fatalf("installBrowserExtensionForOS(%s): %v", tc.goos, err)
			}
			if len(inst.ExtensionID) != 32 || inst.ExtensionID != browser.ExtensionID() {
				t.Fatalf("ExtensionID = %q, want %q", inst.ExtensionID, browser.ExtensionID())
			}
			if len(inst.ManifestPaths) != tc.wantHosts {
				t.Fatalf("ManifestPaths = %v, want %d paths", inst.ManifestPaths, tc.wantHosts)
			}
			manifestBytes, err := os.ReadFile(filepath.Join(inst.ExtensionDir, "manifest.json"))
			if err != nil || !strings.Contains(string(manifestBytes), `"name": "Duq Browser Bridge"`) || !strings.Contains(string(manifestBytes), `"short_name": "Duq"`) {
				t.Fatalf("unpacked manifest.json = %q, err=%v", string(manifestBytes), err)
			}
			bridgeCfgBytes, err := os.ReadFile(filepath.Join(inst.ExtensionDir, "bridge_config.json"))
			if err != nil || !strings.Contains(string(bridgeCfgBytes), BrowserNativeHostName) || !strings.Contains(string(bridgeCfgBytes), `"groupColor": "yellow"`) || strings.Contains(string(bridgeCfgBytes), `"orange"`) {
				t.Fatalf("unpacked bridge_config.json = %q, err=%v", string(bridgeCfgBytes), err)
			}
			for _, size := range []int{16, 32, 48, 128} {
				if err := verifyBrandExtensionIcon(filepath.Join(inst.ExtensionDir, "icons"), size); err != nil {
					t.Fatalf("icon-%d.png: %v", size, err)
				}
			}
			hostRaw, err := os.ReadFile(inst.ManifestPaths[0])
			if err != nil || !strings.Contains(string(hostRaw), "chrome-extension://"+inst.ExtensionID+"/") {
				t.Fatalf("native host manifest = %q, err=%v", string(hostRaw), err)
			}
		})
	}

	// 3. Public InstallBrowserExtension + ServeBrowserBridge Native Messaging stdio framing.
	xdgDir := t.TempDir()
	xdgEnv := func(k string) (string, bool) {
		if k == "XDG_CONFIG_HOME" {
			return xdgDir, true
		}
		if k == "DISPLAY" {
			return ":0", true
		}
		return "", false
	}
	pubInst, err := InstallBrowserExtension("/opt/duq/duq-node", xdgEnv)
	if err != nil || pubInst.ExtensionDir != filepath.Join(xdgDir, "duq-node", "chrome-extension") {
		t.Fatalf("InstallBrowserExtension = (%+v, %v)", pubInst, err)
	}

	encodeNative := func(msg string) []byte {
		b := []byte(msg)
		out := make([]byte, 4+len(b))
		//nolint:gosec // small fixed test JSON payload length fits in uint32.
		binary.LittleEndian.PutUint32(out[:4], uint32(len(b)))
		copy(out[4:], b)
		return out
	}

	// Offline response before discovery file exists.
	var offlineOut strings.Builder
	if err := ServeBrowserBridge(t.Context(), xdgEnv, strings.NewReader(string(encodeNative(`{"type":"hello"}`))), &offlineOut); err != nil {
		t.Fatalf("ServeBrowserBridge(offline): %v", err)
	}
	if !strings.Contains(offlineOut.String(), `"bridge_offline"`) {
		t.Fatalf("offline native output = %q", offlineOut.String())
	}

	// Endpoint response once extension-bridge.json is written.
	nodeDir := filepath.Join(xdgDir, "duq-node")
	discJSON := `{"wsURL":"ws://127.0.0.1:43210/cua-extension?token=secret","groupTitle":"Duq","groupColor":"yellow","pid":1}`
	if err := os.WriteFile(filepath.Join(nodeDir, "extension-bridge.json"), []byte(discJSON), 0o600); err != nil {
		t.Fatalf("write extension-bridge.json: %v", err)
	}
	var onlineOut strings.Builder
	if err := ServeBrowserBridge(t.Context(), xdgEnv, strings.NewReader(string(encodeNative(`{"type":"hello"}`))), &onlineOut); err != nil {
		t.Fatalf("ServeBrowserBridge(online): %v", err)
	}
	if !strings.Contains(onlineOut.String(), `"bridge_endpoint"`) || !strings.Contains(onlineOut.String(), `"groupColor":"yellow"`) || !strings.Contains(onlineOut.String(), "ws://127.0.0.1:43210/cua-extension?token=secret") {
		t.Fatalf("online native output = %q", onlineOut.String())
	}

	// 4. ModeAuto resolution branches + host directory fallbacks + hermetic non-nil env isolation.
	if hostUserConfigDirFallback(xdgEnv) != nil || hostUserConfigDirFallback(nil) == nil {
		t.Fatal("hostUserConfigDirFallback must return nil when env != nil and os.UserConfigDir when env == nil")
	}

	autoCfg, err := resolveBrowserConfig(BrowserConfig{Env: xdgEnv}, "linux", failCfgDir)
	if err != nil {
		t.Fatalf("resolveBrowserConfig(headed auto): %v", err)
	}
	if autoCfg.Mode != browser.ModeAuto ||
		autoCfg.PresenceLabel != "Duq" ||
		autoCfg.PresenceColor != "#FACC15" ||
		autoCfg.BridgeStateDir != nodeDir ||
		autoCfg.UserDataDir != filepath.Join(nodeDir, "browser-profile") ||
		autoCfg.AttachUserDataDir != filepath.Join(xdgDir, "google-chrome") ||
		autoCfg.CDPEndpoint != "" {
		t.Fatalf("headed autoCfg = %+v", autoCfg)
	}

	// Verify resolveBrowserHostDirs fallback branches across OSes.
	homeOnly := func(k string) (string, bool) { return "/home/bob", k == "HOME" }
	if cfgD, homeD, _ := resolveBrowserHostDirs("linux", homeOnly, failCfgDir); cfgD != "/home/bob/.config" || homeD != "/home/bob" {
		t.Fatalf("linux HOME fallback = (%q, %q)", cfgD, homeD)
	}
	localOnly := func(k string) (string, bool) { return `C:\Local`, k == "LOCALAPPDATA" }
	if cfgD, _, lad := resolveBrowserHostDirs("windows", localOnly, failCfgDir); cfgD != `C:\Local` || lad != `C:\Local` {
		t.Fatalf("windows LOCALAPPDATA fallback = (%q, %q)", cfgD, lad)
	}
	if cfgD, _, _ := resolveBrowserHostDirs("darwin", emptyEnv, func() (string, error) { return "/Library/Cfg", nil }); cfgD != "/Library/Cfg" {
		t.Fatalf("darwin userConfigDir fallback = %q", cfgD)
	}

	// Headless or explicit managed NewBrowser with Executable set skips live bridge listener cleanly.
	trueVal := true
	headlessWithExe := NewBrowser(BrowserConfig{
		Executable: "/opt/duq/duq-node",
		Headless:   &trueVal,
		Env:        xdgEnv,
	})
	if err := headlessWithExe.Close(); err != nil {
		t.Fatalf("headlessWithExe.Close: %v", err)
	}
	managedWithExe := NewBrowser(BrowserConfig{
		Mode:       "managed",
		Executable: "/opt/duq/duq-node",
		Env:        xdgEnv,
	})
	if err := managedWithExe.Close(); err != nil {
		t.Fatalf("managedWithExe.Close: %v", err)
	}

	// Verify full initLiveExtensionBridge lifecycle and ensureBackend wiring via injected handle.
	var gotBridgeCfg browser.ExtensionBridgeConfig
	var gotBackendCfg browser.Config
	var bridgeClosed bool
	falseVal := false
	fb := &fakeBrowserBackend{tabs: []browser.Tab{{ID: "t-ext", URL: "https://example.com", Active: true}}}
	liveBr := newBrowserWithDeps(
		BrowserConfig{
			Executable: "/opt/duq/duq-node",
			Headless:   &falseVal,
			Env:        xdgEnv,
		},
		func(bcfg browser.Config) *browserBackend {
			gotBackendCfg = bcfg
			return fb.backend()
		},
		func(ecfg browser.ExtensionBridgeConfig) (*extensionBridgeHandle, error) {
			gotBridgeCfg = ecfg
			return &extensionBridgeHandle{
				close: func() error {
					bridgeClosed = true
					return nil
				},
			}, nil
		},
	)
	if gotBridgeCfg.GroupTitle != "Duq" || gotBridgeCfg.GroupColor != "#FACC15" || gotBridgeCfg.StateDir != nodeDir {
		t.Fatalf("gotBridgeCfg = %+v", gotBridgeCfg)
	}
	if tabs, err := liveBr.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); err != nil || len(tabs) != 1 {
		t.Fatalf("liveBr.BrowserTabs = (%+v, %v)", tabs, err)
	}
	if gotBackendCfg.Mode != browser.ModeAuto || gotBackendCfg.CDPEndpoint != "" {
		t.Fatalf("daemon ensureBackend cfg = %+v, want ModeAuto with empty CDPEndpoint", gotBackendCfg)
	}
	if err := liveBr.Close(); err != nil {
		t.Fatalf("liveBr.Close: %v", err)
	}
	if !bridgeClosed {
		t.Fatalf("after liveBr.Close: bridgeClosed=%v", bridgeClosed)
	}

	// openBridge error leaves Browser functional with fallback config.
	errBridgeBr := newBrowserWithDeps(
		BrowserConfig{
			Executable: "/opt/duq/duq-node",
			Headless:   &falseVal,
			Env:        xdgEnv,
		},
		func(browser.Config) *browserBackend { return fb.backend() },
		func(browser.ExtensionBridgeConfig) (*extensionBridgeHandle, error) {
			return nil, errors.New("bind failed")
		},
	)
	if err := errBridgeBr.Close(); err != nil {
		t.Fatalf("errBridgeBr.Close: %v", err)
	}

	// Verify brand extension icon error paths (missing icons dir, directory collision, empty extDir).
	if _, err := unpackBrandExtension(""); err == nil {
		t.Fatal("expected unpackBrandExtension(\"\") error")
	}
	if err := writeBrandExtensionIcons(filepath.Join(t.TempDir(), "nonexistent")); err == nil {
		t.Fatal("expected writeBrandExtensionIcons error when icons dir is missing")
	}
	badExtDir := t.TempDir()
	badIconDir := filepath.Join(badExtDir, "icons")
	if err := os.MkdirAll(filepath.Join(badIconDir, "icon-16.png", "nested"), 0o700); err != nil {
		t.Fatalf("mkdir nested dir at icon-16.png: %v", err)
	}
	if err := writeBrandExtensionIcons(badExtDir); err == nil {
		t.Fatal("expected writeBrandExtensionIcons error when icon-16.png is a non-empty directory")
	}
	if entries, err := os.ReadDir(badIconDir); err != nil || len(entries) != 1 {
		t.Fatalf("after failed atomic PNG rename, entries = %v, err=%v, want temp file removed", entries, err)
	}
}

func verifyBrandExtensionIcon(iconsDir string, size int) error {
	p := filepath.Join(iconsDir, fmt.Sprintf("icon-%d.png", size))
	info, err := os.Stat(p)
	if err != nil {
		return err
	}
	if info.Mode().Perm() != 0o644 {
		return fmt.Errorf("mode = %o, want 0644", info.Mode().Perm())
	}
	raw, err := os.ReadFile(p) //nolint:gosec // G304: test reads unpacked icon in its own TempDir.
	if err != nil {
		return err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if img.Bounds().Dx() != size || img.Bounds().Dy() != size {
		return fmt.Errorf("bounds = %v, want %dx%d", img.Bounds(), size, size)
	}
	wantClear := color.NRGBA{R: 0, G: 0, B: 0, A: 0}
	wantBlack := color.NRGBA{R: 9, G: 9, B: 11, A: 255}
	wantYellow := color.NRGBA{R: 250, G: 204, B: 21, A: 255}
	orange := color.NRGBA{R: 245, G: 158, B: 11, A: 255}

	var blackCount, yellowCount, clearCount int
	for y := range size {
		for x := range size {
			got := nrgbaAt(img, x, y)
			if got == orange {
				return fmt.Errorf("found legacy orange #F59E0B pixel at (%d,%d)", x, y)
			}
			switch got {
			case wantClear:
				clearCount++
			case wantBlack:
				blackCount++
			case wantYellow:
				yellowCount++
			default:
				return fmt.Errorf("unexpected pixel (%d,%d) = %+v", x, y, got)
			}
		}
	}
	if clearCount == 0 || blackCount == 0 || yellowCount == 0 {
		return fmt.Errorf("counts clear=%d black=%d yellow=%d, all must be > 0", clearCount, blackCount, yellowCount)
	}

	pad := size / 16
	mid := size / 2
	samples := []struct {
		x, y int
		want color.NRGBA
	}{
		// Outer padding margin on all 4 sides
		{pad - 1, mid, wantClear},
		{size - pad, mid, wantClear},
		{mid, pad - 1, wantClear},
		{mid, size - pad, wantClear},
		// Clipped rounded corners (pad x pad at each corner) and adjacent unclipped frame pixels
		{pad, pad, wantClear},
		{2*pad - 1, 2*pad - 1, wantClear},
		{2 * pad, pad, wantYellow},
		{pad, 2 * pad, wantYellow},
		{size - 2*pad, pad, wantClear},
		{size - pad - 1, 2*pad - 1, wantClear},
		{size - 2*pad - 1, pad, wantYellow},
		{size - pad - 1, 2 * pad, wantYellow},
		{pad, size - 2*pad, wantClear},
		{2*pad - 1, size - pad - 1, wantClear},
		{2 * pad, size - pad - 1, wantYellow},
		{pad, size - 2*pad - 1, wantYellow},
		{size - 2*pad, size - 2*pad, wantClear},
		{size - pad - 1, size - pad - 1, wantClear},
		{size - 2*pad - 1, size - pad - 1, wantYellow},
		{size - pad - 1, size - 2*pad - 1, wantYellow},
		// Signal-yellow frame inner and outer boundaries on all 4 sides
		{pad, mid, wantYellow},
		{3*pad - 1, mid, wantYellow},
		{size - 3*pad, mid, wantYellow},
		{size - pad - 1, mid, wantYellow},
		{mid, pad, wantYellow},
		{mid, 3*pad - 1, wantYellow},
		{mid, size - 3*pad, wantYellow},
		{mid, size - pad - 1, wantYellow},
		// Obsidian-black cavity boundaries on all 4 sides
		{3 * pad, 3 * pad, wantBlack},
		{size - 3*pad - 1, size - 3*pad - 1, wantBlack},
		{6*pad - 1, mid, wantBlack},
		{size - 6*pad, mid, wantBlack},
		{mid, 6*pad - 1, wantBlack},
		{mid, size - 6*pad, wantBlack},
		// Center yellow presence square boundaries on all 4 corners
		{6 * pad, 6 * pad, wantYellow},
		{size - 6*pad - 1, 6 * pad, wantYellow},
		{6 * pad, size - 6*pad - 1, wantYellow},
		{size - 6*pad - 1, size - 6*pad - 1, wantYellow},
	}
	for _, s := range samples {
		got := nrgbaAt(img, s.x, s.y)
		if got != s.want {
			return fmt.Errorf("pixel(%d,%d) = %+v, want %+v", s.x, s.y, got, s.want)
		}
	}
	return nil
}

func nrgbaAt(img image.Image, x, y int) color.NRGBA {
	if nimg, ok := img.(*image.NRGBA); ok {
		return nimg.NRGBAAt(x, y)
	}
	c, ok := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	if !ok {
		return color.NRGBA{}
	}
	return c
}
