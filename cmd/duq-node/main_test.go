package main

import (
	"strings"
	"testing"
)

// nodeEnvironment is a valid configuration of the node named name.
func nodeEnvironment(name string) map[string]string {
	return map[string]string{
		"DUQ_NODE_NAME": name, "DUQ_NODE_CORE_ADDR": "passthrough:///core", "DUQ_NODE_KEY": strings.Repeat("a1", 32),
	}
}

// runNode calls the function main calls with the revision, the environment env and the arguments, and returns its
// exit code and what it wrote to its standard error.
func runNode(t *testing.T, revision string, env map[string]string, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	lookup := func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
	code := run(t.Context(), program{revision: revision, env: lookup, out: &stdout, err: &stderr}, args)
	return code, stderr.String()
}

func TestNodeBuiltWithoutARevisionExits(t *testing.T) {
	t.Parallel()
	if code, stderr := runNode(t, "", nodeEnvironment("alpha")); code != 1 ||
		stderr != "duq-node: built without a revision\n" {
		t.Errorf("duq-node built without a revision = %d, stderr %q; want 1 and the missing revision", code, stderr)
	}
}

func TestNodeRefusesAnUnknownSubcommand(t *testing.T) {
	t.Parallel()
	if code, stderr := runNode(t, "rev", nodeEnvironment("alpha"), "frobnicate"); code != 1 ||
		stderr != "duq-node: unknown command: frobnicate\n" {
		t.Errorf("duq-node frobnicate = %d, stderr %q; want 1 and the unknown command", code, stderr)
	}
}

func TestNodeRefusesANameWithAForbiddenCharacter(t *testing.T) {
	t.Parallel()
	code, stderr := runNode(t, "rev", nodeEnvironment("my.node"))
	if code != 1 || !strings.HasPrefix(stderr, "duq-node: ") || strings.Count(stderr, "\n") != 1 ||
		!strings.Contains(stderr, "DUQ_NODE_NAME") {
		t.Errorf("duq-node with DUQ_NODE_NAME=my.node = %d, stderr %q; want 1 and one line that names DUQ_NODE_NAME", code, stderr)
	}
}

func TestNodeRefusesAnAbsentVariable(t *testing.T) {
	t.Parallel()
	env := nodeEnvironment("alpha")
	delete(env, "DUQ_NODE_CORE_ADDR")
	if code, stderr := runNode(t, "rev", env); code != 1 || !strings.Contains(stderr, "DUQ_NODE_CORE_ADDR") {
		t.Errorf("duq-node without DUQ_NODE_CORE_ADDR = %d, stderr %q; want 1 and DUQ_NODE_CORE_ADDR named", code, stderr)
	}
}

func TestNodeRefusesAKeyOfAWrongFormWithoutItsValue(t *testing.T) {
	t.Parallel()
	env := nodeEnvironment("alpha")
	env["DUQ_NODE_KEY"] = "abc"
	if code, stderr := runNode(t, "rev", env); code != 1 || !strings.Contains(stderr, "DUQ_NODE_KEY") ||
		strings.Contains(stderr, "abc") {
		t.Errorf("duq-node with DUQ_NODE_KEY=abc = %d, stderr %q; want 1 and DUQ_NODE_KEY named without its value", code, stderr)
	}
}
