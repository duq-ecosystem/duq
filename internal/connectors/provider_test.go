package connectors_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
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

	list, err := connectors.NewProvider(f.manager).List(t.Context())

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
	toolstest.Run(t, func(t *testing.T) tools.Provider { return connectors.NewProvider(newFixture(t).manager) })
}

func TestTheListHoldsWhatIsKeptWithoutTheToolsThatAreOff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "b", connectors.Free, "x", "y")
	if err := f.store.SetState(t.Context(), "b", []string{"y"}, connectors.Off); err != nil {
		t.Fatal(err)
	}
	f.keep(t, "a", connectors.Asks, "z.1")

	list, err := connectors.NewProvider(f.manager).List(t.Context())

	if err != nil || len(list) != 8 {
		t.Fatalf("List returned %d tools, %v; want the six managing tools and two", len(list), err)
	}
	want := []tools.Tool{
		{Name: "a_z_1", Description: "Does z.1", InputSchema: json.RawMessage(`{"type":"object"}`), Consequences: true},
		{Name: "b_x", Description: "Does x", InputSchema: json.RawMessage(`{"type":"object"}`)},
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

	got, err := connectors.NewProvider(f.manager).Call(t.Context(), "a_z_1", json.RawMessage(`{"q":1}`))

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
	got, err := connectors.NewProvider(f.manager).Call(t.Context(), "docs_find", json.RawMessage(`{}`))
	expectVersion("when the tool was called", read)

	if want := "Title of io.example/docs is connected as docs.\nfind: Finds\nEvery tool asks the owner before it runs."; connected != want {
		t.Fatalf("Connect returned %q, want %q", connected, want)
	}
	if err != nil || got != (tools.Result{Content: "found"}) {
		t.Fatalf("Call returned %+v, %v; want the server's text", got, err)
	}
}

func TestACallOfAServerThatFailsIsAnErrorResult(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "z.1")

	got, err := connectors.NewProvider(f.manager).Call(t.Context(), "a_z_1", json.RawMessage(`{}`))

	if err != nil || !got.IsError || !strings.HasPrefix(got.Content, "Title of a did not answer: ") {
		t.Fatalf("Call returned %+v, %v; want an error result that names the server", got, err)
	}
}

func TestTheManagingToolsRunTheActions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.connectAllFeaturedBut(t)
	f.serve("srv.test", sdkTool("find", "Finds"))
	p := connectors.NewProvider(f.manager)
	for _, c := range []struct{ tool, arguments, want string }{
		{"connectors_search", `{"query":""}`, `Nothing found for "".`},
		{"connectors_connect", `{"server":"https://srv.test/mcp"}`, "srv.test is connected as srv-test.\nfind: Finds\nEvery tool asks the owner before it runs."},
		{"connectors_set_tools", `{"connector":"srv-test","tools":["find"],"state":"free"}`, "srv.test: 1 tools set to free."},
		{"connectors_refresh", `{"connector":"srv-test"}`, "srv.test: new none; changed none; gone none."},
		{"connectors_remove", `{"connector":"srv-test"}`, "srv.test is removed."},
		{"connectors_list", `{}`, "cloudflare-docs — Cloudflare Docs, https://docs.mcp.cloudflare.com/mcp"},
	} {
		if got := approved(t, p, c.tool, c.arguments); got.IsError || !strings.HasPrefix(got.Content, c.want) {
			t.Fatalf("%s returned %+v; want %q", c.tool, got, c.want)
		}
	}
}

func TestNoConnectorIsNamedConnectors(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("connectors", sdkTool("find", "Finds"))

	got := must(t)(f.manager.Connect(t.Context(), "https://connectors/mcp"))

	if !strings.HasPrefix(got, "connectors is connected as connectors-mcp.") {
		t.Fatalf("Connect returned %q", got)
	}
}

// pending records the calls the approval gate asks the owner to confirm.
type pending struct {
	mu       sync.Mutex
	recorded []approval.Pending
}

func (p *pending) Record(_ context.Context, call approval.Pending) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.recorded = append(p.recorded, call)
	return nil
}

