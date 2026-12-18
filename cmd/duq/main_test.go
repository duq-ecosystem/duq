package main

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/bus"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
)

// coreEnvironment is a valid configuration of the core whose database, bus, platform and runtime no test reaches:
// every test that uses it ends before the core contacts any of them.
func coreEnvironment(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{ //nolint:gosec // G101: every value is a placeholder no test reaches
		"DUQ_HTTP_ADDR":                     "127.0.0.1:0",
		"DUQ_POSTGRES_DSN":                  "postgres://duq@database.invalid:5432/duq",
		"DUQ_NATS_URL":                      "nats://bus.invalid:4222",
		"DUQ_TELEGRAM_BOT_TOKEN":            "1:test-token-test-token-test-token-te",
		"DUQ_TELEGRAM_API_URL":              "http://bot-api.invalid",
		"DUQ_TELEGRAM_POLL_TIMEOUT":         "50",
		"DUQ_TELEGRAM_DRAFTS_SHORT":         "20",
		"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS": "5",
		"DUQ_TELEGRAM_DRAFTS_LONG":          "40",
		"DUQ_TELEGRAM_DRAFTS_LONG_SECONDS":  "30",
		"DUQ_ENGINE":                        "antigravity",
		"DUQ_ENGINE_COMMAND":                "/nonexistent/agy",
		"DUQ_ENGINE_DIR":                    t.TempDir(),
		"DUQ_ENGINE_TIMEOUT":                "600",
		"DUQ_CONTEXT_LIMIT":                 "150000",
		"DUQ_CONTEXT_KEEP_TURNS":            "10",
		"DUQ_DEFAULT_CHANNEL":               "telegram",
	}
}

// without returns env without the variable key.
func without(env map[string]string, key string) map[string]string {
	out := maps.Clone(env)
	delete(out, key)
	return out
}

// with returns env with the variable key set to value.
func with(env map[string]string, key, value string) map[string]string {
	out := maps.Clone(env)
	out[key] = value
	return out
}

// ran is what a run of the core left: its exit code and what it wrote to its standard output and error.
type ran struct {
	code           int
	stdout, stderr string
}

// runCore calls the function main calls with the revision, the environment env, an empty standard input and the
// arguments, and returns what it left. The run must open nothing outside its process.
func runCore(t *testing.T, revision string, env map[string]string, args ...string) ran {
	t.Helper()
	return runCoreWith(t, closedOutside(t), revision, env, args...)
}

// closedOutside is what the core opens outside its process when a test fails at any attempt to open it.
func closedOutside(t *testing.T) outside {
	return outside{
		database: func(context.Context, *pgxpool.Config) (database, error) {
			t.Error("the run opened the database")
			return database{}, errors.New("no database")
		},
		transport: unreachableTransport{},
	}
}

// unreachableTransport is an HTTP transport through which no request reaches a server.
type unreachableTransport struct{}

func (unreachableTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no route to the server")
}

// inMemory is what the core opens outside its process when its database is the identity ids in memory; it keeps no
// credentials, which the engine of coreEnvironment does not use.
func inMemory(ids identity.Identity) outside {
	return outside{
		database: func(context.Context, *pgxpool.Config) (database, error) {
			return database{
				identity:    ids,
				journal:     journaltest.New(),
				credentials: func(string) engine.Credentials { return nil },
				prepare:     func(context.Context) error { return nil },
				ping:        func(context.Context) error { return nil },
				close:       func() {},
			}, nil
		},
		transport: unreachableTransport{},
	}
}

// runCoreWith is runCore with what the run opens outside its process.
func runCoreWith(t *testing.T, open outside, revision string, env map[string]string, args ...string) ran {
	t.Helper()
	dir := t.TempDir()
	stdin := create(t, filepath.Join(dir, "stdin"))
	stdout := create(t, filepath.Join(dir, "stdout"))
	stderr := create(t, filepath.Join(dir, "stderr"))
	lookup := func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
	code := run(program{revision: revision, env: lookup, in: stdin, out: stdout, err: stderr, open: open}, args)
	return ran{code: code, stdout: read(t, stdout.Name()), stderr: read(t, stderr.Name())}
}

