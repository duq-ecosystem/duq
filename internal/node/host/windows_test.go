package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// Pipeline: Windows invite script, Task Scheduler XML, supervisor loop, and .old replacement work across platforms
func TestPipelineWindowsLifecycleHelpers(t *testing.T) {
	t.Parallel()
	xmlBytes := WindowsTaskXML(`C:\Users\danny\AppData\Local\Duq\bin\duq-node.exe`, `C:\Users\danny\AppData\Roaming\Duq\pc & 1.env`)
	xmlStr := string(xmlBytes)
	for _, want := range []string{
		`<LogonTrigger>`,
		`<LogonType>InteractiveToken</LogonType>`,
		`<RunLevel>LeastPrivilege</RunLevel>`,
		`<Command>C:\Users\danny\AppData\Local\Duq\bin\duq-node.exe</Command>`,
		`<Arguments>--supervise --env-file "C:\Users\danny\AppData\Roaming\Duq\pc &amp; 1.env"</Arguments>`,
	} {
		if !strings.Contains(xmlStr, want) {
			t.Fatalf("WindowsTaskXML missing %q:\n%s", want, xmlStr)
		}
	}

	dir := t.TempDir()
	envFile := filepath.Join(dir, "pc.env")
	if err := os.WriteFile(envFile, []byte("DUQ_NODE_NAME=pc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var calls [][]string
	runner := func(_ context.Context, name string, args ...string) error {
		calls = append(calls, append([]string{name}, args...))
		if len(args) > 0 && args[0] == "/End" {
			return errors.New("not running")
		}
		return nil
	}
	if err := InstallWindowsTask(t.Context(), envFile, `C:\bin\duq-node.exe`, runner); err != nil {
		t.Fatalf("InstallWindowsTask() error = %v", err)
	}
	if len(calls) != 3 || calls[0][1] != "/End" || calls[1][1] != "/Create" || calls[2][1] != "/Run" {
		t.Fatalf("schtasks calls = %v, want /End, /Create, /Run", calls)
	}

	// Replace existing binary via .old and clean it up.
	exe := filepath.Join(dir, "duq-node.exe")
	if err := os.WriteFile(exe, []byte("v1"), 0o755); err != nil { //nolint:gosec // test executable in t.TempDir.
		t.Fatal(err)
	}
	if err := ReplaceExecutable(exe)([]byte("v2")); err != nil {
		t.Fatalf("ReplaceExecutable() error = %v", err)
	}
	got, err := os.ReadFile(exe) //nolint:gosec // test file in t.TempDir.
	if err != nil || string(got) != "v2" {
		t.Fatalf("replaced binary = (%q, %v), want v2", got, err)
	}
	if err := os.WriteFile(exe+".old", []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	CleanOldExecutable(exe)
	if _, err := os.Stat(exe + ".old"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected .old to be removed, stat err = %v", err)
	}

	// Uninstall removes task and env file.
	calls = nil
	if err := UninstallWindowsTask(t.Context(), envFile, runner); err != nil {
		t.Fatalf("UninstallWindowsTask() error = %v", err)
	}
	if len(calls) != 2 || calls[0][1] != "/End" || calls[1][1] != "/Delete" {
		t.Fatalf("uninstall schtasks calls = %v, want /End, /Delete", calls)
	}
	if _, err := os.Stat(envFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected envFile removed, stat err = %v", err)
	}
}

func TestWindowsTaskValidationAndPaths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		path string
		want bool
	}{
		{path: `C:\Users\danny\pc.env`, want: true},
		{path: `d:/duq/pc.env`, want: true},
		{path: `\\server\share\pc.env`, want: true},
		{path: `/tmp/pc.env`, want: true},
		{path: `relative/pc.env`, want: false},
	} {
		if got := IsAbsAnyOS(tc.path); got != tc.want {
			t.Errorf("IsAbsAnyOS(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}

	noop := func(context.Context, string, ...string) error { return nil }
	if err := InstallWindowsTask(t.Context(), "", "exe", noop); err == nil {
		t.Fatal("expected error for empty envFile")
	}
	if err := InstallWindowsTask(t.Context(), "rel.env", "exe", noop); err == nil {
		t.Fatal("expected error for relative envFile")
	}
	if err := InstallWindowsTask(t.Context(), t.TempDir(), "exe", noop); err == nil {
		t.Fatal("expected error for directory envFile")
	}
	createErr := func(_ context.Context, _ string, args ...string) error {
		if slices.Contains(args, "/Create") {
			return errors.New("access denied")
		}
		return nil
	}
	envFile := filepath.Join(t.TempDir(), "pc.env")
	if err := os.WriteFile(envFile, []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := InstallWindowsTask(t.Context(), envFile, "exe", createErr); err == nil || !strings.Contains(err.Error(), "access denied") {
		t.Fatalf("InstallWindowsTask create error = %v, want access denied", err)
	}
}

func TestSuperviseLoopAndUnixStub(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		runs := 0
		SuperviseLoop(ctx, 250*time.Millisecond, 2*time.Second, func(context.Context) error {
			runs++
			switch runs {
			case 1:
				return nil
			case 2:
				return errors.New("boom")
			default:
				cancel()
				return nil
			}
		})
		if runs != 3 {
			t.Fatalf("runs = %d, want 3", runs)
		}
	})
	if err := Supervise(t.Context(), "duq-node", "pc.env"); err == nil {
		t.Fatal("expected Supervise on non-Windows to return error")
	}
	AttachParentConsole()

	// Exercise unit_unix validation and ReplaceExecutable error paths.
	if err := InstallUnit(t.Context(), "", t.TempDir(), "duq-node", os.Stderr); err == nil {
		t.Fatal("expected InstallUnit error for empty envFile")
	}
	if err := InstallUserUnit(t.Context(), "", filepath.Join(t.TempDir(), "u"), "duq-node", os.Stderr); err == nil {
		t.Fatal("expected InstallUserUnit error for empty envFile")
	}
	badParent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(badParent, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceExecutable(filepath.Join(badParent, "duq-node"))([]byte("v2")); err == nil {
		t.Fatal("expected ReplaceExecutable error on non-directory parent")
	}
	lockedExe := filepath.Join(t.TempDir(), "locked-exe")
	if err := os.WriteFile(lockedExe, []byte("v1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(lockedExe+".old", "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceExecutable(lockedExe)([]byte("v2")); err == nil {
		t.Fatal("expected ReplaceExecutable error when .old is non-empty directory")
	}
}
