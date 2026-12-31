package host

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Pipeline: Node lists directory entries recursively and non-recursively with limit
func TestPipelineNodeListsDirectoryEntriesRecursivelyAndNonRecursivelyWithLimit(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	f1 := filepath.Join(dir, "a.txt")
	f2 := filepath.Join(dir, "b.txt")
	f3 := filepath.Join(sub, "c.txt")
	for _, p := range []string{f1, f2, f3} {
		if err := os.WriteFile(p, []byte("hello"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var actions LocalActions

	// Non-recursive listing returns immediate children only.
	flat, err := actions.ListDir(dir, false, 0)
	if err != nil {
		t.Fatalf("ListDir(flat) error = %v", err)
	}
	if flat.RootPath != dir || flat.Truncated || len(flat.Entries) != 3 {
		t.Fatalf("ListDir(flat) = root=%q truncated=%v len=%d, want 3 entries", flat.RootPath, flat.Truncated, len(flat.Entries))
	}

	// Non-recursive listing respects maxEntries and sets truncated.
	capped, err := actions.ListDir(dir, false, 2)
	if err != nil {
		t.Fatalf("ListDir(capped) error = %v", err)
	}
	if !capped.Truncated || len(capped.Entries) != 2 {
		t.Fatalf("ListDir(capped) = truncated=%v len=%d, want truncated=true len=2", capped.Truncated, len(capped.Entries))
	}

	// Recursive listing includes nested file.
	rec, err := actions.ListDir(dir, true, 0)
	if err != nil {
		t.Fatalf("ListDir(recursive) error = %v", err)
	}
	if rec.Truncated || len(rec.Entries) != 4 {
		t.Fatalf("ListDir(recursive) = truncated=%v len=%d, want 4 entries", rec.Truncated, len(rec.Entries))
	}
	foundNested := false
	for _, e := range rec.Entries {
		if e.Path == f3 && e.Name == "c.txt" && !e.IsDir && e.Size == 5 && e.ModTimeUnix > 0 {
			foundNested = true
		}
	}
	if !foundNested {
		t.Fatalf("ListDir(recursive) missing nested entry %q in %+v", f3, rec.Entries)
	}

	// Recursive listing caps at maxEntries.
	recCapped, err := actions.ListDir(dir, true, 2)
	if err != nil {
		t.Fatalf("ListDir(recursive capped) error = %v", err)
	}
	if !recCapped.Truncated || len(recCapped.Entries) != 2 {
		t.Fatalf("ListDir(recursive capped) = truncated=%v len=%d, want truncated=true len=2", recCapped.Truncated, len(recCapped.Entries))
	}

	// Empty path resolves to the user's home directory.
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("os.UserHomeDir() error = %v", err)
	}
	homeRes, err := actions.ListDir("", false, 5)
	if err != nil {
		t.Fatalf("ListDir(empty) error = %v", err)
	}
	if homeRes.RootPath != home {
		t.Fatalf("ListDir(empty) root = %q, want %q", homeRes.RootPath, home)
	}

	// Error paths: regular file and missing path.
	if _, err := actions.ListDir(f1, false, 10); err == nil {
		t.Fatal("ListDir(file) expected error")
	}
	if _, err := actions.ListDir(filepath.Join(dir, "missing"), false, 10); err == nil {
		t.Fatal("ListDir(missing) expected error")
	}
	if _, err := actions.ListDir(filepath.Join(dir, "missing"), true, 10); err == nil {
		t.Fatal("ListDir(missing recursive) expected error")
	}

	// Limit clamping.
	if got := clampMaxEntries(0); got != DefaultMaxDirEntries {
		t.Fatalf("clampMaxEntries(0) = %d, want %d", got, DefaultMaxDirEntries)
	}
	if got := clampMaxEntries(MaxDirEntriesLimit + 100); got != MaxDirEntriesLimit {
		t.Fatalf("clampMaxEntries(over) = %d, want %d", got, MaxDirEntriesLimit)
	}
}

// Pipeline: Node executes command with timeout and bounded output
func TestPipelineNodeExecutesCommandWithTimeoutAndBoundedOutput(t *testing.T) {
	t.Parallel()

	var actions LocalActions
	dir := t.TempDir()

	// Normal command with workdir, stdout, and stderr.
	res, err := actions.ExecCommand(t.Context(), "pwd; echo err-line >&2", dir, 10)
	if err != nil {
		t.Fatalf("ExecCommand() error = %v", err)
	}
	if res.ExitCode != 0 || res.Truncated || !strings.Contains(res.Stdout, dir) || !strings.Contains(res.Stderr, "err-line") {
		t.Fatalf("ExecCommand() = %+v", res)
	}

	// Detached background child holding inherited stdio open beyond WaitDelay succeeds cleanly when shell exits 0.
	detached, err := actions.ExecCommand(t.Context(), "echo spawned-ok; sleep 1 &", dir, 5)
	if err != nil {
		t.Fatalf("ExecCommand(detached child) error = %v; want nil on clean shell exit", err)
	}
	if detached.ExitCode != 0 || !strings.Contains(detached.Stdout, "spawned-ok") {
		t.Fatalf("ExecCommand(detached child) = %+v; want ExitCode=0 and spawned-ok", detached)
	}

	// Non-zero exit code is returned without transport error.
	nonzero, err := actions.ExecCommand(t.Context(), "echo fail >&2; exit 7", "", 10)
	if err != nil {
		t.Fatalf("ExecCommand(exit 7) error = %v", err)
	}
	if nonzero.ExitCode != 7 || !strings.Contains(nonzero.Stderr, "fail") {
		t.Fatalf("ExecCommand(exit 7) = %+v", nonzero)
	}

	// Output exceeding 64 KiB cap sets truncated=true and bounds stream length.
	big, err := actions.ExecCommand(t.Context(), "yes 0123456789abcdef | head -n 5000", "", 10)
	if err != nil {
		t.Fatalf("ExecCommand(large output) error = %v", err)
	}
	if !big.Truncated || len(big.Stdout) != MaxExecOutputBytes {
		t.Fatalf("ExecCommand(large) truncated=%v len=%d, want true and %d", big.Truncated, len(big.Stdout), MaxExecOutputBytes)
	}

	// Timeout returns context.DeadlineExceeded.
	_, err = actions.ExecCommand(t.Context(), "sleep 5", "", 1)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ExecCommand(timeout) err = %v, want context.DeadlineExceeded", err)
	}

	// Validation and start failure paths.
	if _, err := actions.ExecCommand(t.Context(), "   ", "", 5); err == nil {
		t.Fatal("ExecCommand(empty) expected error")
	}
	if _, err := actions.ExecCommand(t.Context(), "echo hi", filepath.Join(dir, "nope"), 5); err == nil {
		t.Fatal("ExecCommand(missing workdir) expected error")
	}

	// Cross-platform shell selection, timeout clamping, and safeExitCode bounds.
	winBin, winArgs := shellCommand("windows", "Get-ChildItem")
	if winBin != "powershell" || !slices.Equal(winArgs, []string{"-NoProfile", "-Command", "Get-ChildItem"}) {
		t.Fatalf("shellCommand(windows) = (%q, %v)", winBin, winArgs)
	}
	unixBin, unixArgs := shellCommand("linux", "ls")
	if unixBin != "sh" || len(unixArgs) != 2 || unixArgs[0] != "-c" || !strings.Contains(unixArgs[1], "ACCESSIBILITY_ENABLED") || !strings.HasSuffix(unixArgs[1], "\nls") {
		t.Fatalf("shellCommand(linux) = (%q, %v)", unixBin, unixArgs)
	}
	darwinBin, darwinArgs := shellCommand("darwin", "ls")
	if darwinBin != "sh" || !slices.Equal(darwinArgs, []string{"-c", "ls"}) {
		t.Fatalf("shellCommand(darwin) = (%q, %v)", darwinBin, darwinArgs)
	}
	if got := clampExecTimeout(0); got != DefaultExecTimeout {
		t.Fatalf("clampExecTimeout(0) = %v, want %v", got, DefaultExecTimeout)
	}
	if got := clampExecTimeout(9999); got != MaxExecTimeout {
		t.Fatalf("clampExecTimeout(9999) = %v, want %v", got, MaxExecTimeout)
	}
	if got := safeExitCode(math.MaxInt32); got != math.MaxInt32 {
		t.Fatalf("safeExitCode(max) = %d", got)
	}
	if got := safeExitCode(math.MinInt32); got != math.MinInt32 {
		t.Fatalf("safeExitCode(min) = %d", got)
	}
	if math.MaxInt > math.MaxInt32 {
		if got := safeExitCode(math.MaxInt); got != math.MaxInt32 {
			t.Fatalf("safeExitCode(over) = %d", got)
		}
		if got := safeExitCode(math.MinInt); got != math.MinInt32 {
			t.Fatalf("safeExitCode(under) = %d", got)
		}
	}
	// Verify cappedBuffer truncation when buffer is already full.
	cb := &cappedBuffer{limit: 4}
	if n, err := cb.Write([]byte("1234")); err != nil || n != 4 || cb.truncated {
		t.Fatalf("cappedBuffer.Write(4) = (%d, %v, truncated=%v)", n, err, cb.truncated)
	}
	if n, err := cb.Write([]byte("56")); err != nil || n != 2 || !cb.truncated || cb.buf.String() != "1234" {
		t.Fatalf("cappedBuffer.Write(overflow) = (%d, %v, truncated=%v, buf=%q)", n, err, cb.truncated, cb.buf.String())
	}
}
