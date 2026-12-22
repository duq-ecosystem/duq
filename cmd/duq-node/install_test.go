package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// installer is a directory with an environment file and an empty directory of units for duq-node install.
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

// units returns the names of the entries of the directory of units.
func (in installer) units(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(in.unitDir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestInstallRefusesARelativePath(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	code, stderr := runNode(t, "rev", nil, "install", "--env-file", ".env", "--unit-dir", in.unitDir)
	if code != 1 || stderr != "duq-node: --env-file must be an absolute path: .env\n" || len(in.units(t)) != 0 {
		t.Errorf("duq-node install --env-file .env = %d, stderr %q, units %v; want 1, the relative path and no unit",
			code, stderr, in.units(t))
	}
}

func TestInstallRefusesAMissingEnvironmentFile(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	code, stderr := runNode(t, "rev", nil, "install", "--env-file", "/nonexistent/.env", "--unit-dir", in.unitDir)
	if code != 1 || stderr != "duq-node: stat /nonexistent/.env: no such file or directory\n" || len(in.units(t)) != 0 {
		t.Errorf("duq-node install --env-file /nonexistent/.env = %d, stderr %q, units %v; want 1, the missing file and no unit",
			code, stderr, in.units(t))
	}
}

// Pipeline: Install with an environment file that is a directory.
func TestInstallRefusesAnEnvironmentFileThatIsADirectory(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	dir := t.TempDir()
	code, stderr := runNode(t, "rev", nil, "install", "--env-file", dir, "--unit-dir", in.unitDir)
	if want := "duq-node: --env-file is not a regular file: " + dir + "\n"; code != 1 || stderr != want || len(in.units(t)) != 0 {
		t.Errorf("duq-node install --env-file %s = %d, stderr %q, units %v; want 1, %q and no unit", dir, code, stderr, in.units(t), want)
	}
}

func TestInstallRefusesToRunWithoutTheFlag(t *testing.T) {
	t.Parallel()
	if code, stderr := runNode(t, "rev", nil, "install"); code != 1 || stderr != "duq-node: --env-file is required\n" {
		t.Errorf("duq-node install = %d, stderr %q; want 1 and the missing flag", code, stderr)
	}
}

func TestInstallRefusesAnUnknownFlag(t *testing.T) {
	t.Parallel()
	if code, stderr := runNode(t, "rev", nil, "install", "--bogus"); code != 1 ||
		stderr != "duq-node: flag provided but not defined: -bogus\n" {
		t.Errorf("duq-node install --bogus = %d, stderr %q; want 1 and the unknown flag", code, stderr)
	}
}

func TestInstallRefusesAnExtraArgument(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	code, stderr := runNode(t, "rev", nil, "install", "--env-file", in.envFile, "--unit-dir", in.unitDir, "extra")
	if code != 1 || stderr != "duq-node: unexpected argument: extra\n" || len(in.units(t)) != 0 {
		t.Errorf("duq-node install ... extra = %d, stderr %q, units %v; want 1, the extra argument and no unit",
			code, stderr, in.units(t))
	}
}

func TestInstallIntoAMissingUnitDirectoryFailsNamingIt(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	missing := filepath.Join(t.TempDir(), "missing")
	code, stderr := runNode(t, "rev", nil, "install", "--env-file", in.envFile, "--unit-dir", missing)
	if code != 1 || !strings.HasPrefix(stderr, "duq-node: ") || strings.Count(stderr, "\n") != 1 ||
		!strings.Contains(stderr, missing) {
		t.Errorf("duq-node install --unit-dir %s = %d, stderr %q; want 1 and one line that names it", missing, code, stderr)
	}
}

func TestInstallWhenTheUnitCannotReplaceItsTargetLeavesTheTarget(t *testing.T) {
	t.Parallel()
	in := newInstaller(t)
	target := filepath.Join(in.unitDir, "duq-node.service")
	if err := os.MkdirAll(filepath.Join(target, "occupied"), 0o750); err != nil {
		t.Fatal(err)
	}
	code, stderr := runNode(t, "rev", nil, "install", "--env-file", in.envFile, "--unit-dir", in.unitDir)
	if code != 1 || !strings.HasPrefix(stderr, "duq-node: ") || !strings.Contains(stderr, target+": ") || strings.Count(stderr, "\n") != 1 {
		t.Errorf("duq-node install = %d, stderr %q; want 1 and one line of the failed write of %s", code, stderr, target)
	}
	if info, err := os.Stat(target); err != nil || !info.IsDir() || len(in.units(t)) != 1 {
		t.Errorf("after duq-node install the unit directory holds %v (Stat: %v); want only the directory duq-node.service",
			in.units(t), err)
	}
}
