package e2e

import (
	"testing"
)

// coreEnv is a valid core configuration whose Postgres, Telegram and engine runtime are never reached: every test
// that uses it ends before the core contacts any of them.
func coreEnv(t *testing.T) []string {
	t.Helper()
	return []string{
		"DUQ_HTTP_ADDR=127.0.0.1:0",
		"DUQ_POSTGRES_DSN=postgres://duq:duq@127.0.0.1:" + closedPort(t) + "/duq",
		"DUQ_NATS_URL=" + natsURL,
		"DUQ_TELEGRAM_BOT_TOKEN=1:test-token-test-token-test-token-te",
		"DUQ_TELEGRAM_API_URL=http://127.0.0.1:" + closedPort(t),
		"DUQ_TELEGRAM_POLL_TIMEOUT=50",
		"DUQ_TELEGRAM_THINKING_LENGTH=160",
		"DUQ_TELEGRAM_DRAFTS_SHORT=20",
		"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS=5",
		"DUQ_TELEGRAM_DRAFTS_LONG=40",
		"DUQ_TELEGRAM_DRAFTS_LONG_SECONDS=30",
		"DUQ_ENGINE=antigravity",
		"DUQ_ENGINE_COMMAND=/nonexistent/agy",
		"DUQ_ENGINE_DIR=" + t.TempDir(),
		"DUQ_ENGINE_TIMEOUT=600",
		"DUQ_CONTEXT_LIMIT=150000",
		"DUQ_CONTEXT_KEEP_TURNS=10",
		"DUQ_DEFAULT_CHANNEL=telegram",
	}
}
