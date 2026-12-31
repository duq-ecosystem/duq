//go:build linux && cgo

package voice

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeGTKRunner struct {
	mu             sync.Mutex
	failStart      bool
	startedLib     string
	startedURL     string
	startedIconDir string
	cmds           []int
	cmdXs          []int
	unloaded       bool
	quit           chan struct{}
	quitOnce       sync.Once
}

func (f *fakeGTKRunner) Start(gtkLib, url, iconDir string) bool {
	f.mu.Lock()
	f.startedLib = gtkLib
	f.startedURL = url
	f.startedIconDir = iconDir
	f.quit = make(chan struct{})
	f.mu.Unlock()
	return !f.failStart
}

func (f *fakeGTKRunner) RunMain() {
	<-f.quit
}

func (f *fakeGTKRunner) PostCmd(cmd, x, _ int) {
	f.mu.Lock()
	f.cmds = append(f.cmds, cmd)
	f.cmdXs = append(f.cmdXs, x)
	f.mu.Unlock()
	if cmd == cmdQuit {
		f.quitOnce.Do(func() { close(f.quit) })
	}
}

func (f *fakeGTKRunner) Unload() {
	f.mu.Lock()
	f.unloaded = true
	f.mu.Unlock()
}

func TestLinuxDesktopCallbacksAndLifecycle(t *testing.T) {
	t.Parallel()
	var vis, ptt, mute atomic.Int32
	cb := DesktopCallbacks{
		OnToggleVisible: func() { vis.Add(1) },
		OnPushToTalk:    func() { ptt.Add(1) },
		OnToggleMute:    func() { mute.Add(1) },
	}
	setDesktopCallbacks(cb)
	goDuqHudToggleVisible()
	goDuqHudPushToTalk()
	goDuqHudToggleMute()
	if vis.Load() != 1 || ptt.Load() != 1 || mute.Load() != 1 {
		t.Fatalf("callbacks = (%d,%d,%d), want (1,1,1)", vis.Load(), ptt.Load(), mute.Load())
	}

	displayEnv := func(k string) (string, bool) {
		if k == "DISPLAY" {
			return ":0", true
		}
		return "", false
	}

	failFake := &fakeGTKRunner{failStart: true}
	if d := openDesktopWith(displayEnv, "http://127.0.0.1:45123/tok/", cb, func() gtkRunner { return failFake }); d != nil {
		t.Fatalf("openDesktopWith(failStart) = %v, want nil", d)
	}
	if !failFake.unloaded {
		t.Fatal("failed Start did not call Unload")
	}

	fake := &fakeGTKRunner{}
	d := openDesktopWith(displayEnv, "http://127.0.0.1:45123/tok/", cb, func() gtkRunner { return fake })
	if d == nil {
		t.Fatal("openDesktopWith(ok) = nil")
	}
	if fake.startedLib != "libgtk-3.so.0" || fake.startedURL != "http://127.0.0.1:45123/tok/" || fake.startedIconDir == "" {
		t.Fatalf("started = (%q, %q, %q)", fake.startedLib, fake.startedURL, fake.startedIconDir)
	}
	d.SetLayout(true, false)
	d.SetLayout(true, true)
	d.SetLayout(false, true)
	d.SetLayout(false, false)
	d.SetVisible(false)
	d.SetVisible(true)
	d.SetStatus("listening", true)
	d.SetStatus("idle", false)
	d.Drag(true, 100, 200)
	d.Drag(false, 120, 180)
	if err := d.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := d.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if !fake.unloaded ||
		!slices.Equal(fake.cmds, []int{cmdExpand, cmdExpand, cmdActing, cmdCollapse, cmdHide, cmdShow, cmdStatusMuted, cmdStatusOpen, cmdDragStart, cmdDragMove, cmdQuit}) ||
		fake.cmdXs[0] != 0 || fake.cmdXs[1] != 1 {
		t.Fatalf("unloaded=%v cmds=%v cmdXs=%v", fake.unloaded, fake.cmds, fake.cmdXs)
	}

	realRunner := newCGTKRunner()
	if realRunner.Start("libc.so.6", "http://127.0.0.1:1/", "") {
		realRunner.Unload()
		t.Fatal("newCGTKRunner().Start(libc.so.6) = true, want false")
	}
	realRunner.Unload()
}

func TestCGTKRunnerSafeOnZeroAndHeadlessGTK(t *testing.T) {
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	r := newCGTKRunner()
	r.PostCmd(cmdShow, 0, 0)
	r.RunMain()
	if r.Start("libgtk-3.so.0", "http://127.0.0.1:1/", "") {
		r.Unload()
		t.Fatal("Start(libgtk-3.so.0) with empty DISPLAY = true, want false")
	}
	r.Unload()
}

