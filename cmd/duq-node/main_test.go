package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc"
)

// nodeEnvironment is a valid configuration of the node named alpha.
func nodeEnvironment() map[string]string {
	return map[string]string{
		"DUQ_NODE_NAME": "alpha", "DUQ_NODE_CORE_ADDR": "passthrough:///core", "DUQ_NODE_KEY": strings.Repeat("a1", 32),
	}
}

// closedOutside is what the node takes of the machine when a test fails at a dial of the core; the path of the
// program is /opt/duq/duq-node.
func closedOutside(t *testing.T) outside {
	t.Helper()
	return outside{
		dial: func(string, string) (*grpc.ClientConn, error) {
			t.Error("the run dialled the core")
			return nil, errors.New("no core")
		},
		executable: func() (string, error) { return "/opt/duq/duq-node", nil },
	}
}

// runNode calls the function main calls with the revision, the environment env and the arguments, and returns its
// exit code and what it wrote to its standard error. The run must not dial the core.
func runNode(t *testing.T, revision string, env map[string]string, args ...string) (int, string) {
	t.Helper()
	return runNodeWith(t, closedOutside(t), revision, env, args...)
}

// runNodeWith is runNode with what the run takes of the machine.
func runNodeWith(t *testing.T, open outside, revision string, env map[string]string, args ...string) (int, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	lookup := func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
	code := run(t.Context(), program{revision: revision, env: lookup, out: &stdout, err: &stderr, open: open}, args)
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

// Pipeline: A node without one of its variables does not start.
func TestNodeRefusesAnAbsentVariable(t *testing.T) {
	t.Parallel()
	env := nodeEnvironment()
	delete(env, "DUQ_NODE_CORE_ADDR")
	if code, stderr := runNode(t, "rev", env); code != 1 || strings.Count(stderr, "\n") != 1 || !strings.Contains(stderr, "DUQ_NODE_CORE_ADDR") {
		t.Errorf("duq-node without DUQ_NODE_CORE_ADDR = %d, stderr %q; want 1 and one line naming DUQ_NODE_CORE_ADDR", code, stderr)
	}
}

func TestNodeFailsFastWhenWakeDirSetWithoutPipeWire(t *testing.T) {
	t.Parallel()
	exe := filepath.Join(t.TempDir(), "duq-node")
	if err := os.WriteFile(exe, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	open := closedOutside(t)
	open.executable = func() (string, error) { return exe, nil }
	env := nodeEnvironment()
	env["DUQ_NODE_WAKE_DIR"] = t.TempDir()
	env["DUQ_NODE_WAKE_THRESHOLD"] = "0.6"
	if code, stderr := runNodeWith(t, open, "rev", env); code != 1 || stderr == "" {
		t.Errorf("duq-node with DUQ_NODE_WAKE_DIR = %d, stderr %q; want 1 and non-empty error", code, stderr)
	}
}

// Pipeline: A name and a key are read from a variable.
// Pipeline: Node key of a wrong form.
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

// Pipeline: A core the node cannot dial is told by the variable of its address.
func TestACoreTheNodeCannotDialIsToldByTheVariableOfItsAddress(t *testing.T) {
	t.Parallel()
	open := closedOutside(t)
	open.executable = func() (string, error) { return t.TempDir(), nil }
	open.dial = func(addr, _ string) (*grpc.ClientConn, error) { return nil, errors.New("no way to " + addr) }
	if code, stderr := runNodeWith(t, open, "rev", nodeEnvironment()); code != 1 ||
		stderr != "duq-node: DUQ_NODE_CORE_ADDR: no way to passthrough:///core\n" {
		t.Errorf("duq-node whose dial fails = %d, stderr %q; want 1 and the failure under DUQ_NODE_CORE_ADDR", code, stderr)
	}
}

// Pipeline: A node whose program has no path does not start.
func TestANodeWhoseProgramHasNoPathDoesNotStart(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "duq-node")
	for name, c := range map[string]struct {
		executable func() (string, error)
		args       []string
		stderr     string
	}{
		"no_path":            {executable: func() (string, error) { return "", errors.New("no program") }, stderr: "duq-node: no program\n"},
		"no_path_to_install": {executable: func() (string, error) { return "", errors.New("no program") }, args: []string{"install"}, stderr: "duq-node: no program\n"},
		"a_path_of_nothing":  {executable: func() (string, error) { return missing, nil }, stderr: "duq-node: lstat " + missing + ": no such file or directory\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			open := closedOutside(t)
			open.executable = c.executable
			if code, stderr := runNodeWith(t, open, "rev", nodeEnvironment(), c.args...); code != 1 || stderr != c.stderr {
				t.Errorf("duq-node = %d, stderr %q; want 1 and %q", code, stderr, c.stderr)
			}
		})
	}
}
