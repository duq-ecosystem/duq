package host

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/duq-ecosystem/cua"
	"github.com/duq-ecosystem/cua/browser"
	"github.com/duq-ecosystem/cua/desktop"
	"github.com/duq-ecosystem/duq/internal/ui"
)

type fakeBrowserBackend struct {
	mu              sync.Mutex
	tabs            []browser.Tab
	openResult      browser.Tab
	openErr         error
	tabsErr         error
	activateErr     error
	closeTabErr     error
	snapResult      cua.Snapshot
	snapErr         error
	actResult       browser.ActResult
	actErr          error
	closeErr        error
	closeCalls      int
	endSessionCalls int
	lastActivated   string
	lastClosed      string
	lastOpenURL     string
	lastSnapOpts    browser.SnapshotOptions
	lastActTabID    string
	lastActSnap     string
	lastActSteps    []browser.Action
	lastActVis      bool
}

func (f *fakeBrowserBackend) Tabs(_ context.Context) ([]browser.Tab, error) {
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
	f.lastOpenURL = rawURL
	if f.openErr != nil {
		return browser.Tab{}, f.openErr
	}
	return f.openResult, nil
}

func (f *fakeBrowserBackend) ActivateTab(_ context.Context, tabID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastActivated = tabID
	return f.activateErr
}

func (f *fakeBrowserBackend) CloseTab(_ context.Context, tabID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastClosed = tabID
	return f.closeTabErr
}

func (f *fakeBrowserBackend) Snapshot(_ context.Context, opts browser.SnapshotOptions) (cua.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastSnapOpts = opts
	if f.snapErr != nil {
		return cua.Snapshot{}, f.snapErr
	}
	return f.snapResult, nil
}

func (f *fakeBrowserBackend) Act(_ context.Context, tabID, snapshotID string, steps []browser.Action, vision bool, _ browser.Hooks) (browser.ActResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastActTabID = tabID
	f.lastActSnap = snapshotID
	f.lastActSteps = slices.Clone(steps)
	f.lastActVis = vision
	return f.actResult, f.actErr
}

func (f *fakeBrowserBackend) EndSession(_ context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.endSessionCalls++
}

func (f *fakeBrowserBackend) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeCalls++
	return f.closeErr
}

type fakeDesktopDriver struct {
	mu           sync.Mutex
	windows      []desktop.Window
	windowsErr   error
	focusErr     error
	focusedIDs   []string
	snapResult   cua.Snapshot
	snapErr      error
	lastSnapOpts desktop.SnapshotOptions
	actResult    cua.ActResult
	actErr       error
	lastActSnap  string
	lastActSteps []cua.Action
	lastActVis   bool
	closeCalls   int
	closeErr     error
}

func (f *fakeDesktopDriver) Windows(_ context.Context) ([]desktop.Window, error) {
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
	f.focusedIDs = append(f.focusedIDs, id)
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
	f.lastSnapOpts = opts
	if f.snapErr != nil {
		return cua.Snapshot{}, f.snapErr
	}
	return f.snapResult, nil
}

func (f *fakeDesktopDriver) Act(_ context.Context, snapshotID string, steps []cua.Action, vision bool, _ cua.Hooks) (cua.ActResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastActSnap = snapshotID
	f.lastActSteps = slices.Clone(steps)
	f.lastActVis = vision
	return f.actResult, f.actErr
}

func (f *fakeDesktopDriver) CursorPos() (int, int, bool) {
	return 0, 0, false
}

func (f *fakeDesktopDriver) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeCalls++
	return f.closeErr
}

