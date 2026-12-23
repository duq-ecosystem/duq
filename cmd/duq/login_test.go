package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// runtimeEnvironment is the configuration of the engine named name with a runtime, without a database or a key of
// the store: what the runtime's container is given.
func runtimeEnvironment(t *testing.T, name string) map[string]string {
	t.Helper()
	return map[string]string{
		"DUQ_ENGINE":         name,
		"DUQ_ENGINE_COMMAND": "/nonexistent/runtime",
		"DUQ_ENGINE_DIR":     t.TempDir(),
		"DUQ_ENGINE_TIMEOUT": "600",
	}
}

// Pipeline: The sign-in of a runtime needs no database.
// Pipeline: The status of a runtime's sign-in opens no database.
// Pipeline: A signed-out engine answers its status with 3.
// TestTheSignInOfARuntimeNeedsNoDatabase runs duq login --status for each adapter with a runtime that keeps what its
// sign-in obtains, with an empty engine directory and no database.
func TestTheSignInOfARuntimeNeedsNoDatabase(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if !adapter.Runtime || !adapter.Credentials {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := runCore(t, "rev", runtimeEnvironment(t, name), "login", "--status")
			if r.code != 3 || r.stderr != "" {
				t.Errorf("duq login --status of %s exited with %d, stderr %q; want 3 and nothing", name, r.code, r.stderr)
			}
		})
	}
}

// Pipeline: A kept sign-in that cannot be read names the engine's directory.
// TestAKeptSignInThatCannotBeReadNamesTheEnginesDirectory runs duq login --status for each adapter with a runtime
// that keeps what its sign-in obtains, with a directory where the file of the sign-in is.
func TestAKeptSignInThatCannotBeReadNamesTheEnginesDirectory(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if !adapter.Runtime || !adapter.Credentials {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := runtimeEnvironment(t, name)
			if err := os.Mkdir(filepath.Join(env["DUQ_ENGINE_DIR"], "credential"), 0o700); err != nil {
				t.Fatal(err)
			}
			r := runCore(t, "rev", env, "login", "--status")
			if r.code != 2 || !strings.HasPrefix(told(r), "DUQ_ENGINE_DIR: ") {
				t.Errorf("duq login --status of %s left %+v; want 2 and one line that begins with duq: DUQ_ENGINE_DIR: ", name, r)
			}
		})
	}
}

// Pipeline: The status of a sign-in kept in the store reads the store.
// Pipeline: The sign-in of an engine has one place.
// TestTheSignInOfAnEngineWithoutARuntimeIsKeptInTheStore runs duq login --status for each adapter without a runtime
// that keeps what its sign-in obtains, with a file credential in the engine's directory and an empty store: the store
// is what it reads.
func TestTheSignInOfAnEngineWithoutARuntimeIsKeptInTheStore(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Runtime || !adapter.Credentials {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := with(with(coreEnvironment(t), "DUQ_ENGINE", name), "DUQ_ENGINE_URL", "http://provider.invalid")
			if err := os.WriteFile(filepath.Join(env["DUQ_ENGINE_DIR"], "credential"), []byte("key"), 0o600); err != nil {
				t.Fatal(err)
			}
			r := runCoreWith(t, inMemory(identitytest.New(), secretstest.New()), "rev", env, "login", "--status")
			if r.code != 3 || r.stderr != "" {
				t.Errorf("duq login --status of %s exited with %d, stderr %q; want 3 and nothing", name, r.code, r.stderr)
			}
		})
	}
}

// Pipeline: The status of a kept sign-in asks no provider.
// Pipeline: The adapter's question of a kept key reaches the provider.
// Each adapter without a runtime that keeps what its sign-in obtains has a key in the store, and a provider no request
// reaches.
func TestTheStatusOfAKeptSignInAsksNoProvider(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Runtime || !adapter.Credentials {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := secretstest.New()
			if err := store.Put(t.Context(), secrets.Engine(name), "key"); err != nil {
				t.Fatal(err)
			}
			env := with(with(coreEnvironment(t), "DUQ_ENGINE", name), "DUQ_ENGINE_URL", "http://provider.invalid")
			if r := runCoreWith(t, inMemory(identitytest.New(), store), "rev", env, "login", "--status"); r != (ran{}) {
				t.Errorf("duq login --status of %s with a kept key left %+v; want 0 and nothing, no request made", name, r)
			}
			r := runCoreWith(t, inMemory(identitytest.New(), store), "rev", env, "login", "--accepted")
			if r.code != 2 || !strings.Contains(r.stderr, "no route to the server") {
				t.Errorf("duq login --accepted of %s with a kept key left %+v; want 2 and the error of the request to the provider", name, r)
			}
		})
	}
}

