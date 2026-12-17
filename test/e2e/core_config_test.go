package e2e

import (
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

func TestTelegramVariableAbsent(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_TELEGRAM_BOT_TOKEN", nil))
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

func TestCoreStopsWhenTheDatabaseIsUnreachableAtStart(t *testing.T) {
	dsn := "postgres://duq:duq@127.0.0.1:" + closedPort(t) + "/duq"
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_POSTGRES_DSN", ptr(dsn)))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_POSTGRES_DSN")
}

func TestCoreRefusesAnUnknownDefaultChannel(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_DEFAULT_CHANNEL", ptr("nothing")))
	assertExit(t, code, stderr, 1, `duq: DUQ_DEFAULT_CHANNEL: no channel named "nothing" is run by the core`)
}

func TestCoreRefusesToStartWithoutTheDefaultChannel(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_DEFAULT_CHANNEL", nil))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_DEFAULT_CHANNEL")
}

func TestCoreRefusesToStartWithoutTheSignInLinkLimit(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE_SIGNIN_LINK_TIMEOUT", nil))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_SIGNIN_LINK_TIMEOUT")
}

func TestCoreRefusesASignInOutcomeLimitOfZero(t *testing.T) {
	_, stderr, code := run(t, binary(t, "duq"), withEnv(coreEnv(t), "DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT", ptr("0")))
	assertOneLineError(t, code, stderr, "duq: ", "DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT")
}