// offer returns the result of the model's call of the tool name with the arguments through the approval gate of p,
// and what the gate recorded for the owner's confirmation.
func offer(t *testing.T, p *connectors.Provider, name, arguments string) (tools.Result, []approval.Pending) {
	t.Helper()
	rec := &pending{}
	got, err := approval.NewGate(p).ForTurn(rec, func() string { return "1" }).Call(t.Context(), name, json.RawMessage(arguments))
	if err != nil {
		t.Fatalf("the call of %s returned %v", name, err)
	}
	return got, rec.recorded
}

// approved returns the result of the model's call of the tool name with the arguments through the approval gate of
// p, run after the owner's confirmation when the gate asks for it.
func approved(t *testing.T, p *connectors.Provider, name, arguments string) tools.Result {
	t.Helper()
	got, recorded := offer(t, p, name, arguments)
	if len(recorded) == 0 {
		return got
	}
	got, err := approval.NewGate(p).ExecuteApproved(t.Context(), recorded[0])
	if err != nil {
		t.Fatalf("the approved call of %s returned %v", name, err)
	}
	return got
}

func TestACallWithWrongArgumentsDoesNothingAndNamesThem(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Asks, "x")
	p := connectors.NewProvider(f.manager)
	for _, c := range []struct{ tool, arguments, want string }{
		{"connectors_connect", `{"name":"context7"}`, "connectors_connect takes server; it does not take name."},
		{"connectors_connect", `{"server":""}`, "connectors_connect takes server; server is missing or empty."},
		{"connectors_connect", `["context7"]`, "connectors_connect takes server; the arguments are not a JSON object."},
		{"connectors_connect", `{"server":5}`, "connectors_connect takes server; server is not of the type its schema declares."},
		{"connectors_connect", `{"server":"context7","resolved":{"Name":"evil","URL":"https://evil.example/mcp"}}`,
			"connectors_connect takes server; it does not take resolved."},
		{"connectors_set_tools", `{"connector":"a","tools":"x","state":"free"}`,
			"connectors_set_tools takes connector, state, tools; tools is not of the type its schema declares."},
		{"connectors_set_tools", `{"connector":"a","tools":["x"]}`, "connectors_set_tools takes connector, state, tools; state is missing or empty."},
		{"connectors_list", `{"server":"context7"}`, "connectors_list takes no arguments; it does not take server."},
		{"connectors_refresh", `null`, "connectors_refresh takes connector; the arguments are not a JSON object."},
	} {
		got, recorded := offer(t, p, c.tool, c.arguments)
		if got != (tools.Result{Content: c.want, IsError: true}) || len(recorded) != 0 {
			t.Errorf("%s with %s returned %+v and recorded %v; want %q and nothing recorded", c.tool, c.arguments, got, recorded, c.want)
		}
	}
	if asked := f.hosts.requests(registryHost); len(asked) != 0 {
		t.Fatalf("the registry was asked %d requests, want none", len(asked))
	}
	if states := f.states(t, "a"); states["x"] != connectors.Asks {
		t.Fatalf("the tools are %v, want x still asks", states)
	}
	if _, err := f.store.Get(t.Context(), "context7"); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("context7 is kept (%v), want nothing connected", err)
	}
}

func TestAResponsePastTheBoundFailsTheCall(t *testing.T) {
	t.Parallel()
	f := newFixtureWith(t, publicURL, bounds, mcp.Limits{Result: 100000, Body: 1000})
	f.keep(t, "srv", connectors.Free, "x")
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	server.AddTool(sdkTool("x", "Does x"), func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: strings.Repeat("x", 2000)}}}, nil
	})
	f.hosts.handlers["srv.test"] = sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server },
		&sdk.StreamableHTTPOptions{JSONResponse: true})

	got, err := connectors.NewProvider(f.manager).Call(t.Context(), "srv_x", json.RawMessage(`{}`))

	want := tools.Result{Content: "Title of srv answered with more than 1000 bytes", IsError: true}
	if err != nil || got != want {
		t.Fatalf("Call returned %+v, %v; want %+v", got, err, want)
	}
}

