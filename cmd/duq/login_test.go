package main

import (
	"os"
	"path/filepath"
	"testing"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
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
			if r.code != 1 || r.stderr != "" {
				t.Errorf("exit code %d, stderr %q; want 1 and nothing", r.code, r.stderr)
			}
		})
	}
}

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
			if r.code != 1 || r.stderr != "" {
				t.Errorf("exit code %d, stderr %q; want 1 and nothing", r.code, r.stderr)
			}
		})
	}
}

// TestTheSignInOfAnEngineHasOnePlace asks the place of an engine's sign-in for an adapter without credentials, with a
// runtime, and without one: nowhere, the file of the engine's directory, and the store of secrets.
func TestTheSignInOfAnEngineHasOnePlace(t *testing.T) {
	t.Parallel()
	if got := credentials(engineadapter.Adapter{}); got != keptNowhere {
		t.Errorf("without credentials the place is %d, want nowhere", got)
	}
	if got := credentials(engineadapter.Adapter{Credentials: true, Runtime: true}); got != keptInFile {
		t.Errorf("with a runtime the place is %d, want the file of the engine's directory", got)
	}
	if got := credentials(engineadapter.Adapter{Credentials: true}); got != keptInStore {
		t.Errorf("without a runtime the place is %d, want the store of secrets", got)
	}
}
