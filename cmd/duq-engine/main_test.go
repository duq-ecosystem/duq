package main

import (
	"maps"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/version"
)

func TestMain(m *testing.M) {
	version.Revision = "test"
	m.Run()
}

// start runs the program with args in the environment env and returns its exit code and standard error.
func start(args []string, env map[string]string) (int, string) {
	var stderr strings.Builder
	code := run(args, func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}, nil, nil, &stderr)
	return code, stderr.String()
}

func TestAnUnknownCommandIsRejected(t *testing.T) {
	t.Parallel()
	code, stderr := start([]string{"nothing"}, nil)
	if want := "duq-engine: unknown command: nothing\n"; code != 1 || stderr != want {
		t.Errorf("the program exited with %d and %q, want 1 and %q", code, stderr, want)
	}
}

func TestAnExtraArgumentAfterLoginIsRejected(t *testing.T) {
	t.Parallel()
	code, stderr := start([]string{"login", "extra"}, nil)
	if want := "duq-engine: unexpected argument: extra\n"; code != 1 || stderr != want {
		t.Errorf("the program exited with %d and %q, want 1 and %q", code, stderr, want)
	}
}

// adapters returns the names of the registered engine adapters whose Runtime is runtime.
func adapters(t *testing.T, runtime bool) []string {
	t.Helper()
	var names []string
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Runtime == runtime {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		t.Fatalf("no engine adapter has Runtime %v", runtime)
	}
	return names
}

// complete returns an environment of the engine name that holds every variable of the program, with changes applied.
func complete(name string, changes map[string]string) map[string]string {
	env := map[string]string{
		"DUQ_ENGINE":           name,
		"DUQ_ENGINE_COMMAND":   "/opt/runtime/bin/runtime",
		"DUQ_ENGINE_DIR":       "/var/lib/duq/engine",
		"DUQ_ENGINE_TIMEOUT":   "120",
		"DUQ_ENGINE_GRPC_ADDR": ":9091",
		"DUQ_GATEWAY_ADDR":     "gateway:9090",
	}
	maps.Copy(env, changes)
	for key, value := range changes {
		if value == "" {
			delete(env, key)
		}
	}
	return env
}

// wantFailure reports a run that did not exit with code and one line on standard error that starts with
// `duq-engine: ` and contains each of names.
func wantFailure(t *testing.T, code int, stderr string, wantCode int, names ...string) {
	t.Helper()
	if code != wantCode || !strings.HasPrefix(stderr, "duq-engine: ") || strings.Count(stderr, "\n") != 1 {
		t.Errorf("the program exited with %d and %q, want %d and one line that starts with duq-engine: ", code, stderr, wantCode)
	}
	for _, name := range names {
		if !strings.Contains(stderr, name) {
			t.Errorf("the program's error %q does not name %s", stderr, name)
		}
	}
}

func TestTheRuntimesProgramRefusesAnEngineWithoutARuntime(t *testing.T) {
	t.Parallel()
	for _, name := range adapters(t, false) {
		code, stderr := start(nil, map[string]string{"DUQ_ENGINE": name})
		if want := "duq-engine: DUQ_ENGINE: the engine " + name + " has no runtime\n"; code != 1 || stderr != want {
			t.Errorf("the program exited with %d and %q, want 1 and %q", code, stderr, want)
		}
	}
}

func TestTheRuntimesSignInRefusesAnEngineWithoutARuntime(t *testing.T) {
	t.Parallel()
	for _, name := range adapters(t, false) {
		want := "duq-engine: DUQ_ENGINE: the engine " + name + " is signed in by duq-gateway login\n"
		code, stderr := start([]string{"login"}, map[string]string{"DUQ_ENGINE": name})
		if code != 1 || stderr != want {
			t.Errorf("login exited with %d and %q, want 1 and %q", code, stderr, want)
		}
		code, stderr = start([]string{"login", "--status"}, map[string]string{"DUQ_ENGINE": name})
		if code != 2 || stderr != want {
			t.Errorf("login --status exited with %d and %q, want 2 and %q", code, stderr, want)
		}
	}
}

func TestAMissingVariableIsNamed(t *testing.T) {
	t.Parallel()
	name := adapters(t, true)[0]
	for _, key := range []string{"DUQ_ENGINE", "DUQ_ENGINE_COMMAND", "DUQ_ENGINE_DIR", "DUQ_ENGINE_TIMEOUT", "DUQ_ENGINE_GRPC_ADDR", "DUQ_GATEWAY_ADDR"} {
		code, stderr := start(nil, complete(name, map[string]string{key: ""}))
		wantFailure(t, code, stderr, 1, key)
	}
	for _, key := range []string{"DUQ_ENGINE", "DUQ_ENGINE_COMMAND", "DUQ_ENGINE_DIR", "DUQ_ENGINE_TIMEOUT", "DUQ_GATEWAY_ADDR"} {
		code, stderr := start([]string{"login"}, complete(name, map[string]string{key: ""}))
		wantFailure(t, code, stderr, 1, key)
		code, stderr = start([]string{"login", "--status"}, complete(name, map[string]string{key: ""}))
		wantFailure(t, code, stderr, 2, key)
	}
	code, stderr := start([]string{"healthcheck"}, nil)
	wantFailure(t, code, stderr, 1, "DUQ_ENGINE_GRPC_ADDR")
}

func TestAnUnknownEngineNameIsNamed(t *testing.T) {
	t.Parallel()
	code, stderr := start(nil, complete("nothing", nil))
	wantFailure(t, code, stderr, 1, "DUQ_ENGINE")
}

func TestAnInvalidVariableIsNamed(t *testing.T) {
	t.Parallel()
	name := adapters(t, true)[0]
	for key, value := range map[string]string{
		"DUQ_ENGINE_DIR":     "work",
		"DUQ_ENGINE_COMMAND": "bin/runtime",
		"DUQ_ENGINE_TIMEOUT": "0",
	} {
		code, stderr := start(nil, complete(name, map[string]string{key: value}))
		wantFailure(t, code, stderr, 1, key)
	}
}
