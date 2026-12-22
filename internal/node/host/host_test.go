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