func TestBrowserTabsOperations(t *testing.T) {
	t.Parallel()

	t.Run("list and empty op", func(t *testing.T) {
		t.Parallel()
		fake := &fakeBrowserBackend{
			tabs: []browser.Tab{
				{ID: "t1", URL: "https://example.com", Title: "Example", Active: true},
				{ID: "t2", URL: "https://duq.test", Title: "Duq", Active: false},
			},
		}
		b := newBrowserWithBackends(fake, fake)
		for _, op := range []ui.TabsOp{"", ui.TabsList} {
			got, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: op})
			if err != nil {
				t.Fatalf("BrowserTabs(%q) error = %v", op, err)
			}
			if len(got) != 2 || got[0].ID != "t1" || !got[0].Active || got[1].ID != "t2" {
				t.Fatalf("BrowserTabs(%q) = %+v", op, got)
			}
		}
	})

	t.Run("open overlays onto listed tabs", func(t *testing.T) {
		t.Parallel()
		fake := &fakeBrowserBackend{
			openResult: browser.Tab{ID: "t2", URL: "https://duq.test/ready", Title: "Ready", Active: true},
			tabs: []browser.Tab{
				{ID: "t1", URL: "https://example.com", Title: "Example", Active: true},
				{ID: "t2", URL: "about:blank", Title: "", Active: false},
			},
		}
		b := newBrowserWithBackends(fake, fake)
		got, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOpen, URL: "https://duq.test/ready"})
		if err != nil {
			t.Fatalf("BrowserTabs(open) error = %v", err)
		}
		if fake.lastOpenURL != "https://duq.test/ready" {
			t.Fatalf("OpenTab URL = %q", fake.lastOpenURL)
		}
		if len(got) != 2 || got[0].Active || !got[1].Active || got[1].URL != "https://duq.test/ready" || got[1].Title != "Ready" {
			t.Fatalf("BrowserTabs(open) = %+v", got)
		}
	})

	t.Run("open falls back to opened tab when Tabs fails", func(t *testing.T) {
		t.Parallel()
		fake := &fakeBrowserBackend{
			openResult: browser.Tab{ID: "t9", URL: "https://only.test", Title: "Only", Active: true},
			tabsErr:    errors.New("targets temporary glitch"),
		}
		b := newBrowserWithBackends(fake, fake)
		got, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOpen, URL: "https://only.test"})
		if err != nil {
			t.Fatalf("BrowserTabs(open fallback) error = %v", err)
		}
		if len(got) != 1 || got[0].ID != "t9" || got[0].Title != "Only" {
			t.Fatalf("BrowserTabs(open fallback) = %+v", got)
		}
	})

	t.Run("activate and close", func(t *testing.T) {
		t.Parallel()
		fake := &fakeBrowserBackend{
			tabs: []browser.Tab{{ID: "t2", URL: "https://duq.test", Title: "Duq", Active: true}},
		}
		b := newBrowserWithBackends(fake, fake)
		got, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsActivate, TabID: "t2"})
		if err != nil || fake.lastActivated != "t2" || len(got) != 1 {
			t.Fatalf("BrowserTabs(activate) = (%+v, %v), lastActivated=%q", got, err, fake.lastActivated)
		}

		fake.tabs = nil
		got, err = b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsClose, TabID: "t2"})
		if err != nil || fake.lastClosed != "t2" || len(got) != 0 {
			t.Fatalf("BrowserTabs(close) = (%+v, %v), lastClosed=%q", got, err, fake.lastClosed)
		}
		if tabs, err := b.BrowserTabs(t.Context(), ui.TabsRequest{EndSession: true}); err != nil || tabs != nil || fake.endSessionCalls != 1 {
			t.Fatalf("BrowserTabs(EndSession) = (%v, %v), endSessionCalls=%d, want 1", tabs, err, fake.endSessionCalls)
		}
		if err := b.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if tabs, err := b.BrowserTabs(t.Context(), ui.TabsRequest{EndSession: true}); err != nil || tabs != nil || fake.endSessionCalls != 1 {
			t.Fatalf("after Close BrowserTabs(EndSession) = (%v, %v), endSessionCalls=%d, want 1", tabs, err, fake.endSessionCalls)
		}
	})

	t.Run("backend errors propagate", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("boom")
		for _, tc := range []struct {
			name string
			fake *fakeBrowserBackend
			req  ui.TabsRequest
		}{
			{name: "open", fake: &fakeBrowserBackend{openErr: boom}, req: ui.TabsRequest{Op: ui.TabsOpen, URL: "https://duq.test"}},
			{name: "list", fake: &fakeBrowserBackend{tabsErr: boom}, req: ui.TabsRequest{Op: ui.TabsList}},
			{name: "activate", fake: &fakeBrowserBackend{activateErr: boom}, req: ui.TabsRequest{Op: ui.TabsActivate, TabID: "t1"}},
			{name: "close", fake: &fakeBrowserBackend{closeTabErr: boom}, req: ui.TabsRequest{Op: ui.TabsClose, TabID: "t1"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				b := newBrowserWithBackends(tc.fake, tc.fake)
				if _, err := b.BrowserTabs(t.Context(), tc.req); !errors.Is(err, boom) {
					t.Fatalf("BrowserTabs(%s) = %v, want boom", tc.name, err)
				}
			})
		}
	})

	t.Run("unsupported op", func(t *testing.T) {
		t.Parallel()
		fake := &fakeBrowserBackend{}
		b := newBrowserWithBackends(fake, fake)
		if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOp("bogus")}); err == nil {
			t.Fatal("expected error for unsupported TabsOp")
		}
	})
}

