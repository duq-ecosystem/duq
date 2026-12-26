package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/node/host"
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

func TestInstallUsesOutsideHooks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	exe := filepath.Join(dir, "duq-node")
	if err := os.WriteFile(exe, []byte("ELF"), 0o700); err != nil { //nolint:gosec // test executable placeholder.
		t.Fatal(err)
	}
	envFile := filepath.Join(dir, "node.env")
	if err := os.WriteFile(envFile, []byte("DUQ_NODE_NAME=alpha\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var sysCalled, userCalled bool
	open := closedOutside(t)
	open.executable = func() (string, error) { return exe, nil }
	open.installUnit = func(_ context.Context, _, _, _ string, _ io.Writer) error {
		sysCalled = true
		return nil
	}
	open.installUserUnit = func(_ context.Context, _, _, _ string, _ io.Writer) error {
		userCalled = true
		return nil
	}
	if code, stderr := runNodeWith(t, open, "rev", nil, "install", "--env-file", envFile); code != 0 || !sysCalled {
		t.Fatalf("install system = (%d, %q, sys=%v)", code, stderr, sysCalled)
	}
	if code, stderr := runNodeWith(t, open, "rev", nil, "install", "--user", "--env-file", envFile); code != 0 || !userCalled {
		t.Fatalf("install user = (%d, %q, user=%v)", code, stderr, userCalled)
	}
}

func TestEnvFileFlagsSuperviseAndRealHudKey(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	exe := filepath.Join(dir, "duq-node")
	if err := os.WriteFile(exe, []byte("bin"), 0o600); err != nil {
		t.Fatal(err)
	}
	envFile := filepath.Join(dir, "pc.env")
	rawKey := strings.Repeat("ab", 32)
	content := "\ufeffDUQ_NODE_NAME=pc\nDUQ_NODE_CORE_ADDR=127.0.0.1:9090\nDUQ_NODE_KEY=" + rawKey + "\nDUQ_CLIENT_ORIGIN=https://duq.example\n"
	if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	var supervisedExe, supervisedEnv string
	open := outside{
		executable: func() (string, error) { return exe, nil },
		supervise: func(_ context.Context, e, f string) error {
			supervisedExe, supervisedEnv = e, f
			return nil
		},
	}
	if code, stderr := runNodeWith(t, open, "rev-1", map[string]string{}, "--supervise"); code != 1 || !strings.Contains(stderr, "--env-file is required") {
		t.Fatalf("--supervise without env-file = (%d, %q)", code, stderr)
	}
	if code, stderr := runNodeWith(t, open, "rev-1", map[string]string{}, "--bogus"); code != 1 || !strings.Contains(stderr, "flag provided but not defined") {
		t.Fatalf("--bogus = (%d, %q)", code, stderr)
	}
	if code, stderr := runNodeWith(t, open, "rev-1", map[string]string{}, "--supervise", "extra"); code != 1 || !strings.Contains(stderr, "unexpected argument") {
		t.Fatalf("--supervise extra = (%d, %q)", code, stderr)
	}
	if code, stderr := runNodeWith(t, outside{executable: func() (string, error) { return exe, nil }}, "rev-1", map[string]string{}, "--supervise", "--env-file", envFile); code != 1 || !strings.Contains(stderr, "supervise is not configured") {
		t.Fatalf("--supervise nil = (%d, %q)", code, stderr)
	}
	if code, stderr := runNodeWith(t, open, "rev-1", map[string]string{}, "--env-file", filepath.Join(dir, "missing.env")); code != 1 {
		t.Fatalf("--env-file missing = (%d, %q)", code, stderr)
	}
	if code, stderr := runNodeWith(t, open, "rev-1", map[string]string{}, "--supervise", "--env-file", envFile); code != 0 || supervisedExe != exe || supervisedEnv != envFile {
		t.Fatalf("--supervise = (%d, %q, %q, %q)", code, stderr, supervisedExe, supervisedEnv)
	}

	var gotHudKey string
	openNode := outside{
		executable: func() (string, error) { return exe, nil },
		startHud: func(_ context.Context, cfg host.HudConfig) (*host.HudServer, string, error) {
			gotHudKey = cfg.NodeKey
			return nil, "", errors.New("stop hud")
		},
		dial: func(string, string) (*grpc.ClientConn, error) {
			return nil, errors.New("dial stopped")
		},
	}
	code, stderr := runNodeWith(t, openNode, "rev-1", map[string]string{}, "--env-file", envFile)
	if code != 1 || !strings.Contains(stderr, "dial stopped") {
		t.Fatalf("--env-file run = (%d, %q)", code, stderr)
	}
	if gotHudKey != rawKey {
		t.Fatalf("HudConfig.NodeKey = %q, want real key %q", gotHudKey, rawKey)
	}
}
