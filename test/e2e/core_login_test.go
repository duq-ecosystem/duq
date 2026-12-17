package e2e

import (
	"testing"
)

func TestLoginWithoutStatusRefuses(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(t), "login")
	assertExit(t, code, stderr, 1, "duq: the engine is signed in through the default channel; duq login takes --status only")
}

func TestExtraArgumentAfterLogin(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(t), "login", "extra")
	assertExit(t, code, stderr, 1, "duq: unexpected argument: extra")
}

func TestLoginStatusReportsAnError(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE", ptr("nothing")), "login", "--status")
	assertExit(t, code, stderr, 2, `duq: DUQ_ENGINE: no engine adapter named "nothing"`)
}
