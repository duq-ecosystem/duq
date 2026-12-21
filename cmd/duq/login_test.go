package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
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
	cfg := RuntimeConfig{Engine: "chosen", EngineDir: t.TempDir()}
	store := secretstest.New()
	opened := 0
	open := func() (secrets.Store, error) {
		opened++
		return store, nil
	}
	none, err := cfg.credentials(engine.Adapter{}, open)
	if err != nil || none != nil || opened != 0 {
		t.Fatalf("without credentials the place is %v, %v, the store opened %d times; want nowhere and no store", none, err, opened)
	}
	inFile, err := cfg.credentials(engine.Adapter{Credentials: true, Runtime: true}, open)
	if err != nil || opened != 0 {
		t.Fatalf("with a runtime the place errs with %v, the store opened %d times; want no store", err, opened)
	}
	if err := inFile.Save(t.Context(), "file secret"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(cfg.EngineDir, "credential")); got != "file secret" {
		t.Errorf("the file of the engine's directory holds %q, want %q", got, "file secret")
	}
	inStore, err := cfg.credentials(engine.Adapter{Credentials: true}, open)
	if err != nil || opened != 1 {
		t.Fatalf("without a runtime the place errs with %v, the store opened %d times; want the store once", err, opened)
	}
	if err := inStore.Save(t.Context(), "store secret"); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(t.Context(), "engine/chosen"); err != nil || got != "store secret" {
		t.Errorf("the store holds %q, %v under engine/chosen; want %q", got, err, "store secret")
	}
}
