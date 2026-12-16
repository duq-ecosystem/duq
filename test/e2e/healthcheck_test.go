package e2e

import (
	"testing"
)

func TestHealthcheckWithNothingListening(t *testing.T) {
	port := closedPort(t)
	_, stderr, code := run(t, binary(t, "duq"), []string{"DUQ_HTTP_ADDR=127.0.0.1:" + port}, "healthcheck")
	assertOneLineError(t, code, stderr, "duq: ", port)
}

func TestExtraArgumentAfterHealthcheck(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(t), "healthcheck", "extra")
	assertExit(t, code, stderr, 1, "duq: unexpected argument: extra")
}