func TestBrowserSnapshotAndActions(t *testing.T) {
	t.Parallel()

	t.Run("snapshot normalizes refs and caches bounded snapshots", func(t *testing.T) {
		t.Parallel()
		fake := &fakeBrowserBackend{}
		b := newBrowserWithBackends(fake, fake)

		for i := range maxCachedSnapshots + 5 {
			fake.snapResult = cua.Snapshot{
				ID:    fmt.Sprintf("s%d", i),
				URL:   "https://duq.test",
				Title: "Test",
				Elements: []cua.Element{
					{Ref: "e1", Role: "button", Name: "Go", States: []string{"focused"}, Bounds: cua.Rect{X: 10, Y: 20, W: 100, H: 40}},
					{Ref: "@e2", Role: "textbox", Name: "In", Bounds: cua.Rect{X: 100, Y: 200, W: 40, H: 20}},
				},
				JPEG:   []byte{0xff, 0xd8, 0xff},
				Width:  800,
				Height: 600,
			}
			snap, err := b.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{
				TabID:   "t1",
				Vision:  true,
				Marks:   true,
				MaxEdge: 1024,
			})
			if err != nil {
				t.Fatalf("BrowserSnapshot(%d) error = %v", i, err)
			}
			if snap.Elements[0].Ref != "@e1" || snap.Elements[1].Ref != "@e2" {
				t.Fatalf("refs not normalized: %+v", snap.Elements)
			}
			if fake.lastSnapOpts != (browser.SnapshotOptions{TabID: "t1", Vision: true, Marks: true, MaxEdge: 1024}) {
				t.Fatalf("unexpected SnapshotOptions: %+v", fake.lastSnapOpts)
			}
		}

		// Oldest snapshots should have been evicted while latest remains cached.
		if _, ok := b.snaps.bounds("s0", "@e1"); ok {
			t.Fatal("expected s0 to be evicted from bounded snapshot cache")
		}
		if r, ok := b.snaps.bounds("", "@e2"); !ok || r != (ui.Rect{X: 100, Y: 200, W: 40, H: 20}) {
			t.Fatalf("latest cached bounds = (%+v, %t)", r, ok)
		}
	})

	t.Run("all 13 action kinds modifiers chord and ToRef drag resolution", func(t *testing.T) {
		t.Parallel()
		fake := &fakeBrowserBackend{
			snapResult: cua.Snapshot{
				ID: "s1",
				Elements: []cua.Element{
					{Ref: "e1", Role: "button", Name: "Src", Bounds: cua.Rect{X: 10, Y: 10, W: 20, H: 20}},
					{Ref: "e2", Role: "region", Name: "Dst", Bounds: cua.Rect{X: 100, Y: 200, W: 40, H: 60}},
				},
			},
			actResult: browser.ActResult{
				Completed:       13,
				Interrupted:     true,
				InterruptReason: "paused",
				EvalOutput:      "ok",
				Snapshot:        cua.Snapshot{ID: "s2", Elements: []cua.Element{{Ref: "e3", Role: "button", Name: "After"}}},
			},
		}
		b := newBrowserWithBackends(fake, fake)
		if _, err := b.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{TabID: "t1"}); err != nil {
			t.Fatal(err)
		}

		steps := []ui.Action{
			{Kind: ui.ActionClick, Ref: "@e1"},
			{Kind: ui.ActionDoubleClick, Ref: "@e1"},
			{Kind: ui.ActionRightClick, Ref: "@e1"},
			{Kind: ui.ActionHover, X: 5, Y: 6, HasXY: true},
			{Kind: ui.ActionFill, Ref: "@e1", Text: "abc"},
			{Kind: ui.ActionType, Text: "def"},
			{Kind: ui.ActionPress, Key: "A", Modifiers: []string{"Control", "Option", "Command", "Shift"}},
			{Kind: ui.ActionSelect, Ref: "@e1", Text: "blue"},
			{Kind: ui.ActionScroll, DeltaX: 10, DeltaY: -200},
			{Kind: ui.ActionDrag, Ref: "@e1", ToRef: "@e2"},
			{Kind: ui.ActionNavigate, Text: "https://duq.test"},
			{Kind: ui.ActionEvalJS, Text: "document.title"},
			{Kind: ui.ActionWaitSettle, TimeoutMs: 250},
		}
		res, err := b.BrowserAct(t.Context(), ui.ActRequest{
			TabID:      "t1",
			SnapshotID: "s1",
			Steps:      steps,
			Vision:     true,
		})
		if err != nil {
			t.Fatalf("BrowserAct error = %v", err)
		}
		if res.Completed != 13 || !res.Interrupted || res.InterruptReason != "paused" || res.EvalOutput != "ok" || res.Snapshot.ID != "s2" || res.Snapshot.Elements[0].Ref != "@e3" {
			t.Fatalf("unexpected ActResult: %+v", res)
		}
		if fake.lastActTabID != "t1" || fake.lastActSnap != "s1" || !fake.lastActVis || len(fake.lastActSteps) != 13 {
			t.Fatalf("forwarded act args: tab=%q snap=%q vis=%t steps=%d", fake.lastActTabID, fake.lastActSnap, fake.lastActVis, len(fake.lastActSteps))
		}
		if gotKey := fake.lastActSteps[6].Key; gotKey != "Ctrl+Alt+Meta+Shift+A" {
			t.Fatalf("press chord key = %q, want Ctrl+Alt+Meta+Shift+A", gotKey)
		}
		drag := fake.lastActSteps[9]
		if drag.Kind != browser.ActDrag || drag.ToX != 120 || drag.ToY != 230 {
			t.Fatalf("drag step = %+v, want ToX=120 ToY=230", drag)
		}

		// Invalid kind and unknown ToRef are rejected before calling backend.
		if _, err := b.BrowserAct(t.Context(), ui.ActRequest{Steps: []ui.Action{{Kind: ui.ActionKind("nope")}}}); err == nil {
			t.Fatal("expected error for invalid ActionKind")
		}
		if _, err := b.BrowserAct(t.Context(), ui.ActRequest{Steps: []ui.Action{{Kind: ui.ActionDrag, Ref: "@e1", ToRef: "@missing"}}}); err == nil {
			t.Fatal("expected error for missing drag ToRef")
		}
	})

	t.Run("partial ActResult preserved alongside error and refreshed snapshot cached", func(t *testing.T) {
		t.Parallel()
		fake := &fakeBrowserBackend{
			actResult: browser.ActResult{
				Completed: 1,
				Snapshot: cua.Snapshot{
					ID:       "s-partial",
					Elements: []cua.Element{{Ref: "e9", Role: "button", Name: "Retry", Bounds: cua.Rect{X: 4, Y: 8, W: 10, H: 10}}},
					JPEG:     []byte{0xff, 0xd8, 0x01},
				},
			},
			actErr: errors.New("step 1 failed"),
		}
		b := newBrowserWithBackends(fake, fake)
		res, err := b.BrowserAct(t.Context(), ui.ActRequest{Steps: []ui.Action{{Kind: ui.ActionClick, Ref: "@e1"}}})
		if err == nil || !strings.Contains(err.Error(), "step 1 failed") {
			t.Fatalf("err = %v, want step 1 failed", err)
		}
		if !res.HasPartial() || res.Completed != 1 || res.Snapshot.ID != "s-partial" || res.Snapshot.Elements[0].Ref != "@e9" || len(res.Snapshot.JPEG) != 3 {
			t.Fatalf("partial result lost: %+v", res)
		}
		if r, ok := b.snaps.bounds("s-partial", "@e9"); !ok || r.X != 4 || r.Y != 8 {
			t.Fatalf("partial snapshot was not cached: (%+v, %t)", r, ok)
		}
	})
}

