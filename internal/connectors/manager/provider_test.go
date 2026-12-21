package manager_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

func TestTheManagingToolsCarryTheirMarks(t *testing.T) {
	t.Parallel()

	list, err := manager.NewProvider(newFixture(t).manager).List(t.Context())

	marked := make([]string, 0, len(list))
	for _, tool := range list {
		if tool.Name = strings.TrimPrefix(tool.Name, "connectors_"); tool.Consequences {
			tool.Name += "!"
		}
		var schema map[string]any
		if tool.Description == "" || json.Unmarshal(tool.InputSchema, &schema) != nil || schema["type"] != "object" {
			t.Errorf("%s has the description %q and the schema %s, want both", tool.Name, tool.Description, tool.InputSchema)
		}
		marked = append(marked, tool.Name)
	}
	if want := []string{"search", "list", "connect!", "set_tools!", "refresh", "remove!"}; err != nil || !slices.Equal(marked, want) {
		t.Fatalf("List returned %v, %v; want %v, ! marking consequences", marked, err, want)
	}
}

func TestTheProviderKeepsTheContract(t *testing.T) {
	t.Parallel()
	toolstest.Contract(t, func(t *testing.T) tools.Provider {
		t.Helper()
		return manager.NewProvider(newFixture(t).manager)
	})
}

func TestTheListHoldsWhatIsKeptWithoutTheToolsThatAreOff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "b", connectors.Free, "x", "y")
	if err := f.store.SetState(t.Context(), "b", []string{"y"}, connectors.Off); err != nil {
		t.Fatal(err)
	}
	f.keep(t, "a", connectors.Asks, "z.1")

	list, err := manager.NewProvider(f.manager).List(t.Context())

	if err != nil || len(list) != 8 {
		t.Fatalf("List returned %d tools, %v; want the six managing tools and two", len(list), err)
	}
	want := []tools.Tool{
		{Name: "a_z_1", Description: "Does z.1", InputSchema: json.RawMessage(`{"type":"object"}`), Consequences: true, Deferred: true, Group: "a"},
		{Name: "b_x", Description: "Does x", InputSchema: json.RawMessage(`{"type":"object"}`), Deferred: true, Group: "b"},
	}
	for i := range list {
		list[i].Card = nil
	}
	if !reflect.DeepEqual(list[6:], want) {
		t.Fatalf("after the managing tools List returned %+v, want %+v", list[6:], want)
	}
}

func TestACallGoesToTheServerUnderTheToolsOwnName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "z.1")
	if err := f.secrets.Put(t.Context(), "connector/a", `{"X-Key":"k"}`); err != nil {
		t.Fatal(err)
	}
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Result: tools.Result{Content: "done"}})

	got, err := manager.NewProvider(f.manager).Call(t.Context(), "a_z_1", json.RawMessage(`{"q":1}`))

	asked := f.servers.Requests("https://a.test/mcp")
	if err != nil || got != (tools.Result{Content: "done"}) || len(asked) != 1 || asked[0].Tool != "z.1" ||
		string(asked[0].Arguments) != `{"q":1}` || asked[0].Server.Headers["X-Key"] != "k" {
		t.Fatalf("Call returned %+v, %v, and the server was asked %+v; want the server's text for z.1 with {\"q\":1} and X-Key: k", got, err, asked)
	}
}

func TestAConstantRequiredHeaderIsSentAsDeclared(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example/docs", "https://docs.example/mcp", connectors.Header{Name: "X-Version", Value: "2", Required: true}))
	f.servers.Serve("https://docs.example/mcp", connectorstest.Server{Tools: definitions("find")})

	must(t)(f.manager.Connect(t.Context(), "io.example/docs"))
	_, err := manager.NewProvider(f.manager).Call(t.Context(), "docs_find", json.RawMessage(`{}`))

	asked := f.servers.Requests("https://docs.example/mcp")
	if err != nil || len(asked) != 2 || asked[0].Server.Headers["X-Version"] != "2" || asked[1].Server.Headers["X-Version"] != "2" {
		t.Fatalf("Call returned %v, and the server was asked %+v; want the reading of the tools and the call with X-Version: 2", err, asked)
	}
}

