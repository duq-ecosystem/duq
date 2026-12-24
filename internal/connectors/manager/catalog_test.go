package manager_test

import (
	"context"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestHubCatalogSearchAndConnectPersistsDescription(t *testing.T) {
	t.Parallel()
	store := connectorstest.New()
	servers := connectorstest.NewServers()
	servers.Serve("https://mcp.deepwiki.com/mcp", connectorstest.Server{Tools: definitions("ask")})

	calls := 0
	mgr := manager.New(manager.Dependencies{
		Store:     store,
		Decisions: store,
		Servers:   servers,
		Registry:  &connectorstest.Registry{},
		Catalog: func(context.Context) ([]connectors.Connector, error) {
			calls++
			return []connectors.Connector{{
				Name:        "deepwiki",
				Title:       "DeepWiki",
				Description: "Docs for public repos",
				URL:         "https://mcp.deepwiki.com/mcp",
				Transport:   connectors.StreamableHTTP,
			}}, nil
		},
		Keys:   secretstest.New(),
		Notify: func(context.Context, string) {},
	}, manager.Config{HubURL: "https://duq.example", SignInStart: time.Second, SignInTimeout: 5 * time.Second, Text: 4096})

	offers, _, err := mgr.Search(t.Context(), "")
	if err != nil || len(offers) != 1 || !offers[0].Checked || offers[0].Description != "Docs for public repos" {
		t.Fatalf("Search(\"\") = (%+v, %v)", offers, err)
	}
	// Second search hits cache.
	filtered, _, err := mgr.Search(t.Context(), "unrelated")
	if err != nil || len(filtered) != 1 || calls != 1 {
		t.Fatalf("Search(\"unrelated\") = (%+v, %v, calls=%d)", filtered, err, calls)
	}

	out, err := mgr.Connect(t.Context(), "deepwiki")
	if err != nil || out.Connector.Description != "Docs for public repos" {
		t.Fatalf("Connect = (%+v, %v)", out, err)
	}
}
