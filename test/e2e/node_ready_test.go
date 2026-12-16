package e2e

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestNodeFailsWhenTheReadinessSocketIsMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	node := start(t, binary(t, "duq-node"), append(nodeEnv("alpha"), "NOTIFY_SOCKET="+path))
	for node.out.Scan() {
		if decodeLine(t, node.out.Text())["msg"] == "ready" {
			t.Fatalf("node wrote a ready line: %s", node.out.Text())
		}
	}
	if _, code := node.exit(); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if stderr := node.stderr.String(); !strings.HasPrefix(stderr, "duq-node: ") {
		t.Errorf("stderr %q does not start with %q", stderr, "duq-node: ")
	}
}
