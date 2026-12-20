package integration

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/deploy"
)

// coreEnv is the configuration of .env.example with the variables compose.yaml gives the core, whose Postgres,
// Telegram, engine port and registry are ports nothing listens on.
func coreEnv(t *testing.T) []string {
	t.Helper()
	values := map[string]string{
		"DUQ_HTTP_ADDR":        "127.0.0.1:0",
		"DUQ_POSTGRES_DSN":     "postgres://duq:duq@127.0.0.1:" + closedPort(t) + "/duq",
		"DUQ_NODES_ADDR":       "127.0.0.1:0",
		"DUQ_TELEGRAM_API_URL": "http://127.0.0.1:" + closedPort(t),
		"DUQ_ENGINE_COMMAND":   "/nonexistent/agy",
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

func TestHealthcheckWithNothingListening(t *testing.T) {
	t.Parallel()
	port := closedPort(t)
	stderr, code := run(t, binary(t, "duq"), []string{"DUQ_HTTP_ADDR=127.0.0.1:" + port}, "healthcheck")
	assertOneLineError(t, code, 1, stderr, "duq: ", port)
}

func TestCoreStopsWhenTheDatabaseIsUnreachableAtStart(t *testing.T) {
	t.Parallel()
	stderr, code := run(t, binary(t, "duq"), coreEnv(t))
	assertOneLineError(t, code, 1, stderr, "duq: ", "DUQ_POSTGRES_DSN")
}

func TestPairingStatusReportsAnError(t *testing.T) {
	t.Parallel()
	stderr, code := run(t, binary(t, "duq"), coreEnv(t), "pair", "--status")
	assertOneLineError(t, code, 2, stderr, "duq: DUQ_POSTGRES_DSN: ", "")
}
