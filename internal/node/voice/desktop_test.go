package voice

import (
	"sync/atomic"
	"testing"
)

// Pipeline: Node HUD falls back cleanly in headless environments
func TestPipelineNodeHUDFallsBackCleanlyInHeadlessEnvironments(t *testing.T) {
	t.Parallel()
	var ptt, mute, vis atomic.Int32
	cb := DesktopCallbacks{
		OnToggleVisible: func() { vis.Add(1) },
		OnPushToTalk:    func() { ptt.Add(1) },
		OnToggleMute:    func() { mute.Add(1) },
	}

	// 1. Headless: empty DISPLAY and WAYLAND_DISPLAY -> returns nil cleanly.
	if d := OpenDesktop(func(string) (string, bool) { return "", false }, "http://127.0.0.1:45123/tok/", cb); d != nil {
		t.Fatalf("OpenDesktop(headless) = %v, want nil", d)
	}

	// 2. Explicit DUQ_NODE_HUD=off -> returns nil cleanly.
	offEnv := func(k string) (string, bool) {
		switch k {
		case "DISPLAY":
			return ":0", true
		case "DUQ_NODE_HUD":
			return "off", true
		default:
			return "", false
		}
	}
	if d := OpenDesktop(offEnv, "http://127.0.0.1:45123/tok/", cb); d != nil {
		t.Fatalf("OpenDesktop(off) = %v, want nil", d)
	}

	// 3. Missing GTK/WebKit shared library -> falls back to nil cleanly without crashing.
	badLibEnv := func(k string) (string, bool) {
		switch k {
		case "DISPLAY":
			return ":99", true
		case "DUQ_NODE_GTK_LIB":
			return "/nonexistent/libgtk-3.so.0", true
		default:
			return "", false
		}
	}
	if d := OpenDesktop(badLibEnv, "http://127.0.0.1:45123/tok/", cb); d != nil {
		t.Fatalf("OpenDesktop(missing gtk lib) = %v, want nil", d)
	}
}