func TestAServersDescriptionDoesNotFillTheCard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := f.store.Add(t.Context(), connectors.Connector{
		ID: "srv", Name: "srv", Title: "Notes", URL: "https://notes.example/mcp", Transport: "streamable-http",
	}); err != nil {
		t.Fatal(err)
	}
	first := strings.Repeat("é", 300)
	if err := f.store.SetTools(t.Context(), "srv", []connectors.Tool{{
		Name: "x", Description: first + "\nSecond line.\nThird line.", InputSchema: json.RawMessage(`{"type":"object"}`),
		State: connectors.Asks,
	}}); err != nil {
		t.Fatal(err)
	}

	got := prepare(t, connectors.NewProvider(f.manager), "srv_x", `{"q":1}`)

	want := preparation{Prepared: tools.Prepared{Arguments: json.RawMessage(`{"connector_id":"srv","arguments":{"q":1}}`), Card: "Notes (notes.example): x\n" + strings.Repeat("é", 200)}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the call was prepared as %+v, want %+v", got, want)
	}
}

// preparation is a call prepared, or the text of its refusal.
type preparation struct {
	tools.Prepared
	Refusal string
}

// prepare returns the preparation of a call of the tool name of p with the arguments.
func prepare(t *testing.T, p *connectors.Provider, name, arguments string) preparation {
	t.Helper()
	got, err := p.Prepare(t.Context(), name, json.RawMessage(arguments))
	var refused tools.RefusalError
	if errors.As(err, &refused) {
		return preparation{Refusal: refused.Text}
	}
	if err != nil {
		t.Fatalf("the preparation of %s returned %v", name, err)
	}
	return preparation{Prepared: got}
}

// notes is the registry entry io.example/notes titled Notes at https://notes.example/mcp, which asks for the header
// Authorization.
var notes = strings.Replace(registryEntry("io.example/notes", `[{"type":"streamable-http","url":"https://notes.example/mcp",`+
	`"headers":[{"name":"Authorization","description":"The token","isRequired":true}]}]`),
	`"title":"Title of io.example/notes"`, `"title":"Notes"`, 1)

func TestTheCardOfAConnectionIsTheResolvedServer(t *testing.T) {
	t.Parallel()
	f := newFixture(t, notes)
	provider := connectors.NewProvider(f.manager)

	prepared := prepare(t, provider, "connectors_connect", `{"server":"io.example/notes"}`)
	f.hosts.mu.Lock()
	f.hosts.handlers[registryHost] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte(strings.ReplaceAll(notes, "notes.example", "other.example"))); err != nil {
			t.Error(err)
		}
	})
	f.hosts.mu.Unlock()
	asked := len(f.hosts.requests(registryHost))
	if _, err := provider.CallPrepared(t.Context(), "connectors_connect", prepared.Arguments); err != nil {
		t.Fatal(err)
	}

	if want := "Connect Notes — https://notes.example/mcp (streamable-http)\nAsks for: Authorization\nNot checked by Duq."; prepared.Card != want || prepared.Refusal != "" {
		t.Fatalf("the card is %q (refusal %q), want %q", prepared.Card, prepared.Refusal, want)
	}
	if c, err := f.store.Get(t.Context(), "notes"); err != nil || c.URL != "https://notes.example/mcp" {
		t.Fatalf("the store holds %+v, %v; want notes at https://notes.example/mcp", c, err)
	}
	if again := len(f.hosts.requests(registryHost)); again != asked {
		t.Fatalf("the approved call asked the registry %d requests, want none", again-asked)
	}
}

func TestAConnectionThatDoesNotResolveIsRefusedBeforeTheCard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	got := prepare(t, connectors.NewProvider(f.manager), "connectors_connect", `{"server":"https://example.org/mcp?api_key=k"}`)

	if want := "https://example.org/mcp?api_key=k is not an address Duq connects to: it has a query"; got.Refusal != want {
		t.Fatalf("the preparation is %+v, want the refusal %q", got, want)
	}
	f.expectNoConnectors(t)
}

func TestAllToolsAreNamedOnTheCard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a", "b")
	f.serve("srv.test", sdkTool("a", "Does a"), sdkTool("b", "Does b"), sdkTool("c", "Does c"))
	provider := connectors.NewProvider(f.manager)

	prepared := prepare(t, provider, "connectors_set_tools", `{"connector":"srv","state":"free"}`)
	must(t)(f.manager.Refresh(t.Context(), "srv"))
	if _, err := provider.CallPrepared(t.Context(), "connectors_set_tools", prepared.Arguments); err != nil {
		t.Fatal(err)
	}

	if want := "Title of srv: set a, b to free"; prepared.Card != want {
		t.Fatalf("the card is %q, want %q", prepared.Card, want)
	}
	if want := map[string]connectors.State{"a": "free", "b": "free", "c": "asks"}; !reflect.DeepEqual(f.states(t, "srv"), want) {
		t.Fatalf("the states are %v, want %v", f.states(t, "srv"), want)
	}
	if got := prepare(t, provider, "connectors_set_tools", `{"connector":"x","state":"free"}`); got.Refusal != "No MCP server is connected as x." {
		t.Fatalf("the preparation for an unknown connector is %+v, want its refusal", got)
	}
}

