package integration

import (
	"testing"
)

// coreEnv is a configuration of the core whose Postgres and Telegram are ports nothing listens on.
func coreEnv(t *testing.T) []string {
	t.Helper()
	return []string{
		"DUQ_HTTP_ADDR=127.0.0.1:0",
		"DUQ_POSTGRES_DSN=postgres://duq:duq@127.0.0.1:" + closedPort(t) + "/duq",
		"DUQ_NODES_ADDR=127.0.0.1:0",
		"DUQ_NODE_NAME=server",
		"DUQ_TELEGRAM_API_URL=http://127.0.0.1:" + closedPort(t),
		"DUQ_TELEGRAM_POLL_TIMEOUT=50",
		"DUQ_TELEGRAM_DRAFTS_SHORT=20",
		"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS=5",
		"DUQ_TELEGRAM_DRAFTS_LONG=40",
		"DUQ_TELEGRAM_DRAFTS_LONG_SECONDS=30",
		"DUQ_ENGINE=antigravity",
		"DUQ_ENGINE_COMMAND=/nonexistent/agy",
		"DUQ_ENGINE_DIR=" + t.TempDir(),
		"DUQ_ENGINE_TIMEOUT=600",
		"DUQ_ENGINE_ADDR=127.0.0.1:" + closedPort(t),
		"DUQ_CONTEXT_LIMIT=150000",
		"DUQ_CONTEXT_KEEP_TURNS=10",
		"DUQ_DEFAULT_CHANNEL=telegram",
		"DUQ_STORE_KEY=" + storeKey,
		"DUQ_MCP_REGISTRY_URL=http://127.0.0.1:" + closedPort(t),
		"DUQ_CONNECTORS_SEARCH_LIMIT=10",
		"DUQ_CONNECTORS_TIMEOUT=30",
		"DUQ_CONNECTORS_SIGNIN_TIMEOUT=600",
		"DUQ_CONNECTORS_TOOLS_LIMIT=200",
		"DUQ_CONNECTORS_TEXT_LIMIT=16384",
		"DUQ_CONNECTORS_DEFINITIONS_LIMIT=262144",
		"DUQ_CONNECTORS_RESULT_LIMIT=100000",
		"DUQ_CONNECTORS_BODY_LIMIT=10485760",
		"DUQ_PUBLIC_URL=",
		"DUQ_PUBLIC_ADDR=127.0.0.1:0",
	}
}

func TestHealthcheckWithNothingListening(t *testing.T) {
	t.Parallel()
	port := closedPort(t)
	_, stderr, code := run(t, binary(t, "duq"), []string{"DUQ_HTTP_ADDR=127.0.0.1:" + port}, "healthcheck")
	assertOneLineError(t, code, 1, stderr, "duq: ", port)
}

func TestCoreStopsWhenTheDatabaseIsUnreachableAtStart(t *testing.T) {
	t.Parallel()
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(t))
	assertOneLineError(t, code, 1, stderr, "duq: ", "DUQ_POSTGRES_DSN")
}

func TestPairingStatusReportsAnError(t *testing.T) {
	t.Parallel()
	_, stderr, code := run(t, binary(t, "duq"), coreEnv(t), "pair", "--status")
	assertOneLineError(t, code, 2, stderr, "duq: DUQ_POSTGRES_DSN: ", "")
}
