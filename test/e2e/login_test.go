package e2e

import (
	"slices"
	"testing"
)

func TestLoginSignsTheRuntimeIn(t *testing.T) {
	w := newWorld(t)
	stdout, stderr, code := run(t, binary(t, "duq"), w.coreEnv, "login")
	if code != 0 || !slices.Contains(stdout, "signed in") {
		t.Fatalf("exit code %d, stdout %q, stderr %q; want 0 and the line %q", code, stdout, stderr, "signed in")
	}
	w.startCore()
	w.send("!account")
	w.expect("echo: signed in")
}

func TestLoginReportsAMissingRuntime(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE_COMMAND", ptr("/nonexistent/runtime")), "login")
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_COMMAND")
}

func TestExtraArgumentAfterLogin(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(t), "login", "extra")
	assertExit(t, code, stderr, 1, "duq: unexpected argument: extra")
}
