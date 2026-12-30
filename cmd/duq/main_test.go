package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"google.golang.org/grpc/test/bufconn"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"

	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/compose"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/skills/skillstest"
	"github.com/duq-ecosystem/duq/internal/triggers/triggerstest"
)

// channelName is the name of the channel the tests configure, whose adapter channels returns.
const channelName = "example"

// errNoPlatform is the failure of every call of the channel of the tests: no test reaches a platform.
var errNoPlatform = errors.New("no platform")

// channels returns the registered channel adapters and, under channelName, the adapter of a channel in memory whose
// every call fails, which pairs and reaches nobody.
func channels(transport http.RoundTripper) map[string]channeladapter.Adapter {
	adapters := registry.Adapters(transport)
	adapters[channelName] = channeladapter.Adapter{
		New: func(lookup func(string) (string, bool), _ string, _ *slog.Logger) (channeladapter.Checked, error) {
			if _, ok := lookup("DUQ_EXAMPLE_ADDRESS"); !ok {
				return nil, errors.New("DUQ_EXAMPLE_ADDRESS is not set")
			}
			ch := channeltest.New(channelName)
			ch.Fail(errNoPlatform)
			return ch.Pairing(), nil
		},
		Install: &channeladapter.Install{},
	}
	return adapters
}

// only returns the registry of the one channel adapter, under channelName.
func only(adapter channeladapter.Adapter) func(http.RoundTripper) map[string]channeladapter.Adapter {
	return func(http.RoundTripper) map[string]channeladapter.Adapter {
		return map[string]channeladapter.Adapter{channelName: adapter}
	}
}

// coreEnvironment is a valid configuration of the core whose database, platform and runtime no test reaches:
// every test that uses it ends before the core contacts any of them.
func coreEnvironment(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"DUQ_HTTP_ADDR":                 "127.0.0.1:0",
		"DUQ_POSTGRES_DSN":              "postgres://duq@database.invalid:5432/duq",
		"DUQ_NODES_ADDR":                "127.0.0.1:0",
		"DUQ_NEST_ADDR":                 "127.0.0.1:0",
		"DUQ_EXAMPLE_ADDRESS":           "http://platform.invalid",
		"DUQ_ENGINE":                    runtimeEngine(t),
		"DUQ_ENGINE_COMMAND":            "/nonexistent/runtime",
		"DUQ_ENGINE_DIR":                t.TempDir(),
		"DUQ_ENGINE_TIMEOUT":            "600",
		"DUQ_ENGINE_DOWN_AFTER":         "30",
		"DUQ_ENGINE_ADDR":               "engine.invalid:9091",
		"DUQ_CONTEXT_KEEP_TURNS":        "10",
		"DUQ_TOOLS_SEARCH_LIMIT":        "5",
		"DUQ_TOOLS_LISTING_LIMIT":       "4096",
		"DUQ_JOURNAL_TURNS":             "10",
		"DUQ_JOURNAL_TEXT_LIMIT":        "2000",
		"DUQ_JOURNAL_RESULT_LIMIT":      "32768",
		"DUQ_DEFAULT_CHANNEL":           channelName,
		"DUQ_STORE_KEY":                 strings.Repeat("0123456789abcdef", 4),
		"DUQ_MCP_REGISTRY_URL":          "http://registry.invalid",
		"DUQ_CONNECTORS_SEARCH_LIMIT":   "10",
		"DUQ_CONNECTORS_TIMEOUT":        "30",
		"DUQ_CONNECTORS_SIGNIN_TIMEOUT": "600",
		"DUQ_CONNECTORS_TEXT_LIMIT":     "16384",
		"DUQ_CONNECTORS_RESULT_LIMIT":   "100000",
		"DUQ_CONNECTORS_BODY_LIMIT":     "10485760",
		"DUQ_HUB_URL":                   "https://duq.example",
		"DUQ_CLIENT_ORIGIN":             "https://203.0.113.10",
		"DUQ_CLIENT_ADDR":               "127.0.0.1:0",
		"DUQ_CLIENT_CERT_DIR":           t.TempDir(),
		"DUQ_CLIENT_LAUNCH_AGE":         "86400",
		"DUQ_PACKAGES_ADDR":             "packages.invalid:9092",
		"DUQ_PACKAGES_START_TIMEOUT":    "120",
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

// told returns the error the run told: its standard error without `duq: ` when that is the one line
// programs.TellError writes, and nothing otherwise.
func told(r ran) string {
	line, ended := strings.CutSuffix(r.stderr, "\n")
	err, named := strings.CutPrefix(line, "duq: ")
	if !ended || !named || strings.Contains(err, "\n") {
		return ""
	}
	return err
}

// runCore calls the function main calls with the revision, the environment env, an empty standard input and the
// arguments, and returns what it left. The run must open nothing outside its process.
func runCore(t *testing.T, revision string, env map[string]string, args ...string) ran {
	t.Helper()
	return runCoreWith(t, closedOutside(t), revision, env, args...)
}

// closedOutside is what the core opens outside its process when a test fails at any attempt to open it.
func closedOutside(t *testing.T) outside {
	t.Helper()
	opened := func(what string) error {
		t.Errorf("the run opened %s", what)
		return errors.New("no " + what)
	}
	return outside{
		database: func(context.Context, string, string) (database, error) {
			return database{}, opened("the database")
		},
		transport:  unreachableTransport{},
		connectors: unreachableTransport{},
		channels:   channels,
		executable: func() (string, error) { return "", opened("the program's path") },
		stack: func(compose.Stack) install.Stack {
			t.Error("the run built the installer's stack")
			return projectless{}
		},
		machine: func(compose.Machine) install.Machine {
			t.Error("the run built the installer's machine")
			return nil
		},
		listen: func(context.Context, string) (net.Listener, error) {
			return nil, opened("a listener")
		},
		serviceDial: func(context.Context, string) (net.Conn, error) { return nil, opened("the address of a service") },
	}
}

// projectless is a stack of the installer on a machine without a Compose project. It starts nothing: it answers the
// list of the projects, and any other call of it ends the test.
type projectless struct{ install.Stack }

func (projectless) Compose(context.Context, string, []string, io.Writer, io.Writer) error { return nil }

// unreachableTransport is an HTTP transport through which no request reaches a server.
type unreachableTransport struct{}

func (unreachableTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no route to the server")
}

// inMemory is what the core opens outside its process when its database is the identity ids and the store of
// secrets store, in memory.
func inMemory(ids identity.Identity, store secrets.Store) outside {
	return outside{
		database: func(context.Context, string, string) (database, error) {
			connected := connectorstest.New()
			journalStore := journaltest.New()
			return database{
				identity:   ids,
				journal:    journalStore,
				records:    journalStore,
				connectors: connected,
				decisions:  connected,
				secrets:    store,
				skills:     skillstest.New(),
				triggers:   triggerstest.New(),
				migrate:    func(context.Context) error { return nil },
				ping:       func(context.Context) error { return nil },
				close:      func() {},
			}, nil
		},
		transport:  unreachableTransport{},
		connectors: unreachableTransport{},
		channels:   channels,
	}
}

// keptCredential returns a store of secrets in memory that holds a credential of the channel the tests configure.
func keptCredential(t *testing.T) *secretstest.Memory {
	t.Helper()
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Channel(channelName), "credential"); err != nil {
		t.Fatal(err)
	}
	return store
}

