package manager_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// marks returns the names of the tools and whether each has consequences.
func marks(list []tools.Tool) ([]string, map[string]bool) {
	names := make([]string, 0, len(list))
	consequences := map[string]bool{}
	for _, tool := range list {
		names = append(names, tool.Name)
		consequences[tool.Name] = tool.Consequences
	}
	return names, consequences
}

func TestTheManagingToolsCarryTheirMarks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	list, err := manager.NewProvider(f.manager).List(t.Context())

	names, consequences := marks(list)
	want := []string{"connectors_search", "connectors_list", "connectors_connect", "connectors_set_tools",
		"connectors_refresh", "connectors_remove"}
	if err != nil || !slices.Equal(names, want) {
		t.Fatalf("List returned %v, %v; want %v", names, err, want)
	}
	for _, name := range want {
		marked := name == "connectors_connect" || name == "connectors_set_tools" || name == "connectors_remove"
		if consequences[name] != marked {
			t.Errorf("%s has consequences %v, want %v", name, consequences[name], marked)
		}
	}
	for _, tool := range list {
		var schema map[string]any
		if tool.Description == "" || json.Unmarshal(tool.InputSchema, &schema) != nil || schema["type"] != "object" {
			t.Errorf("%s has the description %q and the schema %s, want both", tool.Name, tool.Description, tool.InputSchema)
		}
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
		{Name: "a_z_1", Description: "Does z.1", InputSchema: json.RawMessage(`{"type":"object"}`), Consequences: true,
			Deferred: true, Group: "a"},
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
	var arguments json.RawMessage
	f.serve("a.test").AddTool(sdkTool("z.1", "Does z.1"),
		func(_ context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			arguments = req.Params.Arguments
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "done"}}}, nil
		})

	got, err := manager.NewProvider(f.manager).Call(t.Context(), "a_z_1", json.RawMessage(`{"q":1}`))

	if err != nil || got != (tools.Result{Content: "done"}) {
		t.Fatalf("Call returned %+v, %v; want the server's text", got, err)
	}
	if string(arguments) != `{"q":1}` {
		t.Fatalf("the server was given %s, want {\"q\":1}", arguments)
	}
	for _, r := range f.hosts.requests("a.test") {
		if r.Header.Get("X-Key") != "k" {
			t.Fatalf("a request to the server had the headers %v, want X-Key: k", r.Header)
		}
	}
}

func TestAConstantRequiredHeaderIsSentAsDeclared(t *testing.T) {
	t.Parallel()
	f := newFixture(t, registryEntry("io.example/docs", `[{"type":"streamable-http","url":"https://docs.example/mcp",`+
		`"headers":[{"name":"X-Version","description":"The version","isRequired":true,"value":"2"}]}]`))
	f.serve("docs.example").AddTool(sdkTool("find", "Finds"),
		func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "found"}}}, nil
		})
	expectVersion := func(when string, from int) int {
		t.Helper()
		asked := f.hosts.requests("docs.example")
		if len(asked) == from {
			t.Fatalf("the server was asked nothing %s", when)
		}
		for _, r := range asked[from:] {
			if r.Header.Get("X-Version") != "2" {
				t.Fatalf("a request to the server %s had the headers %v, want X-Version: 2", when, r.Header)
			}
		}
		return len(asked)
	}

	connected := must(t)(f.manager.Connect(t.Context(), "io.example/docs"))
	read := expectVersion("when its tools were read", 0)
	got, err := manager.NewProvider(f.manager).Call(t.Context(), "docs_find", json.RawMessage(`{}`))
	expectVersion("when the tool was called", read)

	if want := "Title of io.example/docs is connected as docs with 1 tools: find.\nEvery tool asks the owner before it runs."; connected != want {
		t.Fatalf("Connect returned %q, want %q", connected, want)
	}
	if err != nil || got != (tools.Result{Content: "found"}) {
		t.Fatalf("Call returned %+v, %v; want the server's text", got, err)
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

func TestACallOfAServerThatFailsIsAnErrorResult(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "z.1")

	got, err := manager.NewProvider(f.manager).Call(t.Context(), "a_z_1", json.RawMessage(`{}`))

	if err != nil || !got.IsError || !strings.HasPrefix(got.Content, "Title of a did not answer: ") {
		t.Fatalf("Call returned %+v, %v; want an error result that names the server", got, err)
	}
}

func TestAResponsePastTheBoundFailsTheCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "z")
	f.serve("a.test").AddTool(sdkTool("z", "Does z"),
		func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: strings.Repeat("z", 1000)}}}, nil
		})

	got, err := manager.NewProvider(f.bounded(t, 200, 16384, 1000)).Call(t.Context(), "a_z", json.RawMessage(`{}`))

	if want := (tools.Result{Content: "Title of a answered with more than 1000 bytes", IsError: true}); err != nil || got != want {
		t.Fatalf("Call returned %+v, %v; want %+v", got, err, want)
	}
}

