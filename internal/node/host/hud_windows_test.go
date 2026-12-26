//go:build windows

package host

import (
	"slices"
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
	args := edgeArgs("http://127.0.0.1:9999/tok/", "C:\\duq\\hud", 1920, 1080)
	if !slices.Contains(args, "--app=http://127.0.0.1:9999/tok/") || !slices.Contains(args, "--window-position=1516,974") || !slices.Contains(args, "--window-size=380,58") {
		t.Fatalf("unexpected edgeArgs: %v", args)
	}
	if got := statusTooltip("speaking", false); got != "Duq — Speaking" {
		t.Fatalf("statusTooltip(speaking) = %q", got)
	}
	if got := statusTooltip("idle", false); got != "Duq — Ready" {
		t.Fatalf("statusTooltip(idle) = %q", got)
	}
	if got := statusTooltip("speaking", true); got != "Duq — Muted" {
		t.Fatalf("statusTooltip(muted) = %q", got)
	}
}
