package main

import (
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// outside is what the node takes of the machine.
type outside struct {
	// dial returns the connection to the core at an address.
	dial func(addr string) (*grpc.ClientConn, error)
	// executable returns the path of the running program.
	executable func() (string, error)
}

// dialCore returns the connection to the core at addr, without TLS. It connects on the first call.
func dialCore(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
}
