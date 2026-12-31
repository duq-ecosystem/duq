package manager_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Pipeline: The button opens the server in the client
func TestPipelineSendClientButtonForKeyAndSignIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	type sent struct{ text, label, path string }
	var got []sent
	m := manager.New(manager.Dependencies{
		Store:     f.store,
		Decisions: f.store,
		Servers:   f.servers,
		Registry:  f.registry,
		Catalog: func(context.Context) ([]connectors.Connector, error) {
			return []connectors.Connector{{
				Name:        "keyed",
				Title:       "Keyed",
				Description: "Keyed server",
				URL:         "https://keyed.test/mcp",
				Transport:   connectors.StreamableHTTP,
				Headers:     []connectors.Header{{Name: "Authorization", Description: "API key", Required: true}},
			}}, nil
		},
		Keys:    f.secrets,
		SignIns: f.signIns,
		Return:  f.ret,
		Notify:  func(context.Context, string) {},
		SendClient: func(_ context.Context, text, label, path string) {
			got = append(got, sent{text: text, label: label, path: path})
		},
	}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})

	list, err := provider(t, m).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var connectTool tools.Tool
	for _, tl := range list {
		if tl.Name == "connectors_connect" {
			connectTool = tl
			break
		}
	}
	_, frozen, refusal, err := connectTool.Card(t.Context(), json.RawMessage(`{"server":"keyed"}`))
	if err != nil || refusal != "" {
		t.Fatalf("Card = (%q, %v)", refusal, err)
	}
	res, err := connectTool.Call(t.Context(), frozen)
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "Keyed needs a key. Duq showed the owner where to give it." {
		t.Fatalf("tool result = %q, want %q", res.Content, "Keyed needs a key. Duq showed the owner where to give it.")
	}
	want := []sent{{text: "Keyed needs a key: API key", label: "Open Duq", path: "/#/connectors/keyed"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SendClient = %+v, want %+v", got, want)
	}

	// Pipeline: A sign-in is shown with the button
	got = nil
	f.servers.Serve("https://auth.test/mcp", connectorstest.Server{
		Tools:   []connectors.Definition{{Name: "ping"}},
		Failure: refused,
	})
	_, replied, err := called(t, named(t, m, "connect"), []string{"https://auth.test/mcp"})
	if err != nil || len(replied) != 1 || !strings.Contains(replied[0], "asks for a sign-in") {
		t.Fatalf("connect output = (%v, %v)", replied, err)
	}
	if len(got) != 1 || got[0].label != "Open Duq" || got[0].path != "/#/connectors/auth-test" {
		t.Fatalf("SendClient for sign-in = %+v", got)
	}
}
