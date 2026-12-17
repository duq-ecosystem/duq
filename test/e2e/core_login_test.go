package e2e

import (
	"testing"
)

// loginEnv is a valid configuration of duq login whose Postgres and engine runtime are never reached.
func loginEnv(t *testing.T) []string {
	t.Helper()
	return append(coreEnv(t), "DUQ_ENGINE_SIGNIN_LINK_TIMEOUT=30", "DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT=120")
}

func TestLoginReportsAMissingRuntime(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(loginEnv(t), "DUQ_ENGINE_COMMAND", ptr("/nonexistent/runtime")), "login")
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_COMMAND")
}

func TestLoginRefusesToStartWithoutTheLinkLimit(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(loginEnv(t), "DUQ_ENGINE_SIGNIN_LINK_TIMEOUT", nil), "login")
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_SIGNIN_LINK_TIMEOUT")
}

func TestLoginRefusesAnOutcomeLimitOfZero(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(loginEnv(t), "DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT", ptr("0")), "login")
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT")
}

func TestExtraArgumentAfterLogin(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), loginEnv(t), "login", "extra")
	assertExit(t, code, stderr, 1, "duq: unexpected argument: extra")
}

func TestLoginStatusReportsAnError(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE", ptr("nothing")), "login", "--status")
	assertExit(t, code, stderr, 2, `duq: DUQ_ENGINE: no engine adapter named "nothing"`)
}
