package connectorstest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

func TestTheStoreInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) Stores { return New() })
}

func TestTheServersInMemoryKeepTheContract(t *testing.T) {
	t.Parallel()
	ServersContract(t, func(_ *testing.T, s Server) (connectors.Servers, connectors.Server) {
		servers := NewServers()
		servers.Serve("https://srv.test/mcp", s)
		return servers, connectors.Server{URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP}
	})
}

func TestTheRegistryInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	RegistryContract(t, func(_ *testing.T, r Registry) connectors.Registry { return &r })
}
