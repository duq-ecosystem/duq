package e2e

import (
	"strings"
	"testing"
)

func TestNodeNameWithAForbiddenCharacter(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq-node"), nodeEnv("my.node"))
	assertOneLineError(t, code, stderr, "duq-node: ", "DUQ_NODE_NAME")
}

func TestNodeVariableAbsent(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq-node"), withEnv(nodeEnv("alpha"), "DUQ_NODE_NATS_URL", nil))
	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if !strings.Contains(stderr, "DUQ_NODE_NATS_URL") {
		t.Errorf("stderr %q does not contain DUQ_NODE_NATS_URL", stderr)
	}
}
