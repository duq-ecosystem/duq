package e2e

import (
	"net"
	"strings"
	"testing"
)

// withEnv returns env with the variable key replaced by key=value, or removed when value is absent.
func withEnv(env []string, key string, value *string) []string {
	var out []string
	for _, kv := range env {
		if !strings.HasPrefix(kv, key+"=") {
			out = append(out, kv)
		}
	}
	if value != nil {
		out = append(out, key+"="+*value)
	}
	return out
}

func ptr(s string) *string { return &s }

// assertOneLineError checks an exit with code 1 and one standard error line that starts with prefix and
// contains want.
func assertOneLineError(t *testing.T, code int, stderr, prefix, want string) {
	t.Helper()
	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if !strings.HasPrefix(stderr, prefix) || strings.Count(stderr, "\n") != 1 || !strings.HasSuffix(stderr, "\n") {
		t.Errorf("stderr %q is not one line starting with %q", stderr, prefix)
	}
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr %q does not contain %q", stderr, want)
	}
}

func TestCoreVariableAbsent(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(), "DUQ_NATS_URL", nil))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_NATS_URL")
}

func TestUnparseableDatabaseAddress(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(), "DUQ_POSTGRES_DSN", ptr("not a dsn")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_POSTGRES_DSN")
}

func TestUnparseableBusAddress(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(), "DUQ_NATS_URL", ptr("://")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_NATS_URL")
}

func TestAddressAlreadyInUse(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(), "DUQ_HTTP_ADDR", ptr(l.Addr().String())))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_HTTP_ADDR")
}