func TestTheManagingToolsRunTheActions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.connectAllFeaturedBut(t)
	f.serve("srv.test", sdkTool("find", "Finds"))
	p := manager.NewProvider(f.manager)
	for _, c := range []struct{ tool, arguments, want string }{
		{"connectors_search", `{"query":""}`, `Nothing found for "".`},
		{"connectors_connect", `{"server":"https://srv.test/mcp"}`, "srv.test is connected as srv-test with 1 tools: find.\nEvery tool asks the owner before it runs."},
		{"connectors_set_tools", `{"connector":"srv-test","tools":["find"],"state":"free"}`, "srv.test: 1 tools set to free."},
		{"connectors_refresh", `{"connector":"srv-test"}`, "srv.test: new none; changed none; gone none."},
		{"connectors_remove", `{"connector":"srv-test"}`, "srv.test is removed."},
		{"connectors_list", `{}`, "cloudflare-docs — Cloudflare Docs, https://docs.mcp.cloudflare.com/mcp"},
	} {
		arguments := json.RawMessage(c.arguments)
		if c.tool == "connectors_connect" {
			_, arguments, _ = card(t, p, c.tool, c.arguments)
		}
		got, err := p.Call(t.Context(), c.tool, arguments)
		if err != nil || got.IsError || !strings.HasPrefix(got.Content, c.want) {
			t.Fatalf("%s returned %+v, %v; want %q", c.tool, got, err, c.want)
		}
	}
}

func TestNoConnectorIsNamedConnectors(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("connectors", sdkTool("find", "Finds"))

	got := must(t)(f.manager.Connect(t.Context(), "https://connectors/mcp"))

	if !strings.HasPrefix(got, "connectors is connected as connectors-mcp with ") {
		t.Fatalf("Connect returned %q", got)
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
	if asked := f.hosts.requests(registryHost); len(asked) != 0 {
		t.Fatalf("the registry was asked %d requests, want none", len(asked))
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
	notes := strings.Replace(registryEntry("io.example/notes", `[{"type":"streamable-http","url":"https://notes.example/mcp",`+
		`"headers":[{"name":"Authorization","description":"The token","isRequired":true}]}]`), "Title of io.example/notes", "Notes", 1)
	f := newFixture(t, notes)
	p := manager.NewProvider(f.manager)

	text, frozen, _ := card(t, p, "connectors_connect", `{"server":"io.example/notes"}`)
	f.hosts.handlers[registryHost] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, err := w.Write([]byte(strings.Replace(notes, "notes.example", "other.example", 1)))
		if err != nil {
			t.Error(err)
		}
	})
	got, err := p.Call(t.Context(), "connectors_connect", frozen)

	if want := "Connect Notes — https://notes.example/mcp (streamable-http)\nAsks for: Authorization"; text != want {
		t.Fatalf("the card is %q, want %q", text, want)
	}
	if err != nil || !strings.HasPrefix(got.Content, "Notes needs a key: The token.") {
		t.Fatalf("the approved call returned %+v, %v; want the key asked for", got, err)
	}
	if c, err := f.store.Get(t.Context(), "notes"); err != nil || c.URL != "https://notes.example/mcp" {
		t.Fatalf("the kept connector is %+v, %v; want the one at https://notes.example/mcp", c, err)
	}
}

func TestAllToolsAreNamedOnTheCard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a", "b")
	f.serve("srv.test", sdkTool("a", "Does a"), sdkTool("b", "Does b"), sdkTool("c", "Does c"))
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

func TestAServersDescriptionDoesNotFillTheCard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := f.store.Add(t.Context(), connectors.Connector{
		Name: "srv", Title: "Notes", URL: "https://notes.example/mcp", Transport: "streamable-http",
	}); err != nil {
		t.Fatal(err)
	}
	first := strings.Repeat("é", 300)
	if err := f.store.SetTools(t.Context(), "srv", []connectors.Tool{{
		Name: "x", Description: first + "\nSecond line.\nThird line.", InputSchema: json.RawMessage(`{"type":"object"}`), State: connectors.Asks,
	}}); err != nil {
		t.Fatal(err)
	}

	text, frozen, _ := card(t, manager.NewProvider(f.manager), "srv_x", `{"q":1}`)

	if want := "Notes (notes.example): x\n" + first[:400]; text != want || string(frozen) != `{"q":1}` {
		t.Fatalf("the card is %q with the arguments %s, want %q with {\"q\":1}", text, frozen, want)
	}
}