func TestPipelineANameThatIsNoToolIsAnErrorResult(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "z")

	got, err := manager.NewProvider(f.manager).Call(t.Context(), "a_y", json.RawMessage(`{}`))

	if want := tools.UnknownTool("a_y"); err != nil || got != want {
		t.Fatalf("Call returned %+v, %v; want %+v", got, err, want)
	}
}

func TestACallOfAServerThatFailsOrAnswersTooMuchIsAnErrorResult(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "z")
	f.keep(t, "b", connectors.Free, "z")
	f.servers.Serve("https://b.test/mcp", connectorstest.Server{Err: fmt.Errorf("answered with more than 1000 bytes: %w", connectors.ErrTooLarge)})
	p := manager.NewProvider(f.manager)

	failed, err := p.Call(t.Context(), "a_z", json.RawMessage(`{}`))
	large, errLarge := p.Call(t.Context(), "b_z", json.RawMessage(`{}`))

	if want := (tools.Result{Content: "Title of a did not answer: no server at https://a.test/mcp", IsError: true}); err != nil || failed != want {
		t.Fatalf("the call of a failing server returned %+v, %v; want %+v", failed, err, want)
	}
	want := tools.Result{Content: "Title of b answered with more than 1000 bytes: the answer is longer than Duq reads", IsError: true}
	if errLarge != nil || large != want {
		t.Fatalf("the call of a server past the bound returned %+v, %v; want %+v", large, errLarge, want)
	}
}

func TestTheManagingToolsRunTheActions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	p := manager.NewProvider(f.manager)
	for _, c := range []struct{ tool, arguments, want string }{
		{"connectors_search", `{"query":""}`, shippedLines},
		{"connectors_connect", `{"server":"https://srv.test/mcp"}`, "srv.test is connected as srv-test with 1 tools: find.\nEvery tool asks the owner before it runs."},
		{"connectors_set_tools", `{"connector":"srv-test","tools":["find"],"state":"free"}`, "srv.test: 1 tools set to free."},
		{"connectors_refresh", `{"connector":"srv-test"}`, "srv.test: new none; changed none; gone none."},
		{"connectors_list", `{}`, "srv-test — srv.test, https://srv.test/mcp\n  find: free"},
		{"connectors_remove", `{"connector":"srv-test"}`, "srv.test is removed."},
	} {
		arguments := json.RawMessage(c.arguments)
		if c.tool == "connectors_connect" {
			_, arguments, _ = card(t, p, c.tool, c.arguments)
		}
		if got, err := p.Call(t.Context(), c.tool, arguments); err != nil || got != (tools.Result{Content: c.want}) {
			t.Fatalf("%s returned %+v, %v; want %q", c.tool, got, err, c.want)
		}
	}
}

func TestACallWithWrongArgumentsDoesNothingAndNamesThem(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := manager.NewProvider(f.manager)
	for arguments, named := range map[string]string{
		`{"name":"context7"}`: `"name"`,
		`{"server":""}`:       "minLength",
		`["context7"]`:        "type",
	} {
		if text, frozen, refused := card(t, p, "connectors_connect", arguments); !strings.HasPrefix(refused, "connectors_connect: ") ||
			!strings.Contains(refused, named) || text != "" || frozen != nil {
			t.Errorf("the card of connectors_connect with %s is %q, %s, refused %q; want the refusal naming %s", arguments, text, frozen, refused, named)
		}
	}
	if f.registry.Asked != 0 {
		t.Fatalf("the registry was asked %d requests, want none", f.registry.Asked)
	}
	f.expectNoConnectors(t)
}

