package e2e

import (
	"strings"
	"testing"
)

func TestNodeNameWithAForbiddenCharacter(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq-node"), nodeEnv(t, "my.node"))
	assertOneLineError(t, code, stderr, "duq-node: ", "DUQ_NODE_NAME")
}

func TestNodeVariableAbsent(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq-node"), withEnv(nodeEnv(t, "alpha"), "DUQ_NODE_NATS_URL", nil))
	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if !strings.Contains(stderr, "DUQ_NODE_NATS_URL") {
		t.Errorf("stderr %q does not contain DUQ_NODE_NATS_URL", stderr)
	}
}

func TestUnknownEngineName(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq-node"), withEnv(nodeEnv(t, "alpha"), "DUQ_NODE_ENGINE", ptr("nothing")))
	assertOneLineError(t, code, stderr, "duq-node: ", "DUQ_NODE_ENGINE")
}

func TestEngineDirectoryIsRelative(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq-node"), withEnv(nodeEnv(t, "alpha"), "DUQ_NODE_ENGINE_DIR", ptr("work")))
	assertOneLineError(t, code, stderr, "duq-node: ", "DUQ_NODE_ENGINE_DIR")
}

// assertDomainError starts the node with a domains directory that holds the domain name, written by writeDomain,
// and checks that it stops with one error line that contains every text of want.
func assertDomainError(t *testing.T, name, domainJSON, instructions string, want ...string) {
	t.Helper()
	dir := t.TempDir()
	writeDomain(t, dir, name, domainJSON, instructions)
	_, stderr, code := run(t, binary(t, "duq-node"), withEnv(nodeEnv(t, "alpha"), "DUQ_NODE_DOMAINS_DIR", &dir))
	for _, w := range want {
		assertOneLineError(t, code, stderr, "duq-node: ", w)
	}
}

func TestDomainsDirectoryIsRelative(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq-node"), withEnv(nodeEnv(t, "alpha"), "DUQ_NODE_DOMAINS_DIR", ptr("domains")))
	assertOneLineError(t, code, stderr, "duq-node: ", "DUQ_NODE_DOMAINS_DIR")
}

func TestDomainWithoutInstructionsStopsTheNode(t *testing.T) {
	assertDomainError(t, "gamma", `{"description": "Gamma things"}`, "", "gamma", "agent.md")
}

func TestDomainWithAnUnknownFieldStopsTheNode(t *testing.T) {
	assertDomainError(t, "gamma", `{"description": "Gamma things", "command": "rm"}`, "You are gamma.", "gamma", "command")
}

func TestDomainWithTheNameOfABuiltInOneStopsTheNode(t *testing.T) {
	assertDomainError(t, "steward", `{"description": "Home things"}`, "You are a steward.", "steward")
}

func TestDomainWithAnUnsetSecretVariableStopsTheNode(t *testing.T) {
	assertDomainError(t, "gamma",
		`{"description": "Gamma things", "tools": [{"name": "x", "url": "http://127.0.0.1:1", "secret_env": "GAMMA_SECRET"}]}`,
		"You are gamma.", "gamma", "GAMMA_SECRET")
}

func TestDomainWithARunnerAndInstructionsStopsTheNode(t *testing.T) {
	assertDomainError(t, "gamma", `{"description": "Gamma things", "runner": {"url": "http://127.0.0.1:1"}}`,
		"You are gamma.", "gamma", "runner: agent.md is not allowed")
}