// create creates the file at path, which is closed when the test ends.
func create(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	return f
}

// read returns the content of the file at path.
func read(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// assertOneLineError checks an exit with code 1 and one standard error line that starts with "duq: " and contains
// want.
func assertOneLineError(t *testing.T, r ran, want string) {
	t.Helper()
	if r.code != 1 {
		t.Errorf("exit code %d, want 1", r.code)
	}
	if !strings.HasPrefix(r.stderr, "duq: ") || strings.Count(r.stderr, "\n") != 1 || !strings.HasSuffix(r.stderr, "\n") {
		t.Errorf("stderr %q is not one line starting with %q", r.stderr, "duq: ")
	}
	if !strings.Contains(r.stderr, want) {
		t.Errorf("stderr %q does not contain %q", r.stderr, want)
	}
}

func TestCoreVariableAbsent(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", without(coreEnvironment(t), "DUQ_NATS_URL")), "DUQ_NATS_URL")
}

func TestCoreRefusesToStartWithoutTheContextLimit(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", without(coreEnvironment(t), "DUQ_CONTEXT_LIMIT")), "DUQ_CONTEXT_LIMIT")
}

func TestCoreRefusesAContextLimitOfZero(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", with(coreEnvironment(t), "DUQ_CONTEXT_LIMIT", "0")), "DUQ_CONTEXT_LIMIT")
}

func TestCoreRefusesANegativeNumberOfKeptTurns(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", with(coreEnvironment(t), "DUQ_CONTEXT_KEEP_TURNS", "-1")), "DUQ_CONTEXT_KEEP_TURNS")
}

func TestCoreRefusesAnEngineTimeLimitOfZero(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", with(coreEnvironment(t), "DUQ_ENGINE_TIMEOUT", "0")), "DUQ_ENGINE_TIMEOUT")
}

func TestCoreRefusesTheNativeEngineWithoutAnAddress(t *testing.T) {
	t.Parallel()
	env := with(with(coreEnvironment(t), "DUQ_ENGINE", "native"), "DUQ_ENGINE_URL", "")
	assertOneLineError(t, runCore(t, "rev", env), "DUQ_ENGINE_URL")
}

func TestUnparseableDatabaseAddress(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", with(coreEnvironment(t), "DUQ_POSTGRES_DSN", "not a dsn")), "DUQ_POSTGRES_DSN")
}

func TestAMissingVariableOfTheDefaultChannelStopsTheCore(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", without(coreEnvironment(t), "DUQ_TELEGRAM_BOT_TOKEN")), "DUQ_TELEGRAM_BOT_TOKEN")
}

func TestUnknownEngineName(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", with(coreEnvironment(t), "DUQ_ENGINE", "nothing")), "DUQ_ENGINE")
}

func TestEngineDirectoryIsRelative(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", with(coreEnvironment(t), "DUQ_ENGINE_DIR", "work")), "DUQ_ENGINE_DIR")
}

// assertExit checks the exit code and that the standard error is the one line want.
func assertExit(t *testing.T, r ran, code int, want string) {
	t.Helper()
	if r.code != code {
		t.Errorf("exit code %d, want %d", r.code, code)
	}
	if r.stderr != want+"\n" {
		t.Errorf("stderr %q, want %q", r.stderr, want+"\n")
	}
}

func TestCoreRefusesAnUnknownDefaultChannel(t *testing.T) {
	t.Parallel()
	r := runCore(t, "rev", with(coreEnvironment(t), "DUQ_DEFAULT_CHANNEL", "nothing"))
	assertExit(t, r, 1, `duq: DUQ_DEFAULT_CHANNEL: no channel named "nothing" is run by the core`)
}

func TestCoreRefusesToStartWithoutTheDefaultChannel(t *testing.T) {
	t.Parallel()
	assertOneLineError(t, runCore(t, "rev", without(coreEnvironment(t), "DUQ_DEFAULT_CHANNEL")), "DUQ_DEFAULT_CHANNEL")
}

func TestCoreBuiltWithoutARevision(t *testing.T) {
	t.Parallel()
	assertExit(t, runCore(t, "", coreEnvironment(t)), 1, "duq: built without a revision")
}

func TestUnknownCoreSubcommand(t *testing.T) {
	t.Parallel()
	assertExit(t, runCore(t, "rev", coreEnvironment(t), "frobnicate"), 1, "duq: unknown command: frobnicate")
}

func TestExtraArgumentAfterHealthcheck(t *testing.T) {
	t.Parallel()
	assertExit(t, runCore(t, "rev", coreEnvironment(t), "healthcheck", "extra"), 1, "duq: unexpected argument: extra")
}

func TestExtraArgumentAfterLogin(t *testing.T) {
	t.Parallel()
	assertExit(t, runCore(t, "rev", coreEnvironment(t), "login", "extra"), 1, "duq: unexpected argument: extra")
}

func TestLoginStatusReportsAnError(t *testing.T) {
	t.Parallel()
	r := runCore(t, "rev", with(coreEnvironment(t), "DUQ_ENGINE", "nothing"), "login", "--status")
	assertExit(t, r, 2, `duq: DUQ_ENGINE: no engine adapter named "nothing"`)
}

func TestExtraArgumentAfterInstall(t *testing.T) {
	t.Parallel()
	assertExit(t, runCore(t, "rev", nil, "install", "extra"), 1, "duq: unexpected argument: extra")
}

// TestLoginStartsWithoutTimeLimitsAndReportsAMissingRuntime runs duq login with the core's configuration, which holds
// no time limit of a sign-in, so that it reaches the engine's runtime, whose executable does not exist.
func TestLoginStartsWithoutTimeLimitsAndReportsAMissingRuntime(t *testing.T) {
	t.Parallel()
	r := runCore(t, "rev", with(coreEnvironment(t), "DUQ_ENGINE_COMMAND", "/nonexistent/runtime"), "login")
	assertOneLineError(t, r, "DUQ_ENGINE_COMMAND")
}

func TestDeploymentRefusesAnArgumentThatIsNotAHash(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("0123456789", 4)
	for name, args := range map[string][]string{
		"a command":      {"id; reboot"},
		"no argument":    nil,
		"two hashes":     {hash, hash},
		"39 characters":  {hash[:39]},
		"uppercase":      {strings.ToUpper(strings.Repeat("abcdef0123", 4))},
		"a flag of help": {"-h"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := runCore(t, "rev", coreEnvironment(t), append([]string{"deploy"}, args...)...)
			assertExit(t, r, 2, "duq: not a commit hash")
		})
	}
}

