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
	})
	t.Run("connected", func(t *testing.T) {
		n := connected(t, Peer{Version: "rev-1"})
		ver, err := n.Version(t.Context(), "req-3")
		if err != nil || ver != "rev-1" {
			t.Fatalf("Version() = (%q, %v), want rev-1", ver, err)
		}
		if err := n.SwitchEngine(t.Context(), "req-4", "claude"); err != nil {
			t.Fatalf("SwitchEngine() = %v, want nil", err)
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
	})
	t.Run("canceled", func(t *testing.T) {
		n := connected(t, Peer{Version: "rev-1"})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := n.Version(ctx, "req-7"); err == nil {
			t.Fatal("Version(canceled) = nil, want error")
		}
	})
}
