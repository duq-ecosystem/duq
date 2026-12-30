package connectorstest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// Pipeline: The store of connectors keeps its contract in memory.
// Pipeline: A package is kept with its connector.
// Pipeline: Store persists pre-registered OAuth provider metadata on connectors
// Pipeline: A decision is of the connector it was made for.
func TestTheStoreInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) (Stores, secrets.Store) {
		s := New()
		return s, s.Secrets()
	})
}

func TestTheSecretsOfTheStoreInMemoryKeepTheContractOfTheirPort(t *testing.T) {
	t.Parallel()
	secretstest.Contract(t, func(*testing.T) secrets.Store { return New().Secrets() })
}

// Pipeline: The servers in memory and the client of the servers keep one contract.
func TestTheServersInMemoryKeepTheContract(t *testing.T) {
	t.Parallel()
	ServersContract(t, func(_ *testing.T, s Server) (connectors.Servers, connectors.Server) {
		servers := NewServers()
		servers.Serve("https://srv.test/mcp", s)
		return servers, connectors.Server{URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP}
	})
}

// Pipeline: The registry in memory and the client of the registry keep one contract.
func TestTheRegistryInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	RegistryContract(t, func(_ *testing.T, r Registry) connectors.Registry { return &r })
}
