package e2e

import (
	"testing"
)

func TestHealthcheckOfAHealthyCore(t *testing.T) {
	_, addr := startCore(t, coreEnv())
	stdout, stderr, code := run(t, binary(t, "duq"), []string{"DUQ_HTTP_ADDR=" + addr}, "healthcheck")
	if code != 0 || len(stdout) != 0 || stderr != "" {
		t.Fatalf("exit code %d, stdout %q, stderr %q; want 0 and nothing printed", code, stdout, stderr)
	}
}

func TestHealthcheckOfAnUnhealthyCore(t *testing.T) {
	_, addr := startCore(t, withEnv(coreEnv(), "DUQ_POSTGRES_DSN", ptr(closedPostgresDSN(t))))
	_, stderr, code := run(t, binary(t, "duq"), []string{"DUQ_HTTP_ADDR=" + addr}, "healthcheck")
	assertExit(t, code, stderr, 1, "duq: health status 503")
}

func TestHealthcheckWithNothingListening(t *testing.T) {
	port := closedPort(t)
	_, stderr, code := run(t, binary(t, "duq"), []string{"DUQ_HTTP_ADDR=127.0.0.1:" + port}, "healthcheck")
	assertOneLineError(t, code, stderr, "duq: ", port)
}

func TestExtraArgumentAfterHealthcheck(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(), "healthcheck", "extra")
	assertExit(t, code, stderr, 1, "duq: unexpected argument: extra")
}
