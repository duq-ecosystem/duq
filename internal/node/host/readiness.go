package host

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
)

// Readiness is the service manager's Unix datagram socket of NOTIFY_SOCKET, empty when the node runs under none; a
// path that starts with '@' names an abstract socket.
type Readiness string

// Ready sends the systemd readiness datagram READY=1 to the socket.
func (socket Readiness) Ready(ctx context.Context) error {
	if socket == "" {
		return nil
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unixgram", string(socket))
	if err != nil {
		return err
	}
	_, err = conn.Write([]byte("READY=1"))
	return errors.Join(err, conn.Close())
}

// listenLoopback binds a random loopback TCP port on 127.0.0.1 for the node HUD server.
func listenLoopback(ctx context.Context) (net.Listener, error) {
	return (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
}

// listenDirectTCP binds an ephemeral TCPv4 port for a one-shot direct LAN file transfer.
func listenDirectTCP(ctx context.Context, addr string) (net.Listener, error) {
	return (&net.ListenConfig{}).Listen(ctx, "tcp4", addr)
}

// dialDirectTLS opens a TLS 1.3 TCPv4 connection to a peer node's ephemeral LAN listener.
func dialDirectTLS(ctx context.Context, addr string, cfg *tls.Config) (net.Conn, error) {
	return (&tls.Dialer{Config: cfg}).DialContext(ctx, "tcp4", addr)
}
