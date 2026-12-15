package e2e

import "testing"

func assertExit(t *testing.T, code int, stderr string, wantCode int, wantStderr string) {
	t.Helper()
	if code != wantCode {
		t.Errorf("exit code %d, want %d", code, wantCode)
	}
	if stderr != wantStderr+"\n" {
		t.Errorf("stderr %q, want %q", stderr, wantStderr+"\n")
	}
}

func TestCoreBuiltWithoutARevision(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq-norev"), coreEnv(t))
	assertExit(t, code, stderr, 1, "duq: built without a revision")
}

func TestNodeBuiltWithoutARevision(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq-node-norev"), nodeEnv(t, "alpha"))
	assertExit(t, code, stderr, 1, "duq-node: built without a revision")
}

func TestUnknownCoreSubcommand(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(t), "frobnicate")
	assertExit(t, code, stderr, 1, "duq: unknown command: frobnicate")
}

func TestUnknownNodeSubcommand(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq-node"), nodeEnv(t, "alpha"), "frobnicate")
	assertExit(t, code, stderr, 1, "duq-node: unknown command: frobnicate")
}
