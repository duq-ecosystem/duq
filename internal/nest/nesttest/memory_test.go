package nesttest

import (
	"context"
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nest"
)

func TestMemoryAndContract(t *testing.T) { //nolint:paralleltest // Contract subtests do not call t.Parallel
	Contract(t, func(_ *testing.T, p Peer) nest.Nest {
		m := New()
		m.Connect(p)
		return m
	}, func(*testing.T) nest.Nest {
		return New()
	})

	m := New()
	m.Connect(Peer{Version: "v1"})
	if err := m.SwitchEngine(t.Context(), "r1", "claude"); err != nil {
		t.Fatalf("SwitchEngine = %v, want nil", err)
	}
	if asked := m.Asked(); len(asked) != 0 {
		t.Fatalf("Asked() = %v, want empty", asked)
	}
	if sw := m.Switched(); len(sw) != 1 || sw[0] != [2]string{"r1", "claude"} {
		t.Fatalf("Switched() = %v, want [[r1 claude]]", sw)
	}
	if _, err := m.ExecCommand(t.Context(), nest.ExecRequest{RequestID: "r1e", Command: "df -h"}); err != nil {
		t.Fatalf("ExecCommand = %v, want nil", err)
	}
	if ex := m.Executed(); len(ex) != 1 || ex[0].Command != "df -h" {
		t.Fatalf("Executed() = %+v, want [df -h]", ex)
	}
	m.Disconnect()
	if err := m.SwitchEngine(t.Context(), "r2", "native"); !errors.Is(err, nest.ErrNotConnected) {
		t.Fatalf("SwitchEngine disconnected = %v, want ErrNotConnected", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := m.Version(ctx, "r3"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Version canceled = %v, want context.Canceled", err)
	}

	FilesContract(t, func(*testing.T) nest.Files {
		fm := New()
		fm.Connect(Peer{Version: "v1"})
		return fm
	}, func(*testing.T) nest.Files {
		return New()
	})

	cm := New()
	connectCalls := 0
	unsub := cm.OnConnect(func() { connectCalls++ })
	cm.Connect(Peer{Version: "v1"})
	if !cm.Connected() || connectCalls != 1 {
		t.Fatalf("after Connect: connected=%t calls=%d, want true, 1", cm.Connected(), connectCalls)
	}
	unsub()
	cm.Disconnect()
	cm.Connect(Peer{Version: "v2"})
	if connectCalls != 1 {
		t.Fatalf("after unsub Connect: calls=%d, want 1", connectCalls)
	}
}
