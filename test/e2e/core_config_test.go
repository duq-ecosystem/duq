package e2e

import (
	"context"
	"net"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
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
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_NATS_URL", nil))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_NATS_URL")
}

func TestCoreRefusesToStartWithoutTheContextLimit(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_CONTEXT_LIMIT", nil))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_CONTEXT_LIMIT")
}

func TestCoreRefusesAContextLimitOfZero(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_CONTEXT_LIMIT", ptr("0")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_CONTEXT_LIMIT")
}

func TestCoreRefusesANegativeNumberOfKeptTurns(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_CONTEXT_KEEP_TURNS", ptr("-1")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_CONTEXT_KEEP_TURNS")
}

func TestCoreRefusesAnEngineTimeLimitOfZero(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE_TIMEOUT", ptr("0")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_TIMEOUT")
}

func TestCoreRefusesTheNativeEngineWithoutAnAddress(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(withEnv(coreEnv(t), "DUQ_ENGINE", ptr("native")), "DUQ_ENGINE_URL", ptr("")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_URL")
}

func TestUnparseableDatabaseAddress(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_POSTGRES_DSN", ptr("not a dsn")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_POSTGRES_DSN")
}

func TestUnparseableBusAddress(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_NATS_URL", ptr("://")))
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
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_HTTP_ADDR", ptr(l.Addr().String())))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_HTTP_ADDR")
}

func TestTelegramVariableAbsent(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_TELEGRAM_BOT_TOKEN", nil))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_TELEGRAM_BOT_TOKEN")
}

func TestOwnerIdentifierIsNotANumber(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_TELEGRAM_OWNER_ID", ptr("me")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_TELEGRAM_OWNER_ID")
}

func TestTelegramRejectsTheToken(t *testing.T) {
	env, tg := newCoreEnv(t)
	tg.RejectToken()
	_, stderr, code := run(t, binary(t, "duq"), env)
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_TELEGRAM_BOT_TOKEN")
}

func TestUnknownEngineName(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE", ptr("nothing")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE")
}

func TestEngineDirectoryIsRelative(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE_DIR", ptr("work")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_DIR")
}

func TestCoreMigratesAnEmptyDatabase(t *testing.T) {
	env := coreEnv(t)
	core, _ := startCore(t, env)
	conn, err := pgx.Connect(t.Context(), envValue(t, env, "DUQ_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	for table, want := range map[string]bool{"events": true, "turns": false, "sessions": false} {
		var exists bool
		if err := conn.QueryRow(t.Context(), "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists != want {
			t.Errorf("table %s exists: %t, want %t", table, exists, want)
		}
	}
	core.stop()
	startCore(t, env)
}

func TestCoreStopsWhenTheDatabaseIsUnreachableAtStart(t *testing.T) {
	dsn := "postgres://duq:duq@127.0.0.1:" + closedPort(t) + "/duq"
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_POSTGRES_DSN", ptr(dsn)))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_POSTGRES_DSN")
}