func TestAManagingToolRefusesAnArgumentItDoesNotTake(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "notion", connectors.Asks, "x")
	p := manager.NewProvider(f.manager)
	for _, c := range []struct{ name, arguments, named string }{
		{"connectors_remove", `{"connector":"notion","force":true}`, `"force"`},
		{"connectors_remove", `{"connector":""}`, "minLength"},
		{"connectors_remove", `[]`, "type"},
		{"connectors_set_tools", `{"connector":"notion","tools":["x"]}`, `"state"`},
		{"connectors_list", `{"server":"context7"}`, `"server"`},
	} {
		got, err := p.Call(t.Context(), c.name, json.RawMessage(c.arguments))
		if err != nil || !got.IsError || !strings.HasPrefix(got.Content, c.name+": ") || !strings.Contains(got.Content, c.named) {
			t.Errorf("%s with %s returned %+v, %v; want an error result naming %s", c.name, c.arguments, got, err, c.named)
		}
	}
	if states := f.states(t, "notion"); states["x"] != connectors.Asks {
		t.Fatalf("the tools are %v, want x still asks", states)
	}
}

// card returns the card, the frozen arguments and the refusal of a call of the tool name of p with the arguments.
func card(t *testing.T, p *manager.Provider, name, arguments string) (string, json.RawMessage, string) {
	t.Helper()
	list, err := p.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(tool tools.Tool) bool { return tool.Name == name })
	if i < 0 || list[i].Card == nil {
		t.Fatalf("the provider has no card of %s", name)
	}
	text, frozen, refused, err := list[i].Card(t.Context(), json.RawMessage(arguments))
	if err != nil {
		t.Fatal(err)
	}
	return text, frozen, refused
}

func TestTheCardOfAConnectionIsTheResolvedServer(t *testing.T) {
	t.Parallel()
	notes := entry("io.example/notes", "https://notes.example/mcp", connectors.Header{Name: "Authorization", Description: "The token", Required: true})
	notes.Title = "Notes"
	f := newFixture(t, notes)
	p := manager.NewProvider(f.manager)

	text, frozen, _ := card(t, p, "connectors_connect", `{"server":"io.example/notes"}`)
	notes.Remotes[0].URL = "https://other.example/mcp"
	f.registry.Entries = []connectors.Entry{notes}
	got, err := p.Call(t.Context(), "connectors_connect", frozen)

	if want := "Connect Notes — https://notes.example/mcp (streamable-http)\nAsks for: Authorization"; text != want {
		t.Fatalf("the card is %q, want %q", text, want)
	}
	if want := `{"connector":{"name":"notes","title":"Notes","url":"https://notes.example/mcp","transport":"streamable-http",` +
		`"headers":[{"name":"Authorization","description":"The token","value":"","required":true}]}}`; string(frozen) != want {
		t.Fatalf("the frozen arguments are %s, want %s", frozen, want)
	}
	if err != nil || !strings.HasPrefix(got.Content, "Notes needs a key: The token.") {
		t.Fatalf("the approved call returned %+v, %v; want the key asked for", got, err)
	}
	if c, err := f.store.Get(t.Context(), "notes"); err != nil || c.URL != "https://notes.example/mcp" {
		t.Fatalf("the kept connector is %+v, %v; want the one at https://notes.example/mcp", c, err)
	}
}

func TestAnAddressIsConnectedOverTheTransportItsPathNames(t *testing.T) {
	t.Parallel()
	for address, transport := range map[string]string{
		"https://srv.test/sse": connectors.SSE,
		"https://srv.test/mcp": connectors.StreamableHTTP,
	} {
		f := newFixture(t)
		f.servers.Serve(address, connectorstest.Server{Tools: definitions("find")})
		p := manager.NewProvider(f.manager)

		text, frozen, _ := card(t, p, "connectors_connect", `{"server":"`+address+`"}`)
		if _, err := p.Call(t.Context(), "connectors_connect", frozen); err != nil {
			t.Fatal(err)
		}

		if want := "Connect srv.test — " + address + " (" + transport + ")"; text != want {
			t.Errorf("the card is %q, want %q", text, want)
		}
		if asked := f.servers.Requests(address); len(asked) != 1 || asked[0].Server.Transport != transport {
			t.Errorf("the server at %s was asked %+v, want its tools over %s", address, asked, transport)
		}
	}
}

