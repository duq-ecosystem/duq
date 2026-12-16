package e2e

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// installer is a duq-node install run with a PATH that holds no program, so that it cannot call systemctl.
type installer struct {
	envFile string
	unitDir string
	path    string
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
	path := filepath.Join(dir, "bin")
	if err := os.Mkdir(path, 0o750); err != nil {
		t.Fatal(err)
	}
	return installer{envFile: envFile, unitDir: unitDir, path: path}
}

// run runs duq-node with args.
func (in installer) run(t *testing.T, args ...string) (stderr string, code int) {
	t.Helper()
	_, stderr, code = run(t, binary(t, "duq-node"), []string{"PATH=" + in.path}, args...)
	return stderr, code
}

func (in installer) unitPath() string { return filepath.Join(in.unitDir, "duq-node.service") }

func (in installer) assertNothingDone(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(in.unitPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("unit file: %v, want it absent", err)
	}
}

func TestInstallWithARelativePath(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "install", "--env-file", ".env", "--unit-dir", in.unitDir)
	assertExit(t, code, stderr, 1, "duq-node: --env-file must be an absolute path: .env")
	in.assertNothingDone(t)
}

func TestInstallWithAMissingEnvironmentFile(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "install", "--env-file", "/nonexistent/.env", "--unit-dir", in.unitDir)
	assertExit(t, code, stderr, 1, "duq-node: --env-file is not a regular file: /nonexistent/.env")
	in.assertNothingDone(t)
}

func TestInstallWithoutTheFlag(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "install")
	assertExit(t, code, stderr, 1, "duq-node: --env-file is required")
}

func TestInstallWithAnUnknownFlag(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "install", "--bogus")
	assertExit(t, code, stderr, 1, "duq-node: flag provided but not defined: -bogus")
}

func TestInstallWithAnExtraArgument(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "install", "--env-file", in.envFile, "--unit-dir", in.unitDir, "extra")
	assertExit(t, code, stderr, 1, "duq-node: unexpected argument: extra")
	in.assertNothingDone(t)
}

func TestInstallIntoAMissingUnitDirectory(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "install", "--env-file", in.envFile, "--unit-dir", "/nonexistent-dir")
	assertOneLineError(t, code, stderr, "duq-node: ", "/nonexistent-dir")
}

func TestInstallWhenTheUnitCannotReplaceItsTarget(t *testing.T) {
	in := newInstaller(t)
	if err := os.MkdirAll(filepath.Join(in.unitPath(), "occupied"), 0o750); err != nil {
		t.Fatal(err)
	}
	stderr, code := in.run(t, "install", "--env-file", in.envFile, "--unit-dir", in.unitDir)
	assertOneLineError(t, code, stderr, "duq-node: ", "")
	entries, err := os.ReadDir(in.unitDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "duq-node.service" || !entries[0].IsDir() {
		t.Errorf("unit directory holds %v, want only the directory duq-node.service", entries)
	}
}
