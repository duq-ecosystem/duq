package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// installer is a directory with an environment file and a directory of units for duq-node install.
type installer struct {
	envFile string
	unitDir string
}

func newInstaller(t *testing.T) installer {
	t.Helper()
	dir := t.TempDir()
	envFile := filepath.Join(dir, "env")
	if err := os.WriteFile(envFile, []byte("DUQ_NODE_NAME=alpha\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unitDir := filepath.Join(dir, "units")
	if err := os.Mkdir(unitDir, 0o750); err != nil {
		t.Fatal(err)
	}
	return installer{envFile: envFile, unitDir: unitDir}
}

func (in installer) unitPath() string { return filepath.Join(in.unitDir, "duq-node.service") }

func (in installer) assertNothingDone(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(in.unitPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("unit file: %v, want it absent", err)
	}
}

func TestInstallWithARelativePath(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	r := runNode(t, "rev", nil, "install", "--env-file", ".env", "--unit-dir", in.unitDir)
	assertExit(t, r, "duq-node: --env-file must be an absolute path: .env")
	in.assertNothingDone(t)
}

func TestInstallWithAMissingEnvironmentFile(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	r := runNode(t, "rev", nil, "install", "--env-file", "/nonexistent/.env", "--unit-dir", in.unitDir)
	assertExit(t, r, "duq-node: --env-file is not a regular file: /nonexistent/.env")
	in.assertNothingDone(t)
}

func TestInstallWithoutTheFlag(t *testing.T) {
	t.Parallel()
	assertExit(t, runNode(t, "rev", nil, "install"), "duq-node: --env-file is required")
}

func TestInstallWithAnUnknownFlag(t *testing.T) {
	t.Parallel()
	assertExit(t, runNode(t, "rev", nil, "install", "--bogus"), "duq-node: flag provided but not defined: -bogus")
}

func TestInstallWithAnExtraArgument(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	r := runNode(t, "rev", nil, "install", "--env-file", in.envFile, "--unit-dir", in.unitDir, "extra")
	assertExit(t, r, "duq-node: unexpected argument: extra")
	in.assertNothingDone(t)
}

// assertOneLineError checks an exit with code 1 and one standard error line that starts with "duq-node: " and
// contains want.
func assertOneLineError(t *testing.T, r ran, want string) {
	t.Helper()
	if r.code != 1 || !strings.HasPrefix(r.stderr, "duq-node: ") || strings.Count(r.stderr, "\n") != 1 ||
		!strings.HasSuffix(r.stderr, "\n") || !strings.Contains(r.stderr, want) {
		t.Errorf("exit code %d and stderr %q, want 1 and one line starting with %q that contains %q", r.code, r.stderr, "duq-node: ", want)
	}
}

func TestInstallIntoAMissingUnitDirectory(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	missing := filepath.Join(t.TempDir(), "missing")
	assertOneLineError(t, runNode(t, "rev", nil, "install", "--env-file", in.envFile, "--unit-dir", missing), missing)
}

func TestInstallWhenTheUnitCannotReplaceItsTarget(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	if err := os.MkdirAll(filepath.Join(in.unitPath(), "occupied"), 0o750); err != nil {
		t.Fatal(err)
	}
	assertOneLineError(t, runNode(t, "rev", nil, "install", "--env-file", in.envFile, "--unit-dir", in.unitDir), in.unitPath()+": ")
	entries, err := os.ReadDir(in.unitDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "duq-node.service" || !entries[0].IsDir() {
		t.Errorf("unit directory holds %v, want only the directory duq-node.service", entries)
	}
}
