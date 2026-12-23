package integration

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	connectorspg "github.com/duq-ecosystem/duq/internal/connectors/postgres"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Pipeline: The stores of connectors and of secrets keep their contracts on Postgres.
// Pipeline: The store of connectors keeps its contract on Postgres.
// Pipeline: A store keeps the decisions it is given and no other.
func TestTheConnectorsInPostgresKeepTheContract(t *testing.T) {
	t.Parallel()
	connectorstest.Contract(t, func(t *testing.T) (connectorstest.Stores, secrets.Store) {
		t.Helper()
		pool := migratedPool(t)
		return connectorspg.New(pool), newSecrets(t, pool)
	})
}

func TestTheStoreKeepsWhatTheManagerGivesIt(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	store := connectorspg.New(pool)
	servers := connectorstest.NewServers()
	servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: []connectors.Definition{
		{Name: "good", Description: "Does\x00good", InputSchema: json.RawMessage(`{"type":"object","description":"\u0000"}`)},
		{Name: "b\x00d", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}})
	manager := manager.New(manager.Dependencies{
		Store: store, Decisions: store, Servers: servers, Registry: &connectorstest.Registry{}, Keys: newSecrets(t, pool),
		SignIns: manager.NewSignIns(t.Context()),
	}, manager.Config{SignInStart: time.Minute, SignInTimeout: time.Minute, Text: 16384})

	if _, err := manager.Connect(t.Context(), "https://srv.test/mcp"); err != nil {
		t.Fatalf("Connect(%q) = _, %v; want nil", "https://srv.test/mcp", err)
	}
	set, err := manager.SetTools(t.Context(), "srv-test", nil, "free")

	if want := "srv.test: 1 tool set to free."; err != nil || set != want {
		t.Fatalf("SetTools(%q, all, free) = %q, %v; want %q, nil", "srv-test", set, err, want)
	}
	list, err := store.List(t.Context())
	if want := map[string]connectors.State{"good": connectors.Free}; err != nil || len(list) != 1 || !list[0].Connector.Connected || !reflect.DeepEqual(list[0].States, want) {
		t.Errorf("List() = %+v, %v; want the connector, connected, with the decision %v, nil", list, err, want)
	}
}