// runCoreWith is runCore with what the run opens outside its process.
func runCoreWith(t *testing.T, open outside, revision string, env map[string]string, args ...string) ran {
	t.Helper()
	return runCoreOn(t, open, "", revision, env, args...)
}

// runCoreOn is runCoreWith with input on the standard input.
func runCoreOn(t *testing.T, open outside, input, revision string, env map[string]string, args ...string) ran {
	t.Helper()
	p := coreProgram(t, open, input, revision, env)
	code := run(p, args)
	return ran{code: code, stdout: read(t, p.out.Name()), stderr: read(t, p.err.Name())}
}

// coreProgram returns the program of a run with what it opens outside its process, input on the standard input, the
// revision and the environment env; its standard output and error are files of the test.
func coreProgram(t *testing.T, open outside, input, revision string, env map[string]string) program {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "stdin"), []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	stdin, err := os.Open(filepath.Join(dir, "stdin")) //nolint:gosec // G304: a path in the test's temporary directory.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stdin.Close(); err != nil {
			t.Error(err)
		}
	})
	stdout := create(t, filepath.Join(dir, "stdout"))
	stderr := create(t, filepath.Join(dir, "stderr"))
	environ := make([]string, 0, len(env))
	for key, value := range env {
		environ = append(environ, key+"="+value)
	}
	return program{revision: revision, environ: environ, in: stdin, out: stdout, err: stderr, open: open}
}