// refusingTransport is an HTTP transport to a provider that refuses every key.
type refusingTransport struct{}

func (refusingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusUnauthorized, Header: make(http.Header), Body: http.NoBody}, nil
}

// Pipeline: A kept key the provider refuses is kept and not accepted.
// Each adapter without a runtime that keeps what its sign-in obtains has a key in the store, and a provider that
// refuses it.
func TestAKeptKeyTheProviderRefusesIsKeptAndNotAccepted(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if adapter.Runtime || !adapter.Credentials {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := secretstest.New()
			if err := store.Put(t.Context(), secrets.Engine(name), "revoked"); err != nil {
				t.Fatal(err)
			}
			open := inMemory(identitytest.New(), store)
			open.transport = refusingTransport{}
			env := with(with(coreEnvironment(t), "DUQ_ENGINE", name), "DUQ_ENGINE_URL", "http://provider.invalid")
			for flag, want := range map[string]ran{"--accepted": {code: programs.StatusNo}, "--status": {}} {
				if r := runCoreWith(t, open, "rev", env, "login", flag); r != want {
					t.Errorf("duq login %s of %s with a revoked key left %+v; want %+v", flag, name, r, want)
				}
			}
		})
	}
}

// Pipeline: An engine that keeps no sign-in has no status.
// Pipeline: The sign-in of a runtime names the variable of a missing executable.
// Each adapter that keeps nothing of its sign-in refuses the status, and answers --accepted by asking its runtime.
func TestAnEngineThatKeepsNoSignInHasNoStatus(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if !adapter.Runtime || adapter.Credentials {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := runCore(t, "rev", runtimeEnvironment(t, name), "login", "--status")
			if want := (ran{code: 2, stderr: "duq: DUQ_ENGINE: the engine keeps no sign-in\n"}); r != want {
				t.Errorf("duq login --status of %s left %+v; want %+v", name, r, want)
			}
			r = runCore(t, "rev", runtimeEnvironment(t, name), "login", "--accepted")
			if r.code != 2 || !strings.HasPrefix(told(r), "DUQ_ENGINE_COMMAND: ") {
				t.Errorf("duq login --accepted of %s left %+v; want 2 and one line that begins with duq: DUQ_ENGINE_COMMAND: ", name, r)
			}
		})
	}
}

// Pipeline: The steps of a runtime's sign-in are shown before it runs.
// Each adapter that declares steps is signed in without a terminal and with a runtime that does not exist, so that its
// sign-in fails before it shows anything.
func TestTheStepsOfARuntimesSignInAreShownBeforeItRuns(t *testing.T) {
	t.Parallel()
	for _, name := range registry.Names() {
		adapter, err := registry.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if len(adapter.RuntimeSignInSteps) == 0 {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var want strings.Builder
			want.WriteString("The steps of this sign-in:\n")
			for n, step := range adapter.RuntimeSignInSteps {
				fmt.Fprintf(&want, "%d. %s\n", n+1, step)
			}
			want.WriteString("\n")
			r := runCore(t, "rev", runtimeEnvironment(t, name), "login")
			if r.code != 1 || r.stdout != want.String() {
				t.Errorf("duq login of %s left %+v; want 1 and the standard output %q", name, r, want.String())
			}
		})
	}
}

func TestPipelineTheSignInStartsWithoutTimeLimits(t *testing.T) {
	t.Parallel()
	env := runtimeEnvironment(t, runtimeEngine(t))
	r := runCore(t, "rev", env, "login")
	if r.code != 1 || !strings.Contains(told(r), "DUQ_ENGINE_COMMAND") {
		t.Errorf("duq login without sign-in time limits left %+v; want 1 and one line naming DUQ_ENGINE_COMMAND", r)
	}
}
