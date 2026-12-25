package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc"
)

func TestUninstallFlagsAndUserUnit(t *testing.T) {
	t.Parallel()
	if code, stderr := runNode(t, "rev", nil, "uninstall", "--bogus"); code != 1 || !strings.Contains(stderr, "flag provided but not defined") {
		t.Fatalf("uninstall --bogus = (%d, %q)", code, stderr)
	}
	if code, stderr := runNode(t, "rev", nil, "uninstall", "extra"); code != 1 || !strings.Contains(stderr, "unexpected argument") {
		t.Fatalf("uninstall extra = (%d, %q)", code, stderr)
	}
	dir := t.TempDir()
	unitDir := filepath.Join(dir, "units")
	if err := os.MkdirAll(unitDir, 0o750); err != nil {
		t.Fatal(err)
	}
	unitFile := filepath.Join(unitDir, "duq-node.service")
	envFile := filepath.Join(dir, "node.env")
	if err := os.WriteFile(unitFile, []byte("[Unit]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envFile, []byte("DUQ_NODE_NAME=alpha\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stderr := runNode(t, "rev", nil, "uninstall", "--user", "--unit-dir", unitDir, "--env-file", envFile)
	if code != 0 {
		t.Fatalf("uninstall --user = (%d, %q)", code, stderr)
	}
	if _, err := os.Stat(unitFile); !os.IsNotExist(err) {
		t.Fatalf("expected unit file removed, stat err = %v", err)
	}
	if _, err := os.Stat(envFile); !os.IsNotExist(err) {
		t.Fatalf("expected env file removed, stat err = %v", err)
	}
}

func TestUpgradeFlagsAndEnvFile(t *testing.T) {
	t.Parallel()
	if code, stderr := runNode(t, "rev", nil, "upgrade", "--bogus"); code != 1 || !strings.Contains(stderr, "flag provided but not defined") {
		t.Fatalf("upgrade --bogus = (%d, %q)", code, stderr)
	}
	if code, stderr := runNode(t, "rev", nil, "upgrade", "extra"); code != 1 || !strings.Contains(stderr, "unexpected argument") {
		t.Fatalf("upgrade extra = (%d, %q)", code, stderr)
	}
	if code, stderr := runNode(t, "rev", nil, "upgrade", "--env-file", "/nonexistent/node.env"); code != 1 || !strings.Contains(stderr, "no such file") {
		t.Fatalf("upgrade missing env = (%d, %q)", code, stderr)
	}

	dir := t.TempDir()
	exe := filepath.Join(dir, "duq-node")
	if err := os.WriteFile(exe, []byte("OLD-ELF"), 0o700); err != nil { //nolint:gosec // test executable placeholder.
		t.Fatal(err)
	}
	envFile := filepath.Join(dir, "node.env")
	envText := "# comment\n\nDUQ_NODE_NAME=alpha\nDUQ_NODE_CORE_ADDR=\"passthrough:///buf\"\nDUQ_NODE_KEY=" + strings.Repeat("a1", 32) + "\n"
	if err := os.WriteFile(envFile, []byte(envText), 0o600); err != nil {
		t.Fatal(err)
	}

	open := outside{
		dial: func(string, string) (*grpc.ClientConn, error) {
			return nil, errors.New("dial stopped in unit test")
		},
		executable: func() (string, error) { return exe, nil },
	}
	code, stderr := runNodeWith(t, open, "rev-1", map[string]string{}, "upgrade", "--env-file", envFile)
	if code != 1 || !strings.Contains(stderr, "dial stopped in unit test") {
		t.Fatalf("upgrade = (%d, %q), want dial error", code, stderr)
	}
}
