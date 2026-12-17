package e2e

import (
	"testing"
)

// TestLoginStartsWithoutTimeLimitsAndReportsAMissingRuntime runs duq login with the core's configuration, which holds
// no time limit of a sign-in, so that it reaches the engine's runtime.
func TestLoginStartsWithoutTimeLimitsAndReportsAMissingRuntime(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE_COMMAND", ptr("/nonexistent/runtime")), "login")
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_COMMAND")
}

func TestExtraArgumentAfterLogin(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(t), "login", "extra")
	assertExit(t, code, stderr, 1, "duq: unexpected argument: extra")
}

func TestLoginStatusReportsAnError(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE", ptr("nothing")), "login", "--status")
	assertExit(t, code, stderr, 2, `duq: DUQ_ENGINE: no engine adapter named "nothing"`)
}
