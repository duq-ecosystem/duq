package integration

import (
	"net"
	"path/filepath"
	"testing"

	"github.com/duq-ecosystem/duq/internal/node/host"
)

// TestTheReadinessIsTheDatagramReadyToTheServiceManagersSocket listens on a Unix datagram socket, as systemd does at
// NOTIFY_SOCKET, and reads what the node's readiness sends to it.
func TestTheReadinessIsTheDatagramReadyToTheServiceManagersSocket(t *testing.T) {
	t.Parallel()
	socket := filepath.Join(t.TempDir(), "notify")
	conn, err := (&net.ListenConfig{}).ListenPacket(t.Context(), "unixgram", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := host.Readiness(socket).Ready(t.Context()); err != nil {
		t.Fatalf("Ready(ctx) to %s = %v; want nil", socket, err)
	}
	datagram := make([]byte, 64)
	n, _, err := conn.ReadFrom(datagram)
	if err != nil || string(datagram[:n]) != "READY=1" {
		t.Errorf("the socket received %q, %v; want %q", datagram[:n], err, "READY=1")
	}
}

func TestTheReadinessToASocketNobodyListensOnFails(t *testing.T) {
	t.Parallel()
	socket := filepath.Join(t.TempDir(), "notify")
	if err := host.Readiness(socket).Ready(t.Context()); err == nil {
		t.Errorf("Ready(ctx) to %s, where nobody listens = nil; want the error of the dial", socket)
	}
}