func TestBrowserMissingBinaryAndClose(t *testing.T) {
	t.Parallel()

	t.Run("missing binary maps exec.ErrNotFound to ui.ErrUnavailable", func(t *testing.T) {
		t.Parallel()
		eng := browser.New(browser.Config{
			Mode:        browser.ModeManaged,
			BinaryPath:  "duq-nonexistent-chrome-binary",
			UserDataDir: t.TempDir(),
			Headless:    true,
		})
		b := newBrowserWithBackends(eng, eng)
		t.Cleanup(func() {
			if err := b.Close(); err != nil {
				t.Errorf("Close() error = %v", err)
			}
		})

		if idleTabs, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); err != nil || len(idleTabs) != 0 {
			t.Fatalf("BrowserTabs(idle list) = (%+v, %v), want empty nil", idleTabs, err)
		}
		if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsOpen, URL: "about:blank"}); !errors.Is(err, ui.ErrUnavailable) {
			t.Fatalf("BrowserTabs(open missing binary) = %v, want ui.ErrUnavailable", err)
		}
	})

	t.Run("close is idempotent and refuses subsequent calls", func(t *testing.T) {
		t.Parallel()
		fake := &fakeBrowserBackend{snapErr: errors.New("snap boom"), closeErr: errors.New("close boom")}
		b := newBrowserWithBackends(fake, fake)
		if _, err := b.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{}); err == nil {
			t.Fatal("BrowserSnapshot expected backend error")
		}
		if err := b.Close(); err == nil {
			t.Fatal("first Close() expected closeErr")
		}
		if err := b.Close(); err != nil {
			t.Fatalf("second Close() error = %v", err)
		}
		if fake.closeCalls != 1 {
			t.Fatalf("closeCalls = %d, want 1", fake.closeCalls)
		}
		if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{}); err == nil {
			t.Fatal("BrowserTabs after Close() expected error")
		}
		if _, err := b.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{}); err == nil {
			t.Fatal("BrowserSnapshot after Close() expected error")
		}
		if _, err := b.BrowserAct(t.Context(), ui.ActRequest{}); err == nil {
			t.Fatal("BrowserAct after Close() expected error")
		}
	})
}

