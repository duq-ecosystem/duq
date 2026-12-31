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

	halfExecOutputBytes = MaxExecOutputBytes / 2
	defaultHostPath     = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
)

// CleanEnviron strips DUQ_* and COMPOSE_* variables from environ and ensures safe non-interactive defaults.
func CleanEnviron(environ []string) []string {
	out := make([]string, 0, len(environ)+6)
	seen := make(map[string]bool, 6)
	for _, line := range environ {
		key, val, ok := strings.Cut(line, "=")
		if !ok || key == "" || strings.HasPrefix(key, "DUQ_") || strings.HasPrefix(key, "COMPOSE_") {
			continue
		}
		if (key == "PATH" || key == "HOME") && strings.TrimSpace(val) == "" {
			continue
		}
		seen[key] = true
		out = append(out, line)
	}
	for _, def := range [][2]string{
		{"PATH", defaultHostPath},
		{"HOME", "/root"},
		{"TERM", "dumb"},
		{"GIT_TERMINAL_PROMPT", "0"},
		{"SYSTEMD_PAGER", ""},
		{"PAGER", "cat"},
		{"ACCESSIBILITY_ENABLED", "1"},
	} {
		if !seen[def[0]] {
			out = append(out, def[0]+"="+def[1])
		}
	}
	return out
}

// Exec executes req.Command on the server host with a sanitized minimal environment.
func (dir Installation) Exec(ctx context.Context, req nest.ExecRequest) (nest.ExecResult, error) {
	return dir.ExecWithEnv(ctx, nil, req)
}

// ExecWithEnv executes req.Command on the server host via bash -c (falling back to sh -c) using CleanEnviron(environ).
func (dir Installation) ExecWithEnv(ctx context.Context, environ []string, req nest.ExecRequest) (nest.ExecResult, error) {
	if strings.TrimSpace(req.Command) == "" {
		return nest.ExecResult{}, errors.New("command is required")
	}
	if err := ctx.Err(); err != nil {
		return nest.ExecResult{}, err
	}
	workdir := resolveWorkdir(dir, req.Workdir)
	cleanEnv := CleanEnviron(environ)
	if req.Background {
		return execBackground(hostShell(), workdir, cleanEnv, req.Command)
	}
	return execForeground(ctx, hostShell(), workdir, cleanEnv, req)
}

func execBackground(shell, workdir string, env []string, command string) (nest.ExecResult, error) {
	cmd := exec.Command(shell, "-c", command) //nolint:gosec,noctx // G204: owner-directed host shell command; detached background process must outlive RPC context.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = env
	cmd.Dir = workdir
	if err := cmd.Start(); err != nil {
		return nest.ExecResult{}, err
	}
	pid := cmd.Process.Pid
	go reapBackground(cmd)
	return nest.ExecResult{
		ExitCode: 0,
		Stdout:   fmt.Sprintf("started background pid=%d\n", pid),
	}, nil
}

func reapBackground(cmd *exec.Cmd) {
	if err := cmd.Wait(); err != nil {
		return
	}
}

func execForeground(ctx context.Context, shell, workdir string, env []string, req nest.ExecRequest) (nest.ExecResult, error) {
	execCtx, cancel := context.WithTimeout(ctx, clampTimeout(req.TimeoutSeconds))
	defer cancel()

	cmd := exec.CommandContext(execCtx, shell, "-c", req.Command) //nolint:gosec // G204: executes owner-directed host shell command on duq nest.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 200 * time.Millisecond
	cmd.Env = env
	cmd.Dir = workdir

	var stdout, stderr boundedStream
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	out := nest.ExecResult{
		Stdout:    stdout.String(),
		Stderr:    stderr.String(),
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

func resolveWorkdir(dir Installation, requested string) string {
	if wd := strings.TrimSpace(requested); wd != "" {
		return wd
	}
	return strings.TrimSpace(string(dir))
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
	buf   bytes.Buffer
	tail  []byte
	total int
	cut   bool
}

func (s *boundedStream) Write(p []byte) (int, error) {
	n := len(p)
	if n == 0 {
		return 0, nil
	}
	s.total += n
	if !s.cut {
		room := MaxExecOutputBytes - s.buf.Len()
		if n <= room {
			_, _ = s.buf.Write(p)
			return n, nil
		}
		if room > 0 {
			_, _ = s.buf.Write(p[:room])
		}
		raw := s.buf.Bytes()
		s.tail = append([]byte(nil), raw[halfExecOutputBytes:MaxExecOutputBytes]...)
		s.buf.Truncate(halfExecOutputBytes)
		s.cut = true
		p = p[room:]
	}
	s.appendTail(p)
	return n, nil
}

func (s *boundedStream) appendTail(p []byte) {
	if len(p) == 0 {
		return
	}
	if len(p) >= halfExecOutputBytes {
		copy(s.tail, p[len(p)-halfExecOutputBytes:])
		return
	}
	shift := halfExecOutputBytes - len(p)
	copy(s.tail, s.tail[len(p):])
	copy(s.tail[shift:], p)
}

func (s *boundedStream) String() string {
	if !s.cut {
		return s.buf.String()
	}
	kept := MaxExecOutputBytes
	var marker string
	for range 3 {
		marker = fmt.Sprintf("\n... [truncated %d bytes] ...\n", s.total-kept)
		kept = MaxExecOutputBytes - len(marker)
	}
	headKeep := kept / 2
	tailKeep := kept - headKeep
	var out strings.Builder
	out.Grow(MaxExecOutputBytes)
	out.Write(s.buf.Bytes()[:headKeep])
	out.WriteString(marker)
	out.Write(s.tail[len(s.tail)-tailKeep:])
	return out.String()
}
