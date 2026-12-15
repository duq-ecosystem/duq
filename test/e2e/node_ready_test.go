package e2e

import (
	"net"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestNodeSendsTheReadinessDatagram(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notify")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	})

	node := start(t, binary(t, "duq-node"), append(nodeEnv(t, "alpha"), "NOTIFY_SOCKET="+path))
	node.waitFor("ready")

	raw, err := conn.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	var n int
	var readErr error
	if err := raw.Read(func(fd uintptr) bool {
		n, _, readErr = syscall.Recvfrom(int(fd), buf, syscall.MSG_DONTWAIT)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if readErr != nil {
		t.Fatalf("read readiness socket: %v", readErr)
	}
	if got := string(buf[:n]); got != "READY=1" {
		t.Fatalf("datagram %q, want READY=1", got)
	}
}

func TestNodeFailsWhenTheReadinessSocketIsMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	node := start(t, binary(t, "duq-node"), append(nodeEnv(t, "alpha"), "NOTIFY_SOCKET="+path))
	for node.out.Scan() {
		if decodeLine(t, node.out.Text())["msg"] == "ready" {
			t.Fatalf("node wrote a ready line: %s", node.out.Text())
		}
	}
	if _, code := node.exit(); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if stderr := node.stderr.String(); !strings.HasPrefix(stderr, "duq-node: ") {
		t.Errorf("stderr %q does not start with %q", stderr, "duq-node: ")
	}
}
