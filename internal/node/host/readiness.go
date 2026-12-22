package host

import (
	"context"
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
