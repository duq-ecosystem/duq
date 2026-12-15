package e2e

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// installer is a duq-node install run against the fake systemctl.
type installer struct {
	envFile string
	unitDir string
	log     string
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
	return installer{envFile: envFile, unitDir: unitDir, log: filepath.Join(dir, "systemctl.log")}
}

// run runs duq-node with args, with a fake systemctl that exits with systemctlExit.
func (in installer) run(t *testing.T, systemctlExit string, args ...string) (stderr string, code int) {
	t.Helper()
	env := []string{
		"PATH=" + filepath.Dir(binary(t, "fakesystemctl")),
		"FAKE_SYSTEMCTL_LOG=" + in.log,
		"FAKE_SYSTEMCTL_EXIT=" + systemctlExit,
	}
	_, stderr, code = run(t, binary(t, "duq-node"), env, args...)
	return stderr, code
}

// systemctlCalls returns the argument lines the fake systemctl logged.
func (in installer) systemctlCalls(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(in.log)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func (in installer) unitPath() string { return filepath.Join(in.unitDir, "duq-node.service") }

func (in installer) assertNothingDone(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(in.unitPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("unit file: %v, want it absent", err)
	}
	if calls := in.systemctlCalls(t); calls != nil {
		t.Errorf("systemctl was called: %q", calls)
	}
}

func TestNodeInstallsItsService(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "0", "install", "--env-file", in.envFile, "--unit-dir", in.unitDir)
	if code != 0 {
		t.Fatalf("exit code %d, want 0; stderr: %s", code, stderr)
	}
	info, err := os.Stat(in.unitPath())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("unit mode %v, want 0644", info.Mode().Perm())
	}
	data, err := os.ReadFile(in.unitPath())
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	for _, want := range []string{
		"ExecStart=" + binary(t, "duq-node"),
		"EnvironmentFile=" + in.envFile,
		"User=root",
		"Type=notify",
		"NotifyAccess=main",
		"TimeoutStartSec=infinity",
		"Restart=always",
		"WantedBy=multi-user.target",
	} {
		found := false
		for _, line := range lines {
			found = found || line == want
		}
		if !found {
			t.Errorf("unit has no line %q:\n%s", want, data)
		}
	}
	want := []string{"daemon-reload", "enable duq-node", "restart duq-node"}
	if calls := in.systemctlCalls(t); !reflect.DeepEqual(calls, want) {
		t.Errorf("systemctl calls %q, want %q", calls, want)
	}
}

func TestInstallWithARelativePath(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "0", "install", "--env-file", ".env", "--unit-dir", in.unitDir)
	assertExit(t, code, stderr, 1, "duq-node: --env-file must be an absolute path: .env")
	in.assertNothingDone(t)
}

func TestInstallWithAMissingEnvironmentFile(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "0", "install", "--env-file", "/nonexistent/.env", "--unit-dir", in.unitDir)
	assertExit(t, code, stderr, 1, "duq-node: --env-file is not a regular file: /nonexistent/.env")
	in.assertNothingDone(t)
}

func TestInstallWithoutTheFlag(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "0", "install")
	assertExit(t, code, stderr, 1, "duq-node: --env-file is required")
}

func TestInstallWithAnUnknownFlag(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "0", "install", "--bogus")
	assertExit(t, code, stderr, 1, "duq-node: flag provided but not defined: -bogus")
}

func TestInstallWithAnExtraArgument(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "0", "install", "--env-file", in.envFile, "--unit-dir", in.unitDir, "extra")
	assertExit(t, code, stderr, 1, "duq-node: unexpected argument: extra")
	in.assertNothingDone(t)
}

func TestInstallIntoAMissingUnitDirectory(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "0", "install", "--env-file", in.envFile, "--unit-dir", "/nonexistent-dir")
	assertOneLineError(t, code, stderr, "duq-node: ", "/nonexistent-dir")
	if calls := in.systemctlCalls(t); calls != nil {
		t.Errorf("systemctl was called: %q", calls)
	}
}

func TestInstallWhenTheUnitCannotReplaceItsTarget(t *testing.T) {
	in := newInstaller(t)
	if err := os.MkdirAll(filepath.Join(in.unitPath(), "occupied"), 0o750); err != nil {
		t.Fatal(err)
	}
	stderr, code := in.run(t, "0", "install", "--env-file", in.envFile, "--unit-dir", in.unitDir)
	assertOneLineError(t, code, stderr, "duq-node: ", "")
	if calls := in.systemctlCalls(t); calls != nil {
		t.Errorf("systemctl was called: %q", calls)
	}
	entries, err := os.ReadDir(in.unitDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "duq-node.service" || !entries[0].IsDir() {
		t.Errorf("unit directory holds %v, want only the directory duq-node.service", entries)
	}
}

func TestInstallWhenSystemctlFails(t *testing.T) {
	in := newInstaller(t)
	stderr, code := in.run(t, "1", "install", "--env-file", in.envFile, "--unit-dir", in.unitDir)
	assertExit(t, code, stderr, 1, "systemctl failed\nduq-node: systemctl daemon-reload: exit status 1")
	if calls := in.systemctlCalls(t); len(calls) != 1 {
		t.Errorf("systemctl calls %q, want exactly one", calls)
	}
	if _, err := os.Stat(in.unitPath()); err != nil {
		t.Errorf("written unit is not in place: %v", err)
	}
}
