package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/nest"
)

func TestReadinessEmptySocket(t *testing.T) {
	t.Parallel()
	if err := Readiness("").Ready(t.Context()); err != nil {
		t.Fatalf("Ready(\"\") = %v, want nil", err)
	}
}

func TestInstallUnitWritesEscapedUnitAndValidatesEnvFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	envFile := filepath.Join(dir, "nest.env")
	if err := os.WriteFile(envFile, []byte("DUQ_NEST_ADDR=127.0.0.1:9095\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unitDir := filepath.Join(dir, "units")
	if err := os.MkdirAll(unitDir, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := InstallUnit(t.Context(), "", unitDir, "/opt/duq/duq", io.Discard); err == nil {
		t.Fatal("expected error for empty --env-file")
	}
	if err := InstallUnit(t.Context(), "rel.env", unitDir, "/opt/duq/duq", io.Discard); err == nil {
		t.Fatal("expected error for relative --env-file")
	}
	if err := InstallUnit(t.Context(), unitDir, unitDir, "/opt/duq/duq", io.Discard); err == nil {
		t.Fatal("expected error for directory --env-file")
	}
	if err := InstallUnit(t.Context(), envFile, unitDir, "/opt/my duq %h/duq", io.Discard); err != nil {
		t.Fatalf("InstallUnit() error = %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(unitDir, "duq-nest.service")) //nolint:gosec // test reads temp unit file.
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, `ExecStart="/opt/my duq %%h/duq" nest`) {
		t.Fatalf("unexpected ExecStart in:\n%s", text)
	}
}

func TestReadinessMissingSocket(t *testing.T) {
	t.Parallel()
	if err := Readiness(filepath.Join(t.TempDir(), "missing.sock")).Ready(t.Context()); err == nil {
		t.Fatal("expected error for missing notify socket")
	}
}

func TestInstallationSwitch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	script := filepath.Join(dir, "duq")
	body := "#!/bin/sh\nif [ \"$1\" = \"switch\" ] && [ \"$2\" = \"claude\" ]; then exit 0; fi\necho 'switch boom' >&2\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil { //nolint:gosec // test executable script
		t.Fatal(err)
	}
	inst := Installation(dir)
	if err := inst.Switch(t.Context(), "claude"); err != nil {
		t.Fatalf("Switch(claude) = %v, want nil", err)
	}
	if err := inst.Switch(t.Context(), "bad"); err == nil || !strings.Contains(err.Error(), "switch boom") {
		t.Fatalf("Switch(bad) = %v, want switch boom", err)
	}
}

// Pipeline: Nest host executes bash command with timeout, bounded output, and process-group cleanup
func TestPipelineNestHostExecutesBashCommandWithTimeoutBoundedOutputAndProcessGroupCleanup(t *testing.T) {
	t.Parallel()
	installDir := t.TempDir()
	otherDir := t.TempDir()
	inst := Installation(installDir)

	// Empty workdir defaults to installation directory.
	res, err := inst.Exec(t.Context(), nest.ExecRequest{Command: "pwd; echo err-msg >&2"})
	if err != nil {
		t.Fatalf("Exec(default dir) error = %v", err)
	}
	if res.ExitCode != 0 || res.Truncated || strings.TrimSpace(res.Stdout) != installDir || strings.TrimSpace(res.Stderr) != "err-msg" {
		t.Fatalf("Exec(default dir) = %+v, want dir=%q", res, installDir)
	}

	// Explicit workdir and non-zero exit code without transport error.
	nonzero, err := inst.Exec(t.Context(), nest.ExecRequest{Command: "pwd; exit 9", Workdir: otherDir, TimeoutSeconds: 10})
	if err != nil {
		t.Fatalf("Exec(exit 9) error = %v", err)
	}
	if nonzero.ExitCode != 9 || strings.TrimSpace(nonzero.Stdout) != otherDir {
		t.Fatalf("Exec(exit 9) = %+v", nonzero)
	}

	// Output > 64 KiB sets Truncated=true, caps stream at MaxExecOutputBytes, and preserves BOTH head and tail!
	large, err := inst.Exec(t.Context(), nest.ExecRequest{
		Command: "printf 'HEAD-MARKER-START\\n'; head -c 70000 /dev/zero | tr '\\0' 'x'; printf '\\nTAIL-MARKER-END\\n'",
	})
	if err != nil {
		t.Fatalf("Exec(large) error = %v", err)
	}
	if !large.Truncated || len(large.Stdout) != MaxExecOutputBytes {
		t.Fatalf("Exec(large) truncated=%t len=%d, want true and %d", large.Truncated, len(large.Stdout), MaxExecOutputBytes)
	}
	if !strings.HasPrefix(large.Stdout, "HEAD-MARKER-START\n") || !strings.HasSuffix(large.Stdout, "\nTAIL-MARKER-END\n") || !strings.Contains(large.Stdout, "... [truncated ") {
		t.Fatalf("Exec(large) did not preserve head + marker + tail")
	}

	// Sanitized environment strips DUQ_* and COMPOSE_* while preserving host variables and non-interactive defaults.
	envRes, err := inst.ExecWithEnv(t.Context(), []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + installDir,
		"CUSTOM_HOST_VAR=kept-value",
		"DUQ_STORE_KEY=top-secret-store-key",
		"DUQ_NEST_KEY=top-secret-nest-key",
		"DUQ_POSTGRES_PASSWORD=top-secret-pg",
		"COMPOSE_PROJECT_NAME=duq",
		"COMPOSE_PROFILES=runtime",
	}, nest.ExecRequest{Command: "env"})
	if err != nil {
		t.Fatalf("ExecWithEnv(env) error = %v", err)
	}
	for _, secret := range []string{"DUQ_STORE_KEY", "DUQ_NEST_KEY", "DUQ_POSTGRES_PASSWORD", "COMPOSE_PROJECT_NAME", "COMPOSE_PROFILES", "top-secret"} {
		if strings.Contains(envRes.Stdout, secret) {
			t.Fatalf("ExecWithEnv leaked %q in child env:\n%s", secret, envRes.Stdout)
		}
	}
	for _, expected := range []string{"CUSTOM_HOST_VAR=kept-value", "HOME=" + installDir, "TERM=dumb", "GIT_TERMINAL_PROMPT=0", "SYSTEMD_PAGER=", "PAGER=cat"} {
		if !strings.Contains(envRes.Stdout, expected) {
			t.Fatalf("ExecWithEnv missing %q in child env:\n%s", expected, envRes.Stdout)
		}
	}

	// Detached background mode returns immediately with PID while background job finishes asynchronously after caller ctx ends.
	bgDoneFile := filepath.Join(t.TempDir(), "bg.done")
	bgCtx, bgCancel := context.WithCancel(t.Context())
	bgRes, err := inst.ExecWithEnv(bgCtx, nil, nest.ExecRequest{
		Command:    "printf 'detached-ok' > " + strconv.Quote(bgDoneFile),
		Background: true,
	})
	bgCancel()
	if err != nil || bgRes.ExitCode != 0 || !strings.HasPrefix(bgRes.Stdout, "started background pid=") {
		t.Fatalf("ExecWithEnv(background) = (%+v, %v), want started background pid=...", bgRes, err)
	}
	bgDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(bgDeadline) {
		if raw, rErr := os.ReadFile(bgDoneFile); rErr == nil && string(raw) == "detached-ok" { //nolint:gosec // test temp file
			break
		}
		waitCtx, waitCancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		<-waitCtx.Done()
		waitCancel()
	}
	if raw, rErr := os.ReadFile(bgDoneFile); rErr != nil || string(raw) != "detached-ok" { //nolint:gosec // test temp file
		t.Fatalf("detached background job did not complete: (%q, %v)", raw, rErr)
	}

	// Timeout returns context.DeadlineExceeded and kills child processes in the process group.
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	timeoutRes, err := inst.Exec(t.Context(), nest.ExecRequest{
		Command:        "sleep 60 & echo $! > " + strconv.Quote(pidFile) + "; wait",
		TimeoutSeconds: 1,
	})
	if !errors.Is(err, context.DeadlineExceeded) || timeoutRes.ExitCode != -1 {
		t.Fatalf("Exec(timeout) = (%+v, %v), want ExitCode=-1 and context.DeadlineExceeded", timeoutRes, err)
	}
	if rawPID, readErr := os.ReadFile(pidFile); readErr == nil { //nolint:gosec // test temp file
		if pid, convErr := strconv.Atoi(strings.TrimSpace(string(rawPID))); convErr == nil && pid > 1 {
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
					break
				}
				waitCtx, waitCancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
				<-waitCtx.Done()
				waitCancel()
			}
			if !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
				if killErr := syscall.Kill(pid, syscall.SIGKILL); killErr != nil && !errors.Is(killErr, syscall.ESRCH) {
					t.Log(killErr)
				}
				t.Fatalf("background child pid %d survived process-group kill", pid)
			}
		}
	}

	// Validation and start errors.
	if _, err := inst.Exec(t.Context(), nest.ExecRequest{Command: "   "}); err == nil {
		t.Fatal("Exec(empty) expected error")
	}
	if _, err := inst.Exec(t.Context(), nest.ExecRequest{Command: "true", Workdir: filepath.Join(installDir, "missing")}); err == nil {
		t.Fatal("Exec(missing workdir) expected error")
	}
	if got := clampTimeout(0); got != DefaultExecTimeout {
		t.Fatalf("clampTimeout(0) = %v, want %v", got, DefaultExecTimeout)
	}
	if got := clampTimeout(-5); got != DefaultExecTimeout {
		t.Fatalf("clampTimeout(-5) = %v, want %v", got, DefaultExecTimeout)
	}
	if got := clampTimeout(1); got != time.Second {
		t.Fatalf("clampTimeout(1) = %v, want 1s", got)
	}
	if got := clampTimeout(600); got != MaxExecTimeout {
		t.Fatalf("clampTimeout(600) = %v, want %v", got, MaxExecTimeout)
	}
	if got := clampTimeout(9999); got != MaxExecTimeout {
		t.Fatalf("clampTimeout(9999) = %v, want %v", got, MaxExecTimeout)
	}
	if got := resolveShell(func(string) (string, error) { return "/usr/bin/bash", nil }); got != "/usr/bin/bash" {
		t.Fatalf("resolveShell(found) = %q, want /usr/bin/bash", got)
	}
	if got := resolveShell(func(string) (string, error) { return "", errors.New("missing") }); got != "sh" {
		t.Fatalf("resolveShell(missing) = %q, want sh", got)
	}

	var exact boundedStream
	chunk := bytes.Repeat([]byte("a"), MaxExecOutputBytes)
	if n, wErr := exact.Write(chunk); wErr != nil || n != MaxExecOutputBytes || exact.cut || len(exact.String()) != MaxExecOutputBytes {
		t.Fatalf("boundedStream exact = (n=%d, err=%v, cut=%t, len=%d)", n, wErr, exact.cut, len(exact.String()))
	}
	if n, wErr := exact.Write(nil); wErr != nil || n != 0 || exact.cut {
		t.Fatalf("boundedStream empty after exact = (n=%d, err=%v, cut=%t)", n, wErr, exact.cut)
	}
	if n, wErr := exact.Write([]byte("!")); wErr != nil || n != 1 || !exact.cut || len(exact.String()) != MaxExecOutputBytes || !strings.HasSuffix(exact.String(), "!") {
		t.Fatalf("boundedStream overflow = (n=%d, err=%v, cut=%t, len=%d)", n, wErr, exact.cut, len(exact.String()))
	}

	var partial boundedStream
	if _, wErr := partial.Write(bytes.Repeat([]byte("h"), MaxExecOutputBytes-2)); wErr != nil {
		t.Fatal(wErr)
	}
	if n, wErr := partial.Write([]byte("abcd")); wErr != nil || n != 4 || !partial.cut || len(partial.String()) != MaxExecOutputBytes || !strings.HasPrefix(partial.String(), "hhhh") || !strings.HasSuffix(partial.String(), "abcd") {
		t.Fatalf("boundedStream partial overflow = (n=%d, err=%v, cut=%t, len=%d)", n, wErr, partial.cut, len(partial.String()))
	}

	var hugeWrite boundedStream
	hugeChunk := append(bytes.Repeat([]byte("A"), 40000), bytes.Repeat([]byte("Z"), 60000)...)
	if n, wErr := hugeWrite.Write(hugeChunk); wErr != nil || n != len(hugeChunk) || !hugeWrite.cut || len(hugeWrite.String()) != MaxExecOutputBytes || !strings.HasPrefix(hugeWrite.String(), "AAAA") || !strings.HasSuffix(hugeWrite.String(), "ZZZZ") {
		t.Fatalf("boundedStream huge single write = (n=%d, err=%v, cut=%t, len=%d)", n, wErr, hugeWrite.cut, len(hugeWrite.String()))
	}

	cleaned := CleanEnviron([]string{"BADLINE", "=emptykey", "PATH=   ", "HOME=", "DUQ_X=1", "COMPOSE_Y=2", "FOO=bar"})
	joined := strings.Join(cleaned, "\n")
	if strings.Contains(joined, "DUQ_") || strings.Contains(joined, "COMPOSE_") || strings.Contains(joined, "BADLINE") || !strings.Contains(joined, "FOO=bar") || !strings.Contains(joined, "PATH="+defaultHostPath) || !strings.Contains(joined, "HOME=/root") {
		t.Fatalf("CleanEnviron edge cases = %v", cleaned)
	}

	canceledCtx, cancelNow := context.WithCancel(t.Context())
	cancelNow()
	if _, err := inst.Exec(canceledCtx, nest.ExecRequest{Command: "true"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Exec(canceled) = %v, want context.Canceled", err)
	}
	if _, err := inst.Exec(t.Context(), nest.ExecRequest{Command: "true", Workdir: filepath.Join(installDir, "missing"), Background: true}); err == nil {
		t.Fatal("Exec(background missing workdir) expected error")
	}
}