func TestScreenAndEnv(t *testing.T) {
	t.Parallel()

	t.Run("empty environ yields ui.ErrUnavailable without reading host env", func(t *testing.T) {
		t.Parallel()
		s := NewScreen(Installation(t.TempDir()), nil)
		t.Cleanup(func() {
			if err := s.Close(); err != nil {
				t.Errorf("Close() error = %v", err)
			}
		})
		if _, err := s.ScreenWindows(t.Context(), ui.WindowsRequest{}); !errors.Is(err, ui.ErrUnavailable) {
			t.Fatalf("ScreenWindows(empty environ) = %v, want ui.ErrUnavailable", err)
		}
	})

	t.Run("envFromEnviron strips DUQ_ and COMPOSE_ and preserves others", func(t *testing.T) {
		t.Parallel()
		lookup := envFromEnviron([]string{
			"BADLINE",
			"=empty",
			"DUQ_STORE_KEY=secret",
			"COMPOSE_PROJECT_NAME=duq",
			"DISPLAY=:99",
			"WAYLAND_DISPLAY=wayland-1",
		})
		if v, ok := lookup("DISPLAY"); !ok || v != ":99" {
			t.Fatalf("lookup(DISPLAY) = (%q, %t)", v, ok)
		}
		if v, ok := lookup("WAYLAND_DISPLAY"); !ok || v != "wayland-1" {
			t.Fatalf("lookup(WAYLAND_DISPLAY) = (%q, %t)", v, ok)
		}
		for _, blocked := range []string{"DUQ_STORE_KEY", "COMPOSE_PROJECT_NAME", ""} {
			if v, ok := lookup(blocked); ok {
				t.Fatalf("lookup(%q) = (%q, true), want false", blocked, v)
			}
		}
	})

	t.Run("windows focus cropped vision snapshot act partial error and transient recovery", func(t *testing.T) {
		t.Parallel()
		drv := &fakeDesktopDriver{
			windows: []desktop.Window{
				{ID: "w1", Title: "Terminal", App: "xterm", Focused: true, Monitor: 0, Bounds: cua.Rect{X: 0, Y: 0, W: 800, H: 600}},
			},
			snapResult: cua.Snapshot{
				ID:    "ds1",
				Title: "Terminal",
				Elements: []cua.Element{
					{Ref: "e1", Role: "push-button", Name: "OK", Bounds: cua.Rect{X: 10, Y: 20, W: 40, H: 20}},
					{Ref: "e2", Role: "panel", Name: "Target", Bounds: cua.Rect{X: 200, Y: 100, W: 50, H: 30}},
				},
				JPEG:   []byte{0xff, 0xd8, 0xff},
				Width:  400,
				Height: 300,
			},
		}

		attempts := 0
		s := newScreenWithOpen(func() (desktop.Driver, error) {
			attempts++
			if attempts == 1 {
				return nil, desktop.ErrNoDisplay
			}
			return drv, nil
		})
		t.Cleanup(func() {
			if err := s.Close(); err != nil {
				t.Errorf("Close() error = %v", err)
			}
		})

		// First attempt returns ErrUnavailable without caching the failure.
		if _, err := s.ScreenWindows(t.Context(), ui.WindowsRequest{}); !errors.Is(err, ui.ErrUnavailable) {
			t.Fatalf("first ScreenWindows = %v, want ui.ErrUnavailable", err)
		}

		// Second attempt recovers when display becomes available.
		wins, err := s.ScreenWindows(t.Context(), ui.WindowsRequest{FocusWindowID: "w1"})
		if err != nil {
			t.Fatalf("second ScreenWindows error = %v", err)
		}
		if len(wins) != 1 || wins[0].ID != "w1" || len(drv.focusedIDs) != 1 || drv.focusedIDs[0] != "w1" {
			t.Fatalf("ScreenWindows = %+v, focusedIDs=%v", wins, drv.focusedIDs)
		}

		crop := ui.Rect{X: 5, Y: 10, W: 400, H: 300}
		snap, err := s.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{
			WindowID: "w1",
			Vision:   true,
			Marks:    true,
			Crop:     &crop,
			MaxEdge:  640,
		})
		if err != nil {
			t.Fatalf("ScreenSnapshot error = %v", err)
		}
		if snap.Elements[0].Ref != "@e1" || drv.lastSnapOpts.Crop == nil || *drv.lastSnapOpts.Crop != (cua.Rect{X: 5, Y: 10, W: 400, H: 300}) {
			t.Fatalf("unexpected snap or opts: snap=%+v opts=%+v", snap, drv.lastSnapOpts)
		}

		drv.actResult = cua.ActResult{
			Completed:       1,
			Interrupted:     true,
			InterruptReason: "pointer drift",
			Snapshot:        cua.Snapshot{ID: "ds2", JPEG: []byte{0xff, 0xd8, 0x02}},
		}
		drv.actErr = errors.New("drift interrupted")
		res, err := s.ScreenAct(t.Context(), ui.ActRequest{
			WindowID:   "w1",
			SnapshotID: "ds1",
			Vision:     true,
			Steps: []ui.Action{
				{Kind: ui.ActionPress, Key: "c", Modifiers: []string{"control"}},
				{Kind: ui.ActionDrag, Ref: "@e1", ToRef: "@e2"},
			},
		})
		if err == nil || !strings.Contains(err.Error(), "drift interrupted") {
			t.Fatalf("ScreenAct err = %v, want drift interrupted", err)
		}
		if !res.HasPartial() || res.Completed != 1 || !res.Interrupted || res.InterruptReason != "pointer drift" || res.Snapshot.ID != "ds2" {
			t.Fatalf("ScreenAct partial = %+v", res)
		}
		if len(drv.focusedIDs) != 2 || drv.focusedIDs[1] != "w1" {
			t.Fatalf("focusedIDs = %v, want [w1 w1]", drv.focusedIDs)
		}
		if drv.lastActSnap != "ds1" || !drv.lastActVis || drv.lastActSteps[0].Key != "Ctrl+c" || drv.lastActSteps[1].ToX != 225 || drv.lastActSteps[1].ToY != 115 {
			t.Fatalf("forwarded act = snap:%q vis:%t steps:%+v", drv.lastActSnap, drv.lastActVis, drv.lastActSteps)
		}

		if mappedWait, err := convertScreenAction(ui.Action{Kind: ui.ActionWait, TimeoutMs: 1200}, "", &s.snaps); err != nil || string(mappedWait.Kind) != "wait" || mappedWait.TimeoutMs != 1200 {
			t.Fatalf("convertScreenAction(wait) = (%+v, %v)", mappedWait, err)
		}
		if mappedBrowserWait, err := convertBrowserAction(ui.Action{Kind: ui.ActionWait, TimeoutMs: 1200}, "", &s.snaps); err != nil || string(mappedBrowserWait.Kind) != "wait" || mappedBrowserWait.TimeoutMs != 1200 {
			t.Fatalf("convertBrowserAction(wait) = (%+v, %v)", mappedBrowserWait, err)
		}

		// ScreenAct rejects browser-only action kinds and unknown drag ToRef before focusing or calling driver.
		if _, err := s.ScreenAct(t.Context(), ui.ActRequest{WindowID: "w1", Steps: []ui.Action{{Kind: ui.ActionNavigate, Text: "https://duq.test"}}}); err == nil {
			t.Fatal("expected ScreenAct to reject browser-only ActionNavigate")
		}
		if _, err := s.ScreenAct(t.Context(), ui.ActRequest{WindowID: "w1", SnapshotID: "ds1", Steps: []ui.Action{{Kind: ui.ActionDrag, Ref: "@e1", ToRef: "@missing"}}}); err == nil {
			t.Fatal("expected ScreenAct to reject unknown drag ToRef")
		}
		if len(drv.focusedIDs) != 2 {
			t.Fatalf("focusedIDs after rejected ScreenAct = %v, want unchanged [w1 w1]", drv.focusedIDs)
		}

		// Driver error propagation for Windows, FocusWindow, Snapshot, and Close.
		drv.windowsErr = errors.New("win boom")
		if _, err := s.ScreenWindows(t.Context(), ui.WindowsRequest{}); err == nil {
			t.Fatal("ScreenWindows expected windowsErr")
		}
		drv.windowsErr = nil
		drv.focusErr = errors.New("focus boom")
		if _, err := s.ScreenWindows(t.Context(), ui.WindowsRequest{FocusWindowID: "w1"}); err == nil {
			t.Fatal("ScreenWindows(focus) expected focusErr")
		}
		drv.focusErr = nil
		drv.snapErr = errors.New("snap boom")
		if _, err := s.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{}); err == nil {
			t.Fatal("ScreenSnapshot expected snapErr")
		}
		drv.snapErr = nil
		drv.closeErr = errors.New("close boom")

		// Close is idempotent and refuses subsequent calls.
		if err := s.Close(); err == nil {
			t.Fatal("first Close() expected closeErr")
		}
		if err := s.Close(); err != nil {
			t.Fatalf("second Close() error = %v", err)
		}
		if drv.closeCalls != 1 {
			t.Fatalf("closeCalls = %d, want 1", drv.closeCalls)
		}
		if _, err := s.ScreenWindows(t.Context(), ui.WindowsRequest{}); err == nil {
			t.Fatal("ScreenWindows after Close() expected error")
		}
		if _, err := s.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{}); err == nil {
			t.Fatal("ScreenSnapshot after Close() expected error")
		}
		if _, err := s.ScreenAct(t.Context(), ui.ActRequest{}); err == nil {
			t.Fatal("ScreenAct after Close() expected error")
		}
	})
}