func TestPairingStatusWithoutAnOwner(t *testing.T) {
	t.Parallel()
	r := runCoreWith(t, inMemory(identitytest.New()), "rev", coreEnvironment(t), "pair", "--status")
	if r.code != 1 || r.stdout != "" || r.stderr != "" {
		t.Fatalf("pair --status exited with %d, stdout %q, stderr %q; want 1 and nothing printed", r.code, r.stdout, r.stderr)
	}
}

func TestPairingByAnIdentifier(t *testing.T) {
	t.Parallel()
	ids := identitytest.New()
	env := coreEnvironment(t)

	r := runCoreWith(t, inMemory(ids), "rev", env, "pair", "--external-id", "42")

	if r.code != 0 || r.stdout != "Owner: 42\n" {
		t.Fatalf("pair --external-id 42 exited with %d, stdout %q, stderr %q; want 0 and Owner: 42", r.code, r.stdout, r.stderr)
	}
	if r := runCoreWith(t, inMemory(ids), "rev", env, "pair", "--status"); r.code != 0 {
		t.Fatalf("pair --status after the pairing exited with %d, stderr %q; want 0", r.code, r.stderr)
	}
}

// TestUnparseableBusAddress gives the core the connection of the bus it runs with: an address that cannot be parsed
// fails before any connection is tried.
func TestUnparseableBusAddress(t *testing.T) {
	t.Parallel()
	open := inMemory(identitytest.New())
	open.bus = bus.Connect
	assertOneLineError(t, runCoreWith(t, open, "rev", with(coreEnvironment(t), "DUQ_NATS_URL", "://")), "DUQ_NATS_URL")
}
