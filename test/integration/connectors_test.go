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
	manager := manager.New(manager.Dependencies{
		Store: store, ToolStore: store, Servers: servers, Registry: &connectorstest.Registry{}, Keys: secretstest.New(),
		SignIns: manager.NewSignIns(t.Context()),
	}, manager.Config{SignInStart: time.Minute, SignInTimeout: time.Minute, Tools: 200, Text: 16384})

	if _, err := manager.Connect(t.Context(), "https://srv.test/mcp"); err != nil {
		t.Fatalf("Connect(%q) = _, %v; want nil", "https://srv.test/mcp", err)
	}

	kept, err := store.Get(t.Context(), "srv-test")
	if err != nil {
		t.Fatalf("Get(%q) = _, %v; want nil", "srv-test", err)
	}
	tools, err := store.Tools(t.Context(), kept)
	if err != nil || len(tools) != 1 || tools[0].Name != "good" {
		t.Errorf("Tools(%q) = %+v, %v; want the tool good alone, nil", "srv-test", tools, err)
	}
}
