package e2e

import (
	"context"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// credentials returns the secrets of the table credentials of the world's database, by engine.
func (w *world) credentials() map[string]string {
	w.t.Helper()
	conn, err := pgx.Connect(w.t.Context(), envValue(w.t, w.coreEnv, "DUQ_POSTGRES_DSN"))
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(context.Background()); err != nil {
			w.t.Error(err)
		}
	}()
	rows, err := conn.Query(w.t.Context(), `SELECT engine, secret FROM credentials`)
	if err != nil {
		w.t.Fatal(err)
	}
	secrets := map[string]string{}
	var engine, secret string
	if _, err := pgx.ForEachRow(rows, []any{&engine, &secret}, func() error {
		secrets[engine] = secret
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
	return secrets
}

// engineFiles returns the names of the entries of the world's engine directory.
func (w *world) engineFiles() []string {
	w.t.Helper()
	entries, err := os.ReadDir(envValue(w.t, w.coreEnv, "DUQ_ENGINE_DIR"))
	if err != nil {
		w.t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestSigninSurvivesANewEngineDirectory(t *testing.T) {
	w, _ := newNativeWorld(t)
	if stdout, code := w.login(acceptedKey + "\n"); code != 0 {
		t.Fatalf("duq login exited with %d:\n%s", code, stdout)
	}
	dir := envValue(t, w.coreEnv, "DUQ_ENGINE_DIR")
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if code := w.loginStatus(); code != 0 {
		t.Errorf("duq login --status exited with %d, want 0", code)
	}
}

func TestLoginWithoutADatabaseFails(t *testing.T) {
	w, _ := newNativeWorld(t)
	address := "postgres://duq:duq@" + net.JoinHostPort("127.0.0.1", closedPort(t)) + "/duq?sslmode=disable"
	w.coreEnv = withEnv(w.coreEnv, "DUQ_POSTGRES_DSN", ptr(address))
	p := startWithInput(t, binary(t, "duq"), w.coreEnv, strings.NewReader(acceptedKey+"\n"), "login")
	if _, code := p.exit(); code == 0 {
		t.Fatal("duq login exited with 0")
	}
	if stderr := p.stderr.String(); !strings.Contains(stderr, "DUQ_POSTGRES_DSN") {
		t.Errorf("stderr %q does not name DUQ_POSTGRES_DSN", stderr)
	}
}

// assertNoEngineFile checks that the world's engine directory holds no file.
func (w *world) assertNoEngineFile() {
	w.t.Helper()
	if names := w.engineFiles(); len(names) > 0 {
		w.t.Errorf("the engine's directory holds %q", names)
	}
}
