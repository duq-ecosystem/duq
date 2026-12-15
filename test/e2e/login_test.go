package e2e

import (
	"slices"
	"testing"
)

func TestLoginSignsTheRuntimeIn(t *testing.T) {
	w := newSignedOutWorld(t)
	stdout, stderr, code := run(t, binary(t, "duq"), w.coreEnv, "login")
	if code != 0 || !slices.Contains(stdout, "signed in") {
		t.Fatalf("exit code %d, stdout %q, stderr %q; want 0 and the line %q", code, stdout, stderr, "signed in")
	}
	w.startCore()
	w.expect(greeting)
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

func TestLoginStatusOfASignedinRuntime(t *testing.T) {
	w := newWorld(t)
	if _, stderr, code := run(t, binary(t, "duq"), w.coreEnv, "login", "--status"); code != 0 {
		t.Errorf("exit code %d, want 0; stderr: %s", code, stderr)
	}
}

func TestLoginStatusOfASignedoutRuntime(t *testing.T) {
	w := newSignedOutWorld(t)
	if _, stderr, code := run(t, binary(t, "duq"), w.coreEnv, "login", "--status"); code != 1 || stderr != "" {
		t.Errorf("exit code %d and stderr %q, want 1 and nothing", code, stderr)
	}
}
