package main

import (
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
)

// outside is what the node takes of the machine.
type outside struct {
	// dial returns the connection to the core at an address, pinned to tlsPin when non-empty.
	dial func(addr, tlsPin string) (*grpc.ClientConn, error)
	// executable returns the path of the running program.
	executable func() (string, error)
}

// dialCore returns the connection to the core at addr, with SPKI pinning when tlsPin is set.
func dialCore(addr, tlsPin string) (*grpc.ClientConn, error) {
	creds := insecure.NewCredentials()
	if tlsPin != "" {
		var err error
		creds, err = tunneltls.ClientCredentials(tlsPin)
		if err != nil {
			return nil, err
		}
	}
	return grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
}
