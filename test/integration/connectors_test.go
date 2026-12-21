package integration

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	connectorspg "github.com/duq-ecosystem/duq/internal/connectors/postgres"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestTheConnectorsInPostgresKeepTheContract(t *testing.T) {
	t.Parallel()
	connectorstest.Contract(t, func(t *testing.T) connectorstest.Stores {
		t.Helper()
		return connectorspg.New(migratedPool(t))
	})
}

func TestTheStoreKeepsWhatTheManagerGivesIt(t *testing.T) {
	t.Parallel()
	store := connectorspg.New(migratedPool(t))
	servers := connectorstest.NewServers()
	servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: []connectors.Definition{
		{Name: "good", InputSchema: json.RawMessage(`{"type":"object"}`)},
		{Name: "b\x00d", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}})
	manager := manager.New(store, store, servers, connectorstest.NewRegistry(nil), nil, secretstest.New(),
		manager.NewSignIns("", time.Minute, time.Minute, nil), 200, 16384)

	if _, err := manager.Connect(t.Context(), "https://srv.test/mcp"); err != nil {
		t.Fatalf("Connect returned %v", err)
	}

	tools, err := store.Tools(t.Context(), "srv-test")
	if err != nil || len(tools) != 1 || tools[0].Name != "good" {
		t.Fatalf("the store holds the tools %+v, %v; want good only", tools, err)
	}
}
