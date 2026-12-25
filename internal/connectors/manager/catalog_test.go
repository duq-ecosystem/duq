package manager_test

import (
	"context"
	"errors"
	"strings"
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
	// Second search asks the hub again.
	filtered, _, err := mgr.Search(t.Context(), "unrelated")
	if err != nil || len(filtered) != 1 || calls != 2 {
		t.Fatalf("Search(\"unrelated\") = (%+v, %v, calls=%d)", filtered, err, calls)
	}

	out, err := mgr.Connect(t.Context(), "deepwiki")
	if err != nil || out.Connector.Description != "Docs for public repos" {
		t.Fatalf("Connect = (%+v, %v)", out, err)
	}
}

func TestPipelineTheCatalogueIsOfTheHubAtThatMoment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find")})
	listed := []connectors.Connector{{Name: "own", Title: "Own", Description: "Notes", URL: "https://own.test/mcp", Transport: connectors.StreamableHTTP}}
	var failure error
	m := manager.New(manager.Dependencies{
		Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry, Keys: f.secrets, SignIns: f.signIns, Return: f.ret,
		Notify:  func(context.Context, string) {},
		Catalog: func(context.Context) ([]connectors.Connector, error) { return listed, failure },
	}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
	search := func(want string) {
		t.Helper()
		if got, err := manager.SearchText(t.Context(), m, ""); err != nil || got != want {
			t.Errorf("Search() = %q, %v; want %q, nil", got, err, want)
		}
	}

	search("own — Own: Notes")
	listed = nil
	search(`Nothing found for "".`)

	failure = errors.New("the hub catalog answered 503")
	search("The catalogue did not answer: the hub catalog answered 503")
	var refusal connectors.ActionRefusalError
	if _, err := m.Connect(t.Context(), "own"); !errors.As(err, &refusal) || refusal.Text != "own did not connect: the catalogue did not answer: the hub catalog answered 503" {
		t.Errorf("Connect(own) without the hub = %v; want the refusal with its cause", err)
	}
	if got, err := manager.ConnectText(t.Context(), m, link); err != nil || !strings.HasPrefix(got, "srv.test is connected as srv-test") {
		t.Errorf("Connect() of a link without the hub = %q, %v; want the text of the connection, nil", got, err)
	}
}
