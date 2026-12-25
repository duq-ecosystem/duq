package host

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadinessEmptySocket(t *testing.T) {
	t.Parallel()
	if err := Readiness("").Ready(t.Context()); err != nil {
		t.Fatalf("Ready(\"\") = %v, want nil", err)
	}
}

func TestInstallUnitWritesEscapedUnitAndValidatesEnvFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	envFile := filepath.Join(dir, "nest.env")
	if err := os.WriteFile(envFile, []byte("DUQ_NEST_ADDR=127.0.0.1:9095\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unitDir := filepath.Join(dir, "units")
	if err := os.MkdirAll(unitDir, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := InstallUnit(t.Context(), "", unitDir, "/opt/duq/duq", io.Discard); err == nil {
		t.Fatal("expected error for empty --env-file")
	}
	if err := InstallUnit(t.Context(), "rel.env", unitDir, "/opt/duq/duq", io.Discard); err == nil {
		t.Fatal("expected error for relative --env-file")
	}
	if err := InstallUnit(t.Context(), unitDir, unitDir, "/opt/duq/duq", io.Discard); err == nil {
		t.Fatal("expected error for directory --env-file")
	}
	if err := InstallUnit(t.Context(), envFile, unitDir, "/opt/my duq %h/duq", io.Discard); err != nil {
		t.Fatalf("InstallUnit() error = %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(unitDir, "duq-nest.service")) //nolint:gosec // test reads temp unit file.
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, `ExecStart="/opt/my duq %%h/duq" nest`) {
		t.Fatalf("unexpected ExecStart in:\n%s", text)
	}
}

func TestReadinessMissingSocket(t *testing.T) {
	t.Parallel()
	if err := Readiness(filepath.Join(t.TempDir(), "missing.sock")).Ready(t.Context()); err == nil {
		t.Fatal("expected error for missing notify socket")
	}
}

func TestInstallationSwitch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	script := filepath.Join(dir, "duq")
	body := "#!/bin/sh\nif [ \"$1\" = \"switch\" ] && [ \"$2\" = \"claude\" ]; then exit 0; fi\necho 'switch boom' >&2\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil { //nolint:gosec // test executable script
		t.Fatal(err)
	}
	inst := Installation(dir)
	if err := inst.Switch(t.Context(), "claude"); err != nil {
		t.Fatalf("Switch(claude) = %v, want nil", err)
	}
	if err := inst.Switch(t.Context(), "bad"); err == nil || !strings.Contains(err.Error(), "switch boom") {
		t.Fatalf("Switch(bad) = %v, want switch boom", err)
	}
}
