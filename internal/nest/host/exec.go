package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/duq-ecosystem/duq/internal/nest"
)

const (
	// DefaultExecTimeout bounds host shell execution when TimeoutSeconds is unset or non-positive.
	DefaultExecTimeout = 60 * time.Second
	// MaxExecTimeout is the upper limit on a single host shell execution.
	MaxExecTimeout = 600 * time.Second
	// MaxExecOutputBytes bounds stdout and stderr independently on each host shell execution.
	MaxExecOutputBytes = 64 << 10
)

// Exec executes req.Command on the server host via bash -c (falling back to sh -c) in its own process group.
func (dir Installation) Exec(ctx context.Context, req nest.ExecRequest) (nest.ExecResult, error) {
	if strings.TrimSpace(req.Command) == "" {
		return nest.ExecResult{}, errors.New("command is required")
	}
	execCtx, cancel := context.WithTimeout(ctx, clampTimeout(req.TimeoutSeconds))
	defer cancel()

	cmd := exec.CommandContext(execCtx, hostShell(), "-c", req.Command) //nolint:gosec // G204: executes owner-directed host shell command on duq nest.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 200 * time.Millisecond
	if wd := strings.TrimSpace(req.Workdir); wd != "" {
		cmd.Dir = wd
	} else if base := strings.TrimSpace(string(dir)); base != "" {
		cmd.Dir = base
	}

	var stdout, stderr boundedStream
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	out := nest.ExecResult{
		Stdout:    stdout.buf.String(),
		Stderr:    stderr.buf.String(),
		Truncated: stdout.cut || stderr.cut,
	}
	if execCtx.Err() != nil {
		out.ExitCode = -1
		return out, fmt.Errorf("command interrupted: %w", execCtx.Err())
	}
	if runErr == nil {
		return out, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		out.ExitCode = int32(exitErr.ExitCode()) //nolint:gosec // POSIX exit statuses fit in 0..255.
		return out, nil
	}
	return out, runErr
}

func hostShell() string {
	return resolveShell(exec.LookPath)
}

func resolveShell(lookPath func(string) (string, error)) string {
	if path, err := lookPath("bash"); err == nil {
		return path
	}
	return "sh"
}

func clampTimeout(seconds int32) time.Duration {
	if seconds <= 0 {
		return DefaultExecTimeout
	}
	if d := time.Duration(seconds) * time.Second; d <= MaxExecTimeout {
		return d
	}
	return MaxExecTimeout
}

type boundedStream struct {
	buf bytes.Buffer
	cut bool
}

func (s *boundedStream) Write(p []byte) (int, error) {
	room := MaxExecOutputBytes - s.buf.Len()
	if len(p) > room {
		if room > 0 {
			_, _ = s.buf.Write(p[:room])
		}
		s.cut = true
		return len(p), nil
	}
	_, _ = s.buf.Write(p)
	return len(p), nil
}
