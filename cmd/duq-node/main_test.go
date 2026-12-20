package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nodeEnvironment is a valid configuration of the node named name, whose core is reached by a dial option of the
// test only.
func nodeEnvironment(name string) map[string]string {
	return map[string]string{
		"DUQ_NODE_NAME": name, "DUQ_NODE_CORE_ADDR": "passthrough:///core", "DUQ_NODE_KEY": strings.Repeat("a1", 32),
	}
}

// ran is what a run of the node left: its exit code and what it wrote to its standard output and error.
type ran struct {
	code           int
	stdout, stderr string
}

// runNode calls the function main calls with the revision, the environment env and the arguments, and returns what
// it left.
func runNode(t *testing.T, revision string, env map[string]string, args ...string) ran {
	t.Helper()
	dir := t.TempDir()
	stdout := create(t, filepath.Join(dir, "stdout"))
	stderr := create(t, filepath.Join(dir, "stderr"))
	lookup := func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
	code := run(t.Context(), program{revision: revision, env: lookup, out: stdout, err: stderr}, args)
	return ran{code: code, stdout: read(t, stdout.Name()), stderr: read(t, stderr.Name())}
}

// create creates the file at path, which is closed when the test ends.
func create(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Create(path) //nolint:gosec // G304: a path in the test's temporary directory.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	return f
}

// read returns the content of the file at path.
func read(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // G304: a path in the test's temporary directory.
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// assertExit checks the exit code and that the standard error is the one line want.
func assertExit(t *testing.T, r ran, code int, want string) {
	t.Helper()
	if r.code != code {
		t.Errorf("exit code %d, want %d", r.code, code)
	}
	if r.stderr != want+"\n" {
		t.Errorf("stderr %q, want %q", r.stderr, want+"\n")
	}
}

func TestNodeBuiltWithoutARevision(t *testing.T) {
	t.Parallel()
	assertExit(t, runNode(t, "", nodeEnvironment("alpha")), 1, "duq-node: built without a revision")
}

func TestUnknownNodeSubcommand(t *testing.T) {
	t.Parallel()
	assertExit(t, runNode(t, "rev", nodeEnvironment("alpha"), "frobnicate"), 1, "duq-node: unknown command: frobnicate")
}

func TestNodeNameWithAForbiddenCharacter(t *testing.T) {
	t.Parallel()
	r := runNode(t, "rev", nodeEnvironment("my.node"))
	if r.code != 1 || !strings.HasPrefix(r.stderr, "duq-node: ") || strings.Count(r.stderr, "\n") != 1 ||
		!strings.Contains(r.stderr, "DUQ_NODE_NAME") {
		t.Fatalf("the node exited with %d and stderr %q, want 1 and one line that names DUQ_NODE_NAME", r.code, r.stderr)
	}
}

func TestNodeVariableAbsent(t *testing.T) {
	t.Parallel()
	env := nodeEnvironment("alpha")
	delete(env, "DUQ_NODE_CORE_ADDR")
	r := runNode(t, "rev", env)
	if r.code != 1 || !strings.Contains(r.stderr, "DUQ_NODE_CORE_ADDR") {
		t.Fatalf("the node exited with %d and stderr %q, want 1 and DUQ_NODE_CORE_ADDR named", r.code, r.stderr)
	}
}

func TestNodeKeyOfAWrongForm(t *testing.T) {
	t.Parallel()
	env := nodeEnvironment("alpha")
	env["DUQ_NODE_KEY"] = "abc"
	r := runNode(t, "rev", env)
	if r.code != 1 || !strings.Contains(r.stderr, "DUQ_NODE_KEY") || strings.Contains(r.stderr, "abc") {
		t.Fatalf("the node exited with %d and stderr %q, want 1 and DUQ_NODE_KEY named without its value", r.code, r.stderr)
	}
}
