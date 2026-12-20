package main

import (
	"context"
	"errors"
	"net"
)

// notifyReady sends the systemd readiness datagram READY=1 to the Unix datagram socket at path. A path that starts
// with '@' names an abstract socket.
func notifyReady(ctx context.Context, path string) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unixgram", path)
	if err != nil {
		return err
	}
	_, err = conn.Write([]byte("READY=1"))
	return errors.Join(err, conn.Close())
}