func TestCGTKRunnerLoadSymsAndIdleDispatch(t *testing.T) {
	t.Parallel()
	r, ok := newCGTKRunner().(*cGTKRunner)
	if !ok {
		t.Fatal("newCGTKRunner() is not *cGTKRunner")
	}
	for _, cmd := range []int{cmdShow, cmdHide, cmdExpand, cmdActing, cmdCollapse, cmdStatusOpen, cmdStatusMuted} {
		r.dispatchIdle(cmd)
	}
	if r.loadSyms("libc.so.6") {
		t.Fatal("loadSyms(libc.so.6) = true, want false")
	}
	r.Unload()

	r2, ok := newCGTKRunner().(*cGTKRunner)
	if !ok {
		t.Fatal("newCGTKRunner() is not *cGTKRunner")
	}
	if r2.loadSyms("libgtk-3.so.0") && !r2.hasWebKit() {
		r2.Unload()
		t.Fatal("loadSyms(libgtk-3.so.0) loaded GTK3 without WebKit2GTK")
	}
	r2.Unload()
}

func TestCGTKRunnerCreateUIFailsWithoutDisplay(t *testing.T) {
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	r, ok := newCGTKRunner().(*cGTKRunner)
	if !ok {
		t.Fatal("newCGTKRunner() is not *cGTKRunner")
	}
	defer r.Unload()
	_ = r.loadSyms("libgtk-3.so.0")
	if r.createUI("http://127.0.0.1:45123/tok/", "") {
		t.Fatal("createUI without DISPLAY = true, want false")
	}
}

func TestPrepareTrayIcons(t *testing.T) {
	t.Parallel()
	xdg := t.TempDir()
	dir := prepareTrayIcons(func(k string) (string, bool) {
		if k == "XDG_RUNTIME_DIR" {
			return xdg, true
		}
		return "", false
	})
	if dir != filepath.Join(xdg, "duq-node-hud") {
		t.Fatalf("prepareTrayIcons(xdg) = %q", dir)
	}
	if _, err := os.Stat(filepath.Join(dir, "duq-tray-active.svg")); err != nil {
		t.Fatalf("missing active svg: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "duq-tray-muted.svg")); err != nil {
		t.Fatalf("missing muted svg: %v", err)
	}

	notDir := filepath.Join(xdg, "file")
	if err := os.WriteFile(notDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback := prepareTrayIcons(func(k string) (string, bool) {
		if k == "XDG_RUNTIME_DIR" {
			return notDir, true
		}
		return "", false
	})
	t.Cleanup(func() {
		if err := os.RemoveAll(fallback); err != nil {
			t.Error(err)
		}
	})
	if fallback == "" {
		t.Fatal("prepareTrayIcons fallback returned empty")
	}

	roDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(roDir, "duq-node-hud"), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(filepath.Join(roDir, "duq-node-hud"), 0o700); err != nil { //nolint:gosec // restore perms for TempDir cleanup.
			t.Error(err)
		}
	})
	if got := prepareTrayIcons(func(k string) (string, bool) {
		if k == "XDG_RUNTIME_DIR" {
			return roDir, true
		}
		return "", false
	}); got != "" {
		t.Fatalf("prepareTrayIcons(read-only) = %q, want empty", got)
	}
}

func TestDesktopAllowedTrimsAndFoldsOff(t *testing.T) {
	t.Parallel()
	if desktopAllowed(nil) {
		t.Fatal("desktopAllowed(nil) = true, want false")
	}
	for _, offVal := range []string{"off", "OFF", "  Off \t"} {
		env := func(k string) (string, bool) {
			switch k {
			case "DUQ_NODE_HUD":
				return offVal, true
			case "DISPLAY":
				return ":0", true
			default:
				return "", false
			}
		}
		if desktopAllowed(env) {
			t.Fatalf("desktopAllowed(DUQ_NODE_HUD=%q) = true, want false", offVal)
		}
	}
	if !desktopAllowed(func(k string) (string, bool) {
		switch k {
		case "DUQ_NODE_HUD":
			return " on ", true
		case "WAYLAND_DISPLAY":
			return "wayland-0", true
		default:
			return "", false
		}
	}) {
		t.Fatal("desktopAllowed(WAYLAND_DISPLAY + on) = false, want true")
	}
	if desktopAllowed(func(string) (string, bool) { return "", false }) {
		t.Fatal("desktopAllowed(no display) = true, want false")
	}
}