func TestNewBrowserLifecycle(t *testing.T) {
	t.Parallel()

	fd := &fakeDesktopDriver{
		windows: []desktop.Window{{ID: "0x1", Title: "Main"}, {ID: "0x2", Title: "Temp"}},
	}
	ns := newScreenWithOpen(func() (desktop.Driver, error) { return fd, nil })
	if initWins, err := ns.ScreenWindows(t.Context(), ui.WindowsRequest{}); err != nil || len(initWins) != 2 {
		t.Fatalf("nest initial ScreenWindows = (%v, %v)", initWins, err)
	}
	if wins, err := ns.ScreenWindows(t.Context(), ui.WindowsRequest{CloseWindowIDs: []string{"0x2"}, EndSession: true}); err != nil || wins != nil {
		t.Fatalf("nest ScreenWindows(CloseWindowIDs+EndSession) = (%v, %v)", wins, err)
	}
	if rem, err := ns.ScreenWindows(t.Context(), ui.WindowsRequest{}); err != nil || len(rem) != 1 || rem[0].ID != "0x1" {
		t.Fatalf("nest remaining windows = %+v, err=%v", rem, err)
	}

	s := NewScreen(Installation(t.TempDir()), nil)
	if wins, err := s.ScreenWindows(t.Context(), ui.WindowsRequest{EndSession: true}); err != nil || wins != nil {
		t.Fatalf("ScreenWindows(EndSession) = (%v, %v), want (nil, nil)", wins, err)
	}

	b := NewBrowser(Installation(t.TempDir()))
	if tabs, err := b.BrowserTabs(t.Context(), ui.TabsRequest{EndSession: true}); err != nil || tabs != nil {
		t.Fatalf("BrowserTabs(EndSession) = (%v, %v), want (nil, nil)", tabs, err)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{Op: ui.TabsList}); err == nil {
		t.Fatal("BrowserTabs after Close() expected error")
	}
}

