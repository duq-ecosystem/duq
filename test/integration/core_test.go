package integration

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
)

// coreEnv is the configuration of .env.example with the variables compose.yaml gives the core, whose Postgres,
// engine port and registry are ports nothing listens on.
func coreEnv(t *testing.T) []string {
	t.Helper()
	values := map[string]string{
		"DUQ_HTTP_ADDR":        "127.0.0.1:0",
		"DUQ_POSTGRES_DSN":     "postgres://duq:duq@127.0.0.1:" + closedPort(t) + "/duq",
		"DUQ_NODES_ADDR":       "127.0.0.1:0",
		"DUQ_ENGINE_COMMAND":   "/nonexistent/runtime",
		"DUQ_ENGINE_DIR":       t.TempDir(),
		"DUQ_ENGINE_ADDR":      "127.0.0.1:" + closedPort(t),
		"DUQ_STORE_KEY":        storeKey,
		"DUQ_MCP_REGISTRY_URL": "http://127.0.0.1:" + closedPort(t),
		"DUQ_PUBLIC_ADDR":      "127.0.0.1:0",
	}
	var env []string
	for line := range strings.Lines(deploy.EnvExample) {
		line = strings.TrimSuffix(line, "\n")
		key, _, ok := strings.Cut(line, "=")
		if _, set := values[key]; ok && !set && !strings.HasPrefix(line, "#") {
			env = append(env, line)
		}
	}
	for key, value := range values {
		env = append(env, key+"="+value)
	}
	return env
}

func TestAHealthcheckWithNothingListeningFailsNamingThePort(t *testing.T) {
	t.Parallel()
	port := closedPort(t)
	stderr, code := run(t, binary(t, "duq"), []string{"DUQ_HTTP_ADDR=127.0.0.1:" + port}, "healthcheck")
	if line := oneLine(stderr); code != 1 || !strings.HasPrefix(line, "duq: ") || !strings.Contains(line, port) {
		t.Errorf("duq healthcheck exited with %d and the standard error %q; want 1 and one line of duq: naming %s", code, stderr, port)
	}
}

func TestCoreStopsWhenTheDatabaseIsUnreachableAtStart(t *testing.T) {
	t.Parallel()
	stderr, code := run(t, binary(t, "duq"), coreEnv(t))
	if line := oneLine(stderr); code != 1 || !strings.HasPrefix(line, "duq: ") || !strings.Contains(line, "DUQ_POSTGRES_DSN") {
		t.Errorf("duq exited with %d and the standard error %q; want 1 and one line of duq: naming DUQ_POSTGRES_DSN", code, stderr)
	}
}

func TestThePairingStatusOfAnUnreachableDatabaseIsTwoNamingTheAddress(t *testing.T) {
	t.Parallel()
	stderr, code := run(t, binary(t, "duq"), coreEnv(t), "pair", "--status")
	if line := oneLine(stderr); code != 2 || !strings.HasPrefix(line, "duq: DUQ_POSTGRES_DSN: ") {
		t.Errorf("duq pair --status exited with %d and the standard error %q; want 2 and one line of duq: DUQ_POSTGRES_DSN", code, stderr)
	}
}
