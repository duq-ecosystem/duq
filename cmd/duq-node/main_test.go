package main

import (
	"strings"
	"testing"
)

// nodeEnvironment is a valid configuration of the node named alpha.
func nodeEnvironment() map[string]string {
	return map[string]string{
		"DUQ_NODE_NAME": "alpha", "DUQ_NODE_CORE_ADDR": "passthrough:///core", "DUQ_NODE_KEY": strings.Repeat("a1", 32),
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
	if code, stderr := runNode(t, "", nodeEnvironment()); code != 1 ||
		stderr != "duq-node: built without a revision\n" {
		t.Errorf("duq-node built without a revision = %d, stderr %q; want 1 and the missing revision", code, stderr)
	}
}

func TestNodeRefusesAnUnknownSubcommand(t *testing.T) {
	t.Parallel()
	if code, stderr := runNode(t, "rev", nodeEnvironment(), "frobnicate"); code != 1 ||
		stderr != "duq-node: unknown command: frobnicate\n" {
		t.Errorf("duq-node frobnicate = %d, stderr %q; want 1 and the unknown command", code, stderr)
	}
}

// Pipeline: An error of several lines ends the node with one line.
func TestAnErrorOfSeveralLinesEndsTheNodeWithOneLine(t *testing.T) {
	t.Parallel()
	if code, stderr := runNode(t, "rev", nodeEnvironment(), "frob\n\tnicate"); code != 1 ||
		stderr != "duq-node: unknown command: frob nicate\n" {
		t.Errorf("duq-node with a command of two lines = %d, stderr %q; want 1 and the error on one line", code, stderr)
	}
}

func TestNodeRefusesAnAbsentVariable(t *testing.T) {
	t.Parallel()
	env := nodeEnvironment()
	delete(env, "DUQ_NODE_CORE_ADDR")
	if code, stderr := runNode(t, "rev", env); code != 1 || !strings.Contains(stderr, "DUQ_NODE_CORE_ADDR") {
		t.Errorf("duq-node without DUQ_NODE_CORE_ADDR = %d, stderr %q; want 1 and DUQ_NODE_CORE_ADDR named", code, stderr)
	}
}

func TestANameAndAKeyAreReadFromAVariable(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ variable, value, stderr string }{
		{variable: "DUQ_NODE_NAME", value: "Alpha.1", stderr: "duq-node: DUQ_NODE_NAME: invalid node name\n"},
		{variable: "DUQ_NODE_KEY", value: "abc", stderr: "duq-node: DUQ_NODE_KEY: the node's key is not 64 hexadecimal digits\n"},
	} {
		env := nodeEnvironment()
		env[c.variable] = c.value
		if code, stderr := runNode(t, "rev", env); code != 1 || stderr != c.stderr || strings.Contains(stderr, env["DUQ_NODE_KEY"]) {
			t.Errorf("duq-node with %s=%s = %d, stderr %q; want 1 and %q", c.variable, c.value, code, stderr, c.stderr)
		}
	}
}