func TestNestModifierNormalizationAndPressTextFallback(t *testing.T) {
	t.Parallel()
	var cache snapshotCache

	if got := normalizeModifier("  Super  "); got != "Meta" {
		t.Fatalf("normalizeModifier(Super) = %q, want Meta", got)
	}
	for _, tc := range []struct {
		name string
		act  ui.Action
		want string
	}{
		{
			name: "press_empty_key_uses_text_with_super_modifier",
			act:  ui.Action{Kind: ui.ActionPress, Text: " comma ", Modifiers: []string{"super", "shift"}},
			want: "Meta+Shift+comma",
		},
		{
			name: "press_explicit_key_prefers_key_over_text",
			act:  ui.Action{Kind: ui.ActionPress, Key: "k", Text: "ignored", Modifiers: []string{"super"}},
			want: "Meta+k",
		},
		{
			name: "press_without_modifiers_keeps_empty_key",
			act:  ui.Action{Kind: ui.ActionPress, Text: "k"},
			want: "",
		},
		{
			name: "type_with_modifiers_does_not_substitute_text_into_key",
			act:  ui.Action{Kind: ui.ActionType, Text: "hello", Modifiers: []string{"super"}},
			want: "",
		},
	} {
		bAct, err := convertBrowserAction(tc.act, "", &cache)
		if err != nil {
			t.Fatalf("%s: convertBrowserAction err = %v", tc.name, err)
		}
		if bAct.Key != tc.want {
			t.Fatalf("%s: browser Key = %q, want %q", tc.name, bAct.Key, tc.want)
		}
		sAct, err := convertScreenAction(tc.act, "", &cache)
		if err != nil {
			t.Fatalf("%s: convertScreenAction err = %v", tc.name, err)
		}
		if sAct.Key != tc.want {
			t.Fatalf("%s: screen Key = %q, want %q", tc.name, sAct.Key, tc.want)
		}
	}
}
