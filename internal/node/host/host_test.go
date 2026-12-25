// Package host tests the node's host helpers.
package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestANodeUnderNoServiceManagerIsReadyWithoutANotification(t *testing.T) {
	t.Parallel()
	if err := Readiness("").Ready(t.Context()); err != nil {
		t.Errorf("Ready(ctx) of the empty socket = %v; want nil", err)
	}
}

// Pipeline: The node's unit names a path with a space and a percent sign as systemd reads it.
func TestTheUnitNamesItsPathsAsSystemdReadsThem(t *testing.T) {
	t.Parallel()
	recorded, err := os.ReadFile(filepath.Join("testdata", "odd-paths.service"))
	if err != nil {
		t.Fatal(err)
	}
	// The first line of the recording names the systemd that read the unit after it.
	_, want, _ := strings.Cut(string(recorded), "\n")
	if got := string(unitText("/opt/my duq %h/.env", "/opt/my duq %h/duq-node")); got != want {
		t.Errorf("unitText of paths with a space and a percent sign =\n%s\nwant the unit systemd read:\n%s", got, want)
	}
}

func TestReplaceExecutableAndDefaultUserUnitDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	exe := filepath.Join(dir, "duq-node")
	if err := ReplaceExecutable(exe)([]byte("new-binary")); err != nil {
		t.Fatalf("ReplaceExecutable() error = %v", err)
	}
	got, err := os.ReadFile(exe) //nolint:gosec // test reads temp file created in t.TempDir.
	if err != nil || string(got) != "new-binary" {
		t.Fatalf("ReadFile() = (%q, %v), want new-binary", got, err)
	}
	if got := DefaultUserUnitDir(func(k string) (string, bool) {
		if k == "XDG_CONFIG_HOME" {
			return "/xdg", true
		}
		return "", false
	}); got != "/xdg/systemd/user" {
		t.Fatalf("DefaultUserUnitDir(XDG) = %q", got)
	}
	if got := DefaultUserUnitDir(func(k string) (string, bool) {
		if k == "HOME" {
			return "/home/u", true
		}
		return "", false
	}); got != "/home/u/.config/systemd/user" {
		t.Fatalf("DefaultUserUnitDir(HOME) = %q", got)
	}
}
