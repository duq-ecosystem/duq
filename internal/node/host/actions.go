package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// DefaultMaxDirEntries is used when ListDir receives a non-positive max_entries value.
	DefaultMaxDirEntries = 500
	// MaxDirEntriesLimit caps ListDir entries per call to protect node memory and tunnel payloads.
	MaxDirEntriesLimit = 50000
	// DefaultExecTimeout is used when ExecCommand receives a non-positive timeout_seconds value.
	DefaultExecTimeout = 60 * time.Second
	// MaxExecTimeout caps ExecCommand runtime per call.
	MaxExecTimeout = 600 * time.Second
	// MaxExecOutputBytes caps stdout and stderr independently for each ExecCommand call.
	MaxExecOutputBytes = 64 << 10
)

// DirEntry describes one file or directory entry on the host filesystem.
type DirEntry struct {
	Path        string
	Name        string
	IsDir       bool
	Size        int64
	ModTimeUnix int64
}

// ListDirResult reports the resolved root directory and bounded entries listed on the host.
type ListDirResult struct {
	RootPath  string
	Entries   []DirEntry
	Truncated bool
}

// ExecResult reports the exit code and bounded stdout/stderr from a host shell command.
type ExecResult struct {
	ExitCode  int32
	Stdout    string
	Stderr    string
	Truncated bool
}

// LocalActions performs directory listing and bounded shell execution on the host machine.
type LocalActions struct{}

// ListDir lists entries inside path (defaulting to the user's home directory when empty).
func (LocalActions) ListDir(path string, recursive bool, maxEntries int32) (ListDirResult, error) {
	root, err := resolveListDirRoot(path)
	if err != nil {
		return ListDirResult{}, err
	}
	limit := clampMaxEntries(maxEntries)
	var (
		entries   []DirEntry
		truncated bool
	)
	if recursive {
		entries, truncated, err = listDirRecursive(root, limit)
	} else {
		entries, truncated, err = listDirFlat(root, limit)
	}
	if err != nil {
		return ListDirResult{}, err
	}
	return ListDirResult{RootPath: root, Entries: entries, Truncated: truncated}, nil
}

func resolveListDirRoot(raw string) (string, error) {
	target := strings.TrimSpace(raw)
	if target == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		target = home
	}
	root, err := filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", raw, err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%q is not a directory", root)
	}
	return root, nil
}

func clampMaxEntries(maxEntries int32) int {
	if maxEntries <= 0 {
		return DefaultMaxDirEntries
	}
	if maxEntries > MaxDirEntriesLimit {
		return MaxDirEntriesLimit
	}
	return int(maxEntries)
}

func listDirFlat(root string, limit int) ([]DirEntry, bool, error) {
	des, err := os.ReadDir(root)
	if err != nil {
		return nil, false, err
	}
	entries := make([]DirEntry, 0, min(len(des), limit))
	truncated := false
	for _, de := range des {
		if len(entries) >= limit {
			truncated = true
			break
		}
		entries = append(entries, dirEntryFrom(filepath.Join(root, de.Name()), de))
	}
	return entries, truncated, nil
}

func listDirRecursive(root string, limit int) ([]DirEntry, bool, error) {
	entries := make([]DirEntry, 0, min(limit, 64))
	truncated := false
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if p == root {
				return walkErr
			}
			return nil
		}
		if p == root {
			return nil
		}
		if len(entries) >= limit {
			truncated = true
			return fs.SkipAll
		}
		entries = append(entries, dirEntryFrom(p, d))
		return nil
	})
	return entries, truncated, err
}

func dirEntryFrom(fullPath string, d fs.DirEntry) DirEntry {
	entry := DirEntry{
		Path:  fullPath,
		Name:  d.Name(),
		IsDir: d.IsDir(),
	}
	if info, err := d.Info(); err == nil {
		entry.Size = info.Size()
		entry.ModTimeUnix = info.ModTime().Unix()
	}
	return entry
}

// ExecCommand executes command via the platform shell with a bounded timeout and 64 KiB cap per output stream.
func (LocalActions) ExecCommand(ctx context.Context, command, workdir string, timeoutSeconds int32) (ExecResult, error) {
	if strings.TrimSpace(command) == "" {
		return ExecResult{}, errors.New("command is required")
	}
	timeout := clampExecTimeout(timeoutSeconds)
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	bin, args := shellCommand(runtime.GOOS, command)
	cmd := exec.CommandContext(execCtx, bin, args...) //nolint:gosec // G204: ExecCommand executes owner-directed shell commands on the paired node.
	cmd.WaitDelay = 200 * time.Millisecond
	if dir := strings.TrimSpace(workdir); dir != "" {
		cmd.Dir = dir
	}
	stdout := &cappedBuffer{limit: MaxExecOutputBytes}
	stderr := &cappedBuffer{limit: MaxExecOutputBytes}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 0 {
		err = nil
	}
	return finishExecResult(execCtx, stdout, stderr, err)
}

func finishExecResult(execCtx context.Context, stdout, stderr *cappedBuffer, runErr error) (ExecResult, error) {
	res := ExecResult{
		Stdout:    stdout.buf.String(),
		Stderr:    stderr.buf.String(),
		Truncated: stdout.truncated || stderr.truncated,
	}
	if execCtx.Err() != nil {
		res.ExitCode = -1
		return res, fmt.Errorf("command interrupted: %w", execCtx.Err())
	}
	if runErr == nil {
		return res, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		res.ExitCode = safeExitCode(exitErr.ExitCode())
		return res, nil
	}
	return res, runErr
}

func clampExecTimeout(timeoutSeconds int32) time.Duration {
	if timeoutSeconds <= 0 {
		return DefaultExecTimeout
	}
	d := time.Duration(timeoutSeconds) * time.Second
	if d > MaxExecTimeout {
		return MaxExecTimeout
	}
	return d
}

const linuxAccessibilityExport = "export ACCESSIBILITY_ENABLED=\"${ACCESSIBILITY_ENABLED:-1}\" GTK_MODULES=\"${GTK_MODULES:-gail:atk-bridge}\" QT_ACCESSIBILITY=\"${QT_ACCESSIBILITY:-1}\"\n"

func shellCommand(goos, command string) (string, []string) {
	switch goos {
	case "windows":
		return "powershell", []string{"-NoProfile", "-Command", command}
	case "linux":
		return "sh", []string{"-c", linuxAccessibilityExport + command}
	default:
		return "sh", []string{"-c", command}
	}
}

func safeExitCode(code int) int32 {
	if code > math.MaxInt32 {
		return math.MaxInt32
	}
	if code < math.MinInt32 {
		return math.MinInt32
	}
	return int32(code)
}

type cappedBuffer struct {
	limit     int
	buf       bytes.Buffer
	truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buf.Len()
	if remaining <= 0 {
		if len(p) > 0 {
			b.truncated = true
		}
		return len(p), nil
	}
	if len(p) > remaining {
		_, _ = b.buf.Write(p[:remaining])
		b.truncated = true
		return len(p), nil
	}
	_, _ = b.buf.Write(p)
	return len(p), nil
}