// create creates the file at path, which is closed when the test ends.
func create(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Create(path) //nolint:gosec // G304: a path in the test's temporary directory.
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
	content, err := os.ReadFile(path) //nolint:gosec // G304: a path in the test's temporary directory.
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// withKeptCredential is inMemory with an empty identity and a kept credential of the channel the tests configure.
func withKeptCredential(t *testing.T) outside {
	t.Helper()
	return inMemory(identitytest.New(), keptCredential(t))
}

// withPostgres is closedOutside that opens the database in Postgres, as the core does.
func withPostgres(t *testing.T) outside {
	t.Helper()
	open := closedOutside(t)
	open.database = openPostgres
	return open
}

// Pipeline: A missing variable is reported without starting a process.
func TestAVariableAbsentOrWrongStopsTheCoreAndIsNamed(t *testing.T) {
	t.Parallel()
	core := coreEnvironment(t)
	provider := with(with(core, "DUQ_ENGINE", providerEngine(t)), "DUQ_ENGINE_URL", "http://provider.invalid")
	scenarios := []struct {
		name  string
		named string
		env   map[string]string
		open  func(t *testing.T) outside
	}{
		{name: "Core_refuses_to_start_without_the_database", named: "DUQ_POSTGRES_DSN", env: without(core, "DUQ_POSTGRES_DSN"), open: closedOutside},
		{name: "Core_refuses_an_address_of_the_database_it_cannot_parse", named: "DUQ_POSTGRES_DSN", env: with(core, "DUQ_POSTGRES_DSN", "not a dsn"), open: withPostgres},
		{name: "Core_refuses_to_start_without_its_HTTP_address", named: "DUQ_HTTP_ADDR", env: without(core, "DUQ_HTTP_ADDR"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_nodes_address", named: "DUQ_NODES_ADDR", env: without(core, "DUQ_NODES_ADDR"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_nest_address", named: "DUQ_NEST_ADDR", env: without(core, "DUQ_NEST_ADDR"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_store_key", named: "DUQ_STORE_KEY", env: without(core, "DUQ_STORE_KEY"), open: closedOutside},
		{name: "Pipeline_Store_key_of_a_wrong_form", named: "DUQ_STORE_KEY", env: with(core, "DUQ_STORE_KEY", "abc"), open: withPostgres},
		{name: "Pipeline_A_count_of_kept_turns_below_zero_stops_the_core", named: "DUQ_CONTEXT_KEEP_TURNS: below zero: -1", env: with(core, "DUQ_CONTEXT_KEEP_TURNS", "-1"), open: closedOutside},
		// Pipeline: A limit of the discovery that is absent or not above zero stops the core.
		{name: "Core_refuses_to_start_without_the_search_limit", named: "DUQ_TOOLS_SEARCH_LIMIT", env: without(core, "DUQ_TOOLS_SEARCH_LIMIT"), open: closedOutside},
		{name: "Core_refuses_a_search_limit_of_zero", named: "DUQ_TOOLS_SEARCH_LIMIT", env: with(core, "DUQ_TOOLS_SEARCH_LIMIT", "0"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_listing_limit", named: "DUQ_TOOLS_LISTING_LIMIT", env: without(core, "DUQ_TOOLS_LISTING_LIMIT"), open: closedOutside},
		{name: "Core_refuses_a_listing_limit_of_zero", named: "DUQ_TOOLS_LISTING_LIMIT", env: with(core, "DUQ_TOOLS_LISTING_LIMIT", "0"), open: closedOutside},
		// Pipeline: A journal bound that is absent or not above zero stops the core.
		{name: "Core_refuses_to_start_without_the_journal_turns_limit", named: "DUQ_JOURNAL_TURNS", env: without(core, "DUQ_JOURNAL_TURNS"), open: closedOutside},
		{name: "Core_refuses_a_journal_turns_limit_of_zero", named: "DUQ_JOURNAL_TURNS", env: with(core, "DUQ_JOURNAL_TURNS", "0"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_journal_text_limit", named: "DUQ_JOURNAL_TEXT_LIMIT", env: without(core, "DUQ_JOURNAL_TEXT_LIMIT"), open: closedOutside},
		{name: "Core_refuses_a_journal_text_limit_of_zero", named: "DUQ_JOURNAL_TEXT_LIMIT", env: with(core, "DUQ_JOURNAL_TEXT_LIMIT", "0"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_journal_result_limit", named: "DUQ_JOURNAL_RESULT_LIMIT", env: without(core, "DUQ_JOURNAL_RESULT_LIMIT"), open: closedOutside},
		{name: "Core_refuses_a_journal_result_limit_of_zero", named: "DUQ_JOURNAL_RESULT_LIMIT", env: with(core, "DUQ_JOURNAL_RESULT_LIMIT", "0"), open: closedOutside},
		{name: "Pipeline_DUQ_ENGINE_DOWN_AFTER_not_above_zero_stops_the_core", named: "DUQ_ENGINE_DOWN_AFTER: not above zero: 0", env: with(core, "DUQ_ENGINE_DOWN_AFTER", "0"), open: closedOutside},
		{name: "Pipeline_A_value_that_must_be_above_zero_is_refused_when_it_is_read", named: "DUQ_ENGINE_TIMEOUT: not above zero: 0", env: with(provider, "DUQ_ENGINE_TIMEOUT", "0"), open: closedOutside},
		{name: "Core_refuses_a_providers_engine_without_an_address", named: "DUQ_ENGINE_URL", env: with(provider, "DUQ_ENGINE_URL", ""), open: closedOutside},
		{name: "Pipeline_The_core_refuses_to_start_without_an_engine", named: "DUQ_ENGINE", env: with(core, "DUQ_ENGINE", ""), open: closedOutside},
		{name: "Pipeline_An_engine_nobody_registered_stops_the_core", named: "DUQ_ENGINE: ", env: with(core, "DUQ_ENGINE", "nobody"), open: closedOutside},
		// Pipeline: A wrong variable of the catalogue stops the core.
		{name: "Core_refuses_to_start_without_the_registrys_address", named: "DUQ_MCP_REGISTRY_URL", env: without(core, "DUQ_MCP_REGISTRY_URL"), open: closedOutside},
		{name: "Core_refuses_a_registrys_address_that_is_not_one", named: "DUQ_MCP_REGISTRY_URL", env: with(core, "DUQ_MCP_REGISTRY_URL", "registry"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_connectors_search_limit", named: "DUQ_CONNECTORS_SEARCH_LIMIT", env: without(core, "DUQ_CONNECTORS_SEARCH_LIMIT"), open: closedOutside},
		{name: "Core_refuses_a_connectors_search_limit_of_zero", named: "DUQ_CONNECTORS_SEARCH_LIMIT", env: with(core, "DUQ_CONNECTORS_SEARCH_LIMIT", "0"), open: closedOutside},
		// Pipeline: A bound that is absent or not above zero stops the core.
		{name: "Core_refuses_to_start_without_the_connectors_time_limit", named: "DUQ_CONNECTORS_TIMEOUT", env: without(core, "DUQ_CONNECTORS_TIMEOUT"), open: closedOutside},
		{name: "Pipeline_A_bound_that_is_not_above_zero_stops_the_core", named: "DUQ_CONNECTORS_TIMEOUT: not above zero: 0", env: with(core, "DUQ_CONNECTORS_TIMEOUT", "0"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_sign-ins_time_limit", named: "DUQ_CONNECTORS_SIGNIN_TIMEOUT", env: without(core, "DUQ_CONNECTORS_SIGNIN_TIMEOUT"), open: closedOutside},
		{name: "Core_refuses_a_sign-ins_time_limit_of_zero", named: "DUQ_CONNECTORS_SIGNIN_TIMEOUT", env: with(core, "DUQ_CONNECTORS_SIGNIN_TIMEOUT", "0"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_bound_of_a_servers_text", named: "DUQ_CONNECTORS_TEXT_LIMIT", env: without(core, "DUQ_CONNECTORS_TEXT_LIMIT"), open: closedOutside},
		{name: "Core_refuses_a_bound_of_a_servers_text_of_zero", named: "DUQ_CONNECTORS_TEXT_LIMIT", env: with(core, "DUQ_CONNECTORS_TEXT_LIMIT", "0"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_bound_of_a_calls_result", named: "DUQ_CONNECTORS_RESULT_LIMIT", env: without(core, "DUQ_CONNECTORS_RESULT_LIMIT"), open: closedOutside},
		{name: "Core_refuses_a_bound_of_a_calls_result_of_zero", named: "DUQ_CONNECTORS_RESULT_LIMIT", env: with(core, "DUQ_CONNECTORS_RESULT_LIMIT", "0"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_bound_of_a_response", named: "DUQ_CONNECTORS_BODY_LIMIT", env: without(core, "DUQ_CONNECTORS_BODY_LIMIT"), open: closedOutside},
		{name: "Core_refuses_a_bound_of_a_response_of_zero", named: "DUQ_CONNECTORS_BODY_LIMIT", env: with(core, "DUQ_CONNECTORS_BODY_LIMIT", "0"), open: closedOutside},
		// Pipeline: A wrong variable of the sign-in stops the core.
		{name: "Core_refuses_to_start_without_the_hubs_address", named: "DUQ_HUB_URL", env: without(core, "DUQ_HUB_URL"), open: closedOutside},
		{name: "Core_refuses_a_hubs_address_with_a_path", named: "DUQ_HUB_URL", env: with(core, "DUQ_HUB_URL", "https://duq.example/x"), open: closedOutside},
		{name: "Core_refuses_a_hubs_address_that_is_not_HTTPS", named: "DUQ_HUB_URL", env: with(core, "DUQ_HUB_URL", "http://duq.example"), open: closedOutside},
		// Pipeline: Wrong client configuration stops the core
		{name: "Core_refuses_to_start_without_the_client_launch_age", named: "DUQ_CLIENT_LAUNCH_AGE", env: without(core, "DUQ_CLIENT_LAUNCH_AGE"), open: closedOutside},
		{name: "Core_refuses_a_client_launch_age_of_zero", named: "DUQ_CLIENT_LAUNCH_AGE", env: with(core, "DUQ_CLIENT_LAUNCH_AGE", "0"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_client_origin", named: "DUQ_CLIENT_ORIGIN", env: without(core, "DUQ_CLIENT_ORIGIN"), open: closedOutside},
		{name: "Core_refuses_an_invalid_client_origin", named: "DUQ_CLIENT_ORIGIN", env: with(core, "DUQ_CLIENT_ORIGIN", "http://203.0.113.10"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_client_addr", named: "DUQ_CLIENT_ADDR", env: without(core, "DUQ_CLIENT_ADDR"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_client_cert_dir", named: "DUQ_CLIENT_CERT_DIR", env: without(core, "DUQ_CLIENT_CERT_DIR"), open: closedOutside},
		// Pipeline: The core of a runtime's engine refuses to start without the service's address.
		// Pipeline: Engine address absent.
		{name: "Core_refuses_to_start_without_the_engines_address", named: "DUQ_ENGINE_ADDR", env: without(core, "DUQ_ENGINE_ADDR"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_address_of_the_packages", named: "DUQ_PACKAGES_ADDR", env: without(core, "DUQ_PACKAGES_ADDR"), open: closedOutside},
		{name: "Core_refuses_to_start_without_the_bound_of_a_packages_start", named: "DUQ_PACKAGES_START_TIMEOUT", env: without(core, "DUQ_PACKAGES_START_TIMEOUT"), open: closedOutside},
		{name: "Core_refuses_a_bound_of_a_packages_start_of_zero", named: "DUQ_PACKAGES_START_TIMEOUT", env: with(core, "DUQ_PACKAGES_START_TIMEOUT", "0"), open: closedOutside},
		// Pipeline: A core without DUQ_DEFAULT_CHANNEL names the variable.
		{name: "Core_refuses_to_start_without_the_default_channel", named: "DUQ_DEFAULT_CHANNEL", env: without(core, "DUQ_DEFAULT_CHANNEL"), open: closedOutside},
		// Pipeline: A missing variable of the default channel stops the core.
		{name: "A_missing_variable_of_the_default_channel_stops_the_core", named: "DUQ_EXAMPLE_ADDRESS", env: without(core, "DUQ_EXAMPLE_ADDRESS"), open: withKeptCredential},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			r := runCoreWith(t, scenario.open(t), "rev", scenario.env)
			if r.code != 1 || !strings.Contains(told(r), scenario.named) {
				t.Errorf("duq left %+v; want 1 and one line of duq: naming %s", r, scenario.named)
			}
		})
	}
}

// Pipeline: Every wrong variable of the core is told on one line.
func TestEveryWrongVariableOfTheCoreIsNamedInOneError(t *testing.T) {
	t.Parallel()
	env := with(with(with(coreEnvironment(t), "DUQ_HUB_URL", "http://duq.example"), "DUQ_NEST_ADDR", ""), "DUQ_TOOLS_SEARCH_LIMIT", "0")
	r := runCore(t, "rev", env)
	want := ran{code: 1, stderr: `duq: environment variable "DUQ_NEST_ADDR" should not be empty DUQ_TOOLS_SEARCH_LIMIT: not above zero: 0 ` +
		`DUQ_HUB_URL: not https://<host> without a path: "http://duq.example"` + "\n"}
	if r != want {
		t.Errorf("duq left %+v; want %+v", r, want)
	}
}

// listening is inMemory with a kept credential, an owner paired in a channel in memory that accepts its check, and
// listeners of the test: an address with a port is a listener in memory already closed, so that the core ends once it
// serves; any other address is refused.
func listening(t *testing.T) outside {
	t.Helper()
	ids := identitytest.New()
	if err := ids.PairOwner(t.Context(), identity.Account{Channel: channelName, ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	open := inMemory(ids, keptCredential(t))
	open.channels = only(channeladapter.Adapter{New: func(func(string) (string, bool), string, *slog.Logger) (channeladapter.Checked, error) {
		return channeltest.New(channelName), nil
	}})
	open.listen = func(_ context.Context, addr string) (net.Listener, error) {
		if _, _, err := net.SplitHostPort(addr); err != nil {
			return nil, err
		}
		lis := bufconn.Listen(1 << 10)
		return lis, lis.Close()
	}
	open.clientTLS = func(_ context.Context, addr, _, _ string) (net.Listener, error) {
		if _, _, err := net.SplitHostPort(addr); err != nil {
			return nil, err
		}
		lis := bufconn.Listen(1 << 10)
		return lis, lis.Close()
	}
	return open
}

// Pipeline: A node address that is no address stops the core.
func TestANodeAddressThatIsNoAddressStopsTheCore(t *testing.T) {
	t.Parallel()
	r := runCoreWith(t, listening(t), "rev", with(coreEnvironment(t), "DUQ_NODES_ADDR", "nowhere"))
	if r.code != 1 || !strings.HasPrefix(told(r), "DUQ_NODES_ADDR: ") {
		t.Errorf("duq with DUQ_NODES_ADDR=nowhere left %+v; want 1 and one line that begins with duq: DUQ_NODES_ADDR: ", r)
	}
}

// Pipeline: The core's log is lines of JSON.
// Pipeline: The shipped table passes the check of the registered adapters.
// Pipeline: The tests of the core run on the registered adapters.
func TestTheCoresLogIsLinesOfJSON(t *testing.T) {
	t.Parallel()
	r := runCoreWith(t, listening(t), "rev", coreEnvironment(t))
	listened := false
	for line := range strings.Lines(r.stdout) {
		var entry struct {
			Time  string `json:"time"`
			Level string `json:"level"`
			Msg   string `json:"msg"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil || entry.Time == "" || entry.Level == "" || entry.Msg == "" {
			t.Errorf("duq logged the line %q (%v); want one JSON object with time, level and msg", line, err)
		}
		listened = listened || entry.Msg == "listening"
	}
	if !listened {
		t.Errorf("duq logged %q; want a line listening", r.stdout)
	}
}

// Pipeline: A channel nobody registered cannot pair.
// Pipeline: The core refuses an unknown default channel.
// Pipeline: An unknown default channel stops the core.
func TestTheCoreAndThePairingRefuseAnUnknownDefaultChannel(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{"core": nil, "pairing": {"pair"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := runCore(t, "rev", with(coreEnvironment(t), "DUQ_DEFAULT_CHANNEL", "nothing"), args...)
			if want := (ran{code: 1, stderr: "duq: DUQ_DEFAULT_CHANNEL: unknown channel \"nothing\": one of example, telegram\n"}); r != want {
				t.Errorf("duq %q with DUQ_DEFAULT_CHANNEL=nothing left %+v; want %+v", args, r, want)
			}
		})
	}
}

// Pipeline: A flag a command does not have is refused.
func TestAFlagACommandDoesNotHaveIsRefused(t *testing.T) {
	t.Parallel()
	if r, want := runCore(t, "rev", coreEnvironment(t), "pair", "--bogus"), (ran{code: 1, stderr: "duq: flag provided but not defined: -bogus\n"}); r != want {
		t.Errorf("duq pair --bogus left %+v; want %+v", r, want)
	}
}

// Pipeline: A command that opens the store refuses a key of a wrong form.
func TestACommandThatOpensTheStoreRefusesAKeyOfAWrongForm(t *testing.T) {
	t.Parallel()
	r := runCoreWith(t, withPostgres(t), "rev", with(coreEnvironment(t), "DUQ_STORE_KEY", "abc"), "credential", "--status")
	if r.code != 2 || !strings.Contains(told(r), "DUQ_STORE_KEY") {
		t.Errorf("duq credential --status with DUQ_STORE_KEY=abc left %+v; want 2 and one line of duq: naming DUQ_STORE_KEY", r)
	}
	if strings.Contains(r.stderr, "abc") {
		t.Errorf("duq credential --status with DUQ_STORE_KEY=abc wrote %q; want the key absent from it", r.stderr)
	}
}

// Pipeline: A database that cannot be opened stops the core with its error.
func TestAnErrorOfSeveralLinesIsPrintedOnOne(t *testing.T) {
	t.Parallel()
	open := closedOutside(t)
	open.database = func(context.Context, string, string) (database, error) {
		return database{}, errors.New("no database\n\there:\n  refused")
	}
	if r, want := runCoreWith(t, open, "rev", coreEnvironment(t)), (ran{code: 1, stderr: "duq: no database here: refused\n"}); r != want {
		t.Errorf("duq with a database error of several lines left %+v; want %+v", r, want)
	}
}

func TestACoreBuiltWithoutARevisionDoesNotRun(t *testing.T) {
	t.Parallel()
	if r, want := runCore(t, "", coreEnvironment(t)), (ran{code: 1, stderr: "duq: built without a revision\n"}); r != want {
		t.Errorf("duq built without a revision left %+v; want %+v", r, want)
	}
}

func TestAnUnknownCommandIsRefused(t *testing.T) {
	t.Parallel()
	if r, want := runCore(t, "rev", coreEnvironment(t), "frobnicate"), (ran{code: 1, stderr: "duq: unknown command: frobnicate\n"}); r != want {
		t.Errorf("duq frobnicate left %+v; want %+v", r, want)
	}
}

func TestAnArgumentAfterACommandWithoutArgumentsIsRefused(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"healthcheck", "login", "install", "credential", "engine", "packages"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			if r, want := runCore(t, "rev", coreEnvironment(t), command, "extra"), (ran{code: 1, stderr: "duq: unexpected argument: extra\n"}); r != want {
				t.Errorf("duq %s extra left %+v; want %+v", command, r, want)
			}
		})
	}
}

func TestTheLoginStatusOfAnUnknownEngineIsAnError(t *testing.T) {
	t.Parallel()
	r := runCore(t, "rev", with(coreEnvironment(t), "DUQ_ENGINE", "nothing"), "login", "--status")
	if want := (ran{code: 2, stderr: "duq: DUQ_ENGINE: unknown engine \"nothing\": one of antigravity, claude, native\n"}); r != want {
		t.Errorf("duq login --status left %+v; want %+v", r, want)
	}
}

// Pipeline: The sign-in refuses an unknown engine.
func TestTheSignInOfAnUnknownEngineIsRefused(t *testing.T) {
	t.Parallel()
	r := runCore(t, "rev", with(coreEnvironment(t), "DUQ_ENGINE", "nothing"), "login")
	if want := (ran{code: 1, stderr: "duq: DUQ_ENGINE: unknown engine \"nothing\": one of antigravity, claude, native\n"}); r != want {
		t.Errorf("duq login with DUQ_ENGINE=nothing left %+v; want %+v", r, want)
	}
}

// Pipeline: An error of the status check exits with 2.
func TestAnErrorOfTheStatusCheckExitsWithTwo(t *testing.T) {
	t.Parallel()
	env := map[string]string{"DUQ_ENGINE": providerEngine(t), "DUQ_ENGINE_URL": "http://provider.invalid", "DUQ_ENGINE_TIMEOUT": "600"}
	r := runCore(t, "rev", env, "login", "--status")
	if r.code != 2 || !strings.Contains(told(r), "DUQ_POSTGRES_DSN") {
		t.Errorf("duq login --status without DUQ_POSTGRES_DSN left %+v; want 2 and one line of duq: naming DUQ_POSTGRES_DSN", r)
	}
}

// Pipeline: The installer runs through the stack its outside gives.
// Pipeline: The install directory is the directory of the program.
// The directory's compose.yaml is a directory that holds a file, so the installation ends when it replaces
// compose.yaml with the checked configuration; its stack is the outside's, which starts no program.
func TestTheInstallDirectoryIsTheDirectoryOfTheProgram(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "duq"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "compose.yaml", "occupied"), 0o700); err != nil {
		t.Fatal(err)
	}
	open := closedOutside(t)
	open.executable = func() (string, error) { return filepath.Join(dir, "duq"), nil }
	open.stack = func(compose.Stack) install.Stack { return projectless{} }
	open.machine = func(compose.Machine) install.Machine { return nil }
	channel := slices.Sorted(maps.Keys(registry.Adapters(nil)))[0]
	env := with(with(with(coreEnvironment(t), "HOME", t.TempDir()), "DUQ_DEFAULT_CHANNEL", channel), "DUQ_ENGINE", providerEngine(t))

	if r := runCoreWith(t, open, "rev", env, "install"); r.code != 1 || !strings.Contains(r.stderr, filepath.Join(dir, "compose.yaml")+": ") {
		t.Errorf("duq install of the program in %s left %+v; want 1 and the failed replacement of its compose.yaml", dir, r)
	}
	want := ran{code: 1, stderr: "duq: flag provided but not defined: -dir\n"}
	if r := runCoreWith(t, open, "rev", env, "install", "--dir", "/opt/duq"); r != want {
		t.Errorf("duq install --dir /opt/duq left %+v; want %+v", r, want)
	}
}

func TestLoginNamesAMissingRuntime(t *testing.T) {
	t.Parallel()
	r := runCore(t, "rev", coreEnvironment(t), "login")
	if r.code != 1 || !strings.Contains(told(r), "DUQ_ENGINE_COMMAND") {
		t.Errorf("duq login left %+v; want 1 and one line of duq: naming DUQ_ENGINE_COMMAND", r)
	}
}

// Pipeline: A status that answers no ends with 3.
func TestAStatusThatAnswersNoEndsWithThree(t *testing.T) {
	t.Parallel()
	if r := runCoreWith(t, withKeptCredential(t), "rev", coreEnvironment(t), "pair", "--status"); r != (ran{code: 3}) {
		t.Errorf("duq pair --status left %+v; want 3 and nothing printed", r)
	}
}

// The owner is paired only by the link: a pairing by an identifier is refused and pairs nobody.
func TestAPairingByAnIdentifierIsRefused(t *testing.T) {
	t.Parallel()
	ids := identitytest.New()
	env := coreEnvironment(t)

	r := runCoreWith(t, inMemory(ids, keptCredential(t)), "rev", env, "pair", "--external-id", "42")

	if want := (ran{code: 1, stderr: "duq: flag provided but not defined: -external-id\n"}); r != want {
		t.Fatalf("duq pair --external-id 42 left %+v; want %+v", r, want)
	}
	if r := runCoreWith(t, inMemory(ids, keptCredential(t)), "rev", env, "pair", "--status"); r != (ran{code: 3}) {
		t.Errorf("duq pair --status after the refused pairing left %+v; want 3", r)
	}
}

func TestWithoutTheChannelsCredentialTheCoreAndThePairingAreRefused(t *testing.T) {
	t.Parallel()
	want := ran{code: 1, stderr: "duq: the channel " + channelName + " has no credential; run the install command on the server\n"}
	for name, args := range map[string][]string{"core": nil, "pairing": {"pair"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if r := runCoreWith(t, inMemory(identitytest.New(), secretstest.New()), "rev", coreEnvironment(t), args...); r != want {
				t.Errorf("duq %q without the channel's credential left %+v; want %+v", args, r, want)
			}
		})
	}
}

// Pipeline: A switch without its one argument prints the usage.
func TestASwitchWithoutItsOneArgumentPrintsTheUsage(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"no_argument":   nil,
		"two_arguments": {"one", "two"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := runCore(t, "rev", coreEnvironment(t), append([]string{"switch"}, args...)...)
			if want := (ran{code: 2, stderr: "duq: usage: duq switch <engine>\n"}); r != want {
				t.Errorf("duq switch %q left %+v; want %+v", args, r, want)
			}
		})
	}
}

// Pipeline: A command that waits for the owner and fails after a signal ends as an interrupt.
func TestACommandThatWaitsForTheOwnerAndFailsAfterASignalEndsAsAnInterrupt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		args []string
		// installed is set when the program runs from an install directory.
		installed bool
		want      bool
	}{
		{name: "login", args: []string{"login"}, want: true},
		{name: "install", args: []string{"install"}, want: true},
		{name: "pair", args: []string{"pair"}, want: true},
		{name: "credential", args: []string{"credential"}, want: true},
		{name: "node", args: []string{"node"}, want: true},
		{name: "deploy", args: []string{"deploy"}, want: true},
		{name: "switch", args: []string{"switch"}, want: true},
		{name: "switch_to_an_engine_that_is_none", args: []string{"switch", "none"}, installed: true, want: true},
		{name: "healthcheck", args: []string{"healthcheck"}},
		{name: "engine", args: []string{"engine"}},
		{name: "packages", args: []string{"packages"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			signalled, signal := context.WithCancel(t.Context())
			signal()
			open := inMemory(identitytest.New(), secretstest.New())
			open.stack = func(compose.Stack) install.Stack { return projectless{} }
			open.executable = func() (string, error) {
				if !tc.installed {
					return "", errors.New("no program")
				}
				return create(t, filepath.Join(t.TempDir(), "duq")).Name(), nil
			}
			err := coreProgram(t, open, "", "rev", map[string]string{"HOME": t.TempDir()}).run(signalled, tc.args)
			if err == nil || errors.Is(err, errInterrupted) != tc.want {
				t.Errorf("duq %s without its variables, after a signal, ended with %v; want an interrupt: %v", strings.Join(tc.args, " "), err, tc.want)
			}
		})
	}
}

// Pipeline: A command whose program the owner stopped ends as an interrupt.
func TestACommandWhoseProgramTheOwnerStoppedEndsAsAnInterrupt(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		// status is how the program ended, as wait(2) of Linux tells it: the signal that ended it, or its exit
		// status in the second byte.
		status syscall.WaitStatus
		want   bool
	}{
		"the exit status of an interrupt": {status: programs.StatusInterrupted << 8, want: true},
		"SIGINT":                          {status: syscall.WaitStatus(syscall.SIGINT), want: true},
		"the exit status 1":               {status: 1 << 8},
		"SIGKILL":                         {status: syscall.WaitStatus(syscall.SIGKILL)},
	} {
		failed := fmt.Errorf("the sign-in failed: %w", waited(tc.status))
		err := forOwner(func(context.Context, []string) error { return failed })(t.Context(), nil)
		if errors.Is(err, errInterrupted) != tc.want || !tc.want && !errors.Is(err, failed) {
			t.Errorf("a command whose program ended by %s, with no signal to duq, ended with %v; want an interrupt: %v, and its own error otherwise", name, err, tc.want)
		}
	}
}

// waited is the error of a program that ended with this status, as *exec.ExitError tells it.
type waited syscall.WaitStatus

func (e waited) Error() string { return "the program ended" }

func (e waited) Sys() any { return syscall.WaitStatus(e) }