func TestAnApprovedConnectionOfAConnectorRemovedSinceItsCardReadsItsTools(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "find")
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	p := manager.NewProvider(f.manager)
	_, frozen, _ := card(t, p, "connectors_connect", `{"server":"srv"}`)
	must(t)(f.manager.Remove(t.Context(), "srv"))

	got, err := p.Call(t.Context(), "connectors_connect", frozen)

	if want := "Title of srv is connected as srv with 1 tools: find.\nEvery tool asks the owner before it runs."; err != nil || got.Content != want {
		t.Fatalf("the approved call returned %+v, %v; want %q", got, err, want)
	}
}

func TestAllToolsAreNamedOnTheCard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a", "b")
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("a", "b", "c")})
	p := manager.NewProvider(f.manager)

	text, frozen, _ := card(t, p, "connectors_set_tools", `{"connector":"srv","state":"free"}`)
	must(t)(f.manager.Refresh(t.Context(), "srv"))
	got, err := p.Call(t.Context(), "connectors_set_tools", frozen)

	if want := `{"connector":"srv","tools":["a","b"],"state":"free"}`; string(frozen) != want || !strings.HasPrefix(text, "Set how tools") {
		t.Fatalf("the card is %q with the arguments %s, want the tool's description with %s", text, frozen, want)
	}
	if err != nil || got.Content != "Title of srv: 2 tools set to free." {
		t.Fatalf("the approved call returned %+v, %v", got, err)
	}
	if want := map[string]connectors.State{"a": connectors.Free, "b": connectors.Free, "c": connectors.Asks}; !reflect.DeepEqual(f.states(t, "srv"), want) {
		t.Fatalf("the states are %v, want %v", f.states(t, "srv"), want)
	}
}

func TestTheCardOfSettingTheToolsOfAServerThatIsNotConnectedRefuses(t *testing.T) {
	t.Parallel()

	text, frozen, refused := card(t, manager.NewProvider(newFixture(t).manager), "connectors_set_tools", `{"connector":"absent","state":"free"}`)

	if refused != "No MCP server is connected as absent." || text != "" || frozen != nil {
		t.Fatalf("the card is %q with the arguments %s, refused %q; want the refusal without arguments", text, frozen, refused)
	}
}

func TestAServersDescriptionDoesNotFillTheCard(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, first, want string }{
		{"between words", strings.Repeat("identify ", 40), strings.TrimSpace(strings.Repeat("identify ", 22)) + "…"},
		{"one word", strings.Repeat("é", 300), strings.Repeat("é", 200) + "…"},
		{"whole", strings.Repeat("é", 200), strings.Repeat("é", 200)},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.add(t, connectors.Connector{Name: "srv", Title: "Notes", URL: "https://notes.example/mcp", Transport: connectors.StreamableHTTP})
			if err := f.store.ReplaceTools(t.Context(), "srv", func([]connectors.Tool) []connectors.Tool {
				return []connectors.Tool{{
					Name: "x", Description: c.first + "\nSecond line.\nThird line.", InputSchema: json.RawMessage(`{"type":"object"}`), State: connectors.Asks,
				}}
			}); err != nil {
				t.Fatal(err)
			}

			text, frozen, _ := card(t, manager.NewProvider(f.manager), "srv_x", `{"q":1}`)

			if want := "Notes (notes.example): x\n" + c.want; text != want || string(frozen) != `{"q":1}` {
				t.Fatalf("the card is %q with the arguments %s, want %q with {\"q\":1}", text, frozen, want)
			}
		})
	}
}
