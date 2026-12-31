//go:build windows

package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsHudHelpers(t *testing.T) {
	t.Parallel()
	if OpenWindowsDesktop(nil, "http://127.0.0.1:1/", nil) != nil {
		t.Fatal("OpenWindowsDesktop(nil env) must return nil")
	}
	offEnv := func(k string) (string, bool) {
		if k == "DUQ_NODE_HUD" {
			return "off", true
		}
		return "", false
	}
	if OpenWindowsDesktop(offEnv, "http://127.0.0.1:1/", nil) != nil {
		t.Fatal("OpenWindowsDesktop(off) must return nil")
	}
	tmp := t.TempDir()
	prof := webview2ProfileDir(func(k string) (string, bool) {
		if k == "LocalAppData" {
			return tmp, true
		}
		return "", false
	})
	wantProf := filepath.Join(tmp, "duq-node", "webview2")
	if prof != wantProf {
		t.Fatalf("webview2ProfileDir = %q, want %q", prof, wantProf)
	}
	if _, err := os.Stat(prof); err != nil {
		t.Fatalf("profile dir stat = %v", err)
	}
	tmpUpper := t.TempDir()
	profUpper := webview2ProfileDir(func(k string) (string, bool) {
		if k == "LOCALAPPDATA" {
			return tmpUpper, true
		}
		return "", false
	})
	if profUpper != filepath.Join(tmpUpper, "duq-node", "webview2") {
		t.Fatalf("webview2ProfileDir(UPPER) = %q", profUpper)
	}
	if winBorderYellowBGR != 0x0015CCFA {
		t.Fatalf("winBorderYellowBGR = %#08x, want 0x0015ccfa (--duq-yellow #FACC15 in BGR)", winBorderYellowBGR)
	}
}