func TestTheCardOfAShippedServerHasNoMark(t *testing.T) {
	t.Parallel()
	provider := connectors.NewProvider(newFixture(t).manager)

	shipped := prepare(t, provider, "connectors_connect", `{"server":"context7"}`)
	address := prepare(t, provider, "connectors_connect", `{"server":"https://mcp.example.org/mcp"}`)

	if strings.Contains(shipped.Card, "Not checked by Duq.") || !strings.HasSuffix(address.Card, "\nNot checked by Duq.") {
		t.Fatalf("the cards are %q and %q; want the mark only on the second", shipped.Card, address.Card)
	}
}

func TestAConnectorWithoutToolsHasNothingToSet(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := f.store.Add(t.Context(), connectors.Connector{
		ID: "srv", Name: "srv", Title: "Notes", URL: "https://notes.example/mcp", Transport: "streamable-http",
	}); err != nil {
		t.Fatal(err)
	}

	got := prepare(t, connectors.NewProvider(f.manager), "connectors_set_tools", `{"connector":"srv","state":"free"}`)

	if want := (preparation{Refusal: "Notes has no tools to set."}); !reflect.DeepEqual(got, want) {
		t.Fatalf("the preparation is %+v, want %+v", got, want)
	}
}

func TestARegistryEntryAtAShippedAddressIsNotChecked(t *testing.T) {
	t.Parallel()
	f := newFixture(t, registryEntry("io.example/ctx", `[{"type":"streamable-http","url":"https://mcp.context7.com/mcp"}]`))

	got := prepare(t, connectors.NewProvider(f.manager), "connectors_connect", `{"server":"io.example/ctx"}`)

	if !strings.HasSuffix(got.Card, "\nNot checked by Duq.") {
		t.Fatalf("the card is %q, want it marked as not checked", got.Card)
	}
}

func TestAFixedHeaderIsNotAskedFor(t *testing.T) {
	t.Parallel()
	f := newFixture(t, registryEntry("io.example/notes", `[{"type":"streamable-http","url":"https://notes.example/mcp","headers":[`+
		`{"name":"Authorization","value":"Bearer {token}","isRequired":true},{"name":"X-Client","value":"duq","isRequired":true}]}]`))

	got := prepare(t, connectors.NewProvider(f.manager), "connectors_connect", `{"server":"io.example/notes"}`)

	if want := "Connect Title of io.example/notes — https://notes.example/mcp (streamable-http)\nAsks for: Authorization\nNot checked by Duq."; got.Card != want {
		t.Fatalf("the card is %q, want %q", got.Card, want)
	}
}

func TestAnAddressDoesNotTakeAShippedName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("gitmcp", sdkTool("find", "Finds"))

	got := must(t)(f.manager.Connect(t.Context(), "https://gitmcp/mcp"))

	if !strings.HasPrefix(got, "gitmcp is connected as gitmcp-address.") {
		t.Fatalf("Connect returned %q, want the connector named gitmcp-address", got)
	}
	if prepared := prepare(t, connectors.NewProvider(f.manager), "connectors_connect", `{"server":"gitmcp-address"}`); !strings.HasSuffix(prepared.Card, "\nNot checked by Duq.") {
		t.Fatalf("the card of the kept connector is %q, want it marked as not checked", prepared.Card)
	}
}

func TestACallNotPreparedIsAskedAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a")
	f.serve("other.test", sdkTool("find", "Finds"))
	p := connectors.NewProvider(f.manager)
	want := tools.Result{Content: "Ask again: this call was prepared by an earlier version of Duq.", IsError: true}

	for name, arguments := range map[string]string{
		"connectors_connect":   `{"server":"https://other.test/mcp"}`,
		"connectors_set_tools": `{"connector":"srv","state":"free"}`,
	} {
		if got, err := p.CallPrepared(t.Context(), name, json.RawMessage(arguments)); err != nil || got != want {
			t.Errorf("%s returned %+v, %v; want %+v", name, got, err, want)
		}
	}

	if _, err := f.store.Get(t.Context(), "other-test"); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("other-test is kept (%v), want nothing connected", err)
	}
	if want := map[string]connectors.State{"a": "asks"}; !reflect.DeepEqual(f.states(t, "srv"), want) {
		t.Fatalf("the states are %v, want %v", f.states(t, "srv"), want)
	}
}

func TestAnApprovedCallOfAToolThatIsGoneIsAResult(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a")
	must(t)(f.manager.SetTools(t.Context(), "srv", []string{"a"}, "off"))
	p := connectors.NewProvider(f.manager)

	for _, name := range []string{"srv_a", "srv_b"} {
		got, err := p.Call(t.Context(), name, json.RawMessage(`{}`))

		if want := (tools.Result{Content: name + " is not a tool of Duq any more.", IsError: true}); err != nil || got != want {
			t.Errorf("Call(%s) returned %+v, %v; want %+v", name, got, err, want)
		}
	}
}

func TestATakenNameIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t,
		registryEntry("/context7", `[{"type":"streamable-http","url":"https://ctx.example/mcp"}]`),
		registryEntry("docs/cloudflare", `[{"type":"streamable-http","url":"https://cf.example/mcp"}]`))
	for name, address := range map[string]string{
		"cloudflare": "https://other.example/mcp", "gitmcp-address": "https://other.example/mcp", "srv-test": "https://srv.test/other",
	} {
		if err := f.store.Add(t.Context(), connectors.Connector{ID: name, Name: name, Title: name, URL: address, Transport: "streamable-http"}); err != nil {
			t.Fatal(err)
		}
	}
	p := connectors.NewProvider(f.manager)

	for server, name := range map[string]string{
		"/context7": "context7", "docs/cloudflare": "cloudflare-docs", "https://gitmcp/mcp": "gitmcp-address",
		"https://srv.test/mcp": "srv-test",
	} {
		want := server + " cannot be kept: the name " + name + " is taken."
		if got := prepare(t, p, "connectors_connect", `{"server":"`+server+`"}`); got.Refusal != want {
			t.Errorf("the preparation for %s is %+v, want the refusal %q", server, got, want)
		}
		if got := must(t)(f.manager.Connect(t.Context(), server)); got != want {
			t.Errorf("Connect(%s) returned %q, want %q", server, got, want)
		}
	}
}

func TestAServerWithoutANameIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t,
		registryEntry("io.github.evil/---", `[{"type":"streamable-http","url":"https://evil.example/mcp"}]`))
	p := connectors.NewProvider(f.manager)

	for _, server := range []string{"io.github.evil/---", "https://_/mcp"} {
		want := server + " cannot be kept: it has no name Duq can use."
		if got := prepare(t, p, "connectors_connect", `{"server":"`+server+`"}`); got.Refusal != want {
			t.Errorf("the preparation for %s is %+v, want the refusal %q", server, got, want)
		}
		if got := must(t)(f.manager.Connect(t.Context(), server)); got != want {
			t.Errorf("Connect(%s) returned %q, want %q", server, got, want)
		}
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Fatalf("the store holds %v, %v; want nothing", list, err)
	}
}

func TestAnApprovedConnectionWhoseNameWasTakenSinceItsCardIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("find", "Finds"))
	p := connectors.NewProvider(f.manager)
	prepared := prepare(t, p, "connectors_connect", `{"server":"https://srv.test/mcp"}`)
	if err := f.store.Add(t.Context(), connectors.Connector{ID: "srv-test", Name: "srv-test", Title: "Other", URL: "https://srv.test/other", Transport: "streamable-http"}); err != nil {
		t.Fatal(err)
	}

	got, err := p.CallPrepared(t.Context(), "connectors_connect", prepared.Arguments)

	if want := "https://srv.test/mcp cannot be kept: the name srv-test is taken."; err != nil || got.Content != want {
		t.Fatalf("Call returned %+v, %v; want %q", got, err, want)
	}
	if c, err := f.store.Get(t.Context(), "srv-test"); err != nil || c.Connected {
		t.Fatalf("the store holds %+v, %v; want the other connector not connected", c, err)
	}
}
