package nesttest

import (
	"context"
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nest"
)

// Contract runs the suite of tests every nest.Nest implementation must pass.
func Contract(t *testing.T, connected func(t *testing.T, p Peer) nest.Nest, disconnected func(t *testing.T) nest.Nest) {
	t.Helper()
	t.Run("disconnected", func(t *testing.T) {
		n := disconnected(t)
		if _, err := n.Version(t.Context(), "req-1"); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("Version() = %v, want ErrNotConnected", err)
		}
		if err := n.SwitchEngine(t.Context(), "req-2", "native"); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("SwitchEngine() = %v, want ErrNotConnected", err)
		}
		if _, err := n.ExecCommand(t.Context(), nest.ExecRequest{RequestID: "req-2b", Command: "uname -a"}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("ExecCommand() = %v, want ErrNotConnected", err)
		}
	})
	t.Run("connected", func(t *testing.T) {
		wantExec := nest.ExecResult{ExitCode: 3, Stdout: "out", Stderr: "err", Truncated: true}
		n := connected(t, Peer{Version: "rev-1", ExecResult: wantExec})
		ver, err := n.Version(t.Context(), "req-3")
		if err != nil || ver != "rev-1" {
			t.Fatalf("Version() = (%q, %v), want rev-1", ver, err)
		}
		if err := n.SwitchEngine(t.Context(), "req-4", "claude"); err != nil {
			t.Fatalf("SwitchEngine() = %v, want nil", err)
		}
		gotExec, err := n.ExecCommand(t.Context(), nest.ExecRequest{
			RequestID: "req-4b", Command: "uptime", Workdir: "/opt/duq", TimeoutSeconds: 15, Background: true,
		})
		if err != nil || gotExec != wantExec {
			t.Fatalf("ExecCommand() = (%+v, %v), want %+v", gotExec, err, wantExec)
		}
	})
	t.Run("remote_error", func(t *testing.T) {
		n := connected(t, Peer{Cause: "boom"})
		_, err := n.Version(t.Context(), "req-5")
		var re *nest.RemoteError
		if !errors.As(err, &re) || re.Cause != "boom" {
			t.Fatalf("Version() = %v, want RemoteError(boom)", err)
		}
		err = n.SwitchEngine(t.Context(), "req-6", "claude")
		if !errors.As(err, &re) || re.Cause != "boom" {
			t.Fatalf("SwitchEngine() = %v, want RemoteError(boom)", err)
		}
		_, err = n.ExecCommand(t.Context(), nest.ExecRequest{RequestID: "req-6b", Command: "uptime"})
		if !errors.As(err, &re) || re.Cause != "boom" {
			t.Fatalf("ExecCommand() = %v, want RemoteError(boom)", err)
		}
	})
	t.Run("canceled", func(t *testing.T) {
		n := connected(t, Peer{Version: "rev-1"})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := n.Version(ctx, "req-7"); err == nil {
			t.Fatal("Version(canceled) = nil, want error")
		}
		if _, err := n.ExecCommand(ctx, nest.ExecRequest{RequestID: "req-8", Command: "uptime"}); err == nil {
			t.Fatal("ExecCommand(canceled) = nil, want error")
		}
	})
}
