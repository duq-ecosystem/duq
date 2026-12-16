package e2e

import (
	"testing"
)

func TestLoginReportsAMissingRuntime(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE_COMMAND", ptr("/nonexistent/runtime")), "login")
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_COMMAND")
}

func TestExtraArgumentAfterLogin(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(t), "login", "extra")
	assertExit(t, code, stderr, 1, "duq: unexpected argument: extra")
}
