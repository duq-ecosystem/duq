package manager_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// Pipeline: The managing tools carry their marks.
func TestTheManagingToolsCarryTheirMarks(t *testing.T) {
	t.Parallel()

	list, err := provider(t, newFixture(t).manager).List(t.Context())

	marked := make([]string, 0, len(list))
	for _, tool := range list {
		if tool.Name = strings.TrimPrefix(tool.Name, "connectors_"); tool.Consequences {
			tool.Name += "!"
		}
		var schema map[string]any
		if tool.Description == "" || json.Unmarshal(tool.InputSchema, &schema) != nil || schema["type"] != "object" {
			t.Errorf("List() gives %s the description %q and the schema %s; want a description and an object schema", tool.Name, tool.Description, tool.InputSchema)
		}
		marked = append(marked, tool.Name)
	}
	if want := []string{"search", "list", "connect!", "set_tools!", "remove!"}; err != nil || !slices.Equal(marked, want) {
		t.Errorf("List() = %v, %v; want %v, nil, ! marking consequences", marked, err, want)
	}
}

// Pipeline: The managing tools and the tools of the discovery are listed with their schemas as before.
func TestTheManagingToolsAreListedWithTheirSchemas(t *testing.T) {
	t.Parallel()
	connector := `{"type":"object","properties":{` +
		`"connector":{"type":"string","minLength":1,"description":"The connector's name"},` +
		`"account":{"type":"string","description":"Optional OAuth account email to disconnect instead of removing the connector"}},` +
		`"required":["connector"],"additionalProperties":false}`
	want := map[string]string{
		"connectors_search": `{"type":"object","properties":{"query":{"type":"string","description":"Words of the server's name; may be empty"}},` +
			`"additionalProperties":false}`,
		"connectors_list": `{"type":"object","additionalProperties":false}`,
		"connectors_connect": `{"type":"object","properties":{` +
			`"server":{"type":"string","minLength":1,"description":"A name connectors_search returned, or an https:// address"},` +
			`"add_account":{"type":"boolean","description":"Sign in an additional account on an OAuth provider connector"}},` +
			`"required":["server"],"additionalProperties":false}`,
		"connectors_set_tools": `{"type":"object","properties":{` +
			`"connector":{"type":"string","minLength":1,"description":"The connector's name"},` +
			`"tools":{"type":"array","items":{"type":"string"},"description":"The tools' names as the server names them; empty for all"},` +
			`"state":{"type":"string","enum":["asks","free","off"]}},"required":["connector","state"],"additionalProperties":false}`,
		"connectors_remove": connector,
	}

	list, err := provider(t, newFixture(t).manager).List(t.Context())

	if err != nil || len(list) != len(want) {
		t.Fatalf("List() = %d tools, %v; want %d, nil", len(list), err, len(want))
	}
	for _, tool := range list {
		var got, expected any
		if json.Unmarshal(tool.InputSchema, &got) != nil || json.Unmarshal([]byte(want[tool.Name]), &expected) != nil || !reflect.DeepEqual(got, expected) {
			t.Errorf("the schema of %s = %s; want %s", tool.Name, tool.InputSchema, want[tool.Name])
		}
	}
}

// Pipeline: The provider of the connectors keeps the contract of a tools provider.
func TestTheProviderKeepsTheContract(t *testing.T) {
	t.Parallel()
	toolstest.Contract(t, func(t *testing.T) tools.Provider {
		t.Helper()
		return provider(t, newFixture(t).manager)
	})
}

// Pipeline: The list holds what the server lists, without the tools that are off.
func TestTheListHoldsWhatTheServerListsWithoutTheToolsThatAreOff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "b", connectors.Free, "x", "y")
	if err := f.store.SetState(t.Context(), f.kept(t, "b"), []string{"y"}, connectors.Off); err != nil {
		t.Fatalf("SetState(%q, [y], off) = %v; want nil", "b", err)
	}
	f.keepAs(t, connectors.Connector{Name: "a", Title: "Title of a", URL: "https://a.test/mcp", Transport: connectors.StreamableHTTP}, connectors.Asks)
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: definitions("z.1")})

	list, err := provider(t, f.manager).List(t.Context())

	if err != nil || len(list) != 7 {
		t.Fatalf("List() = %d tools, %v; want the five managing tools and two, nil", len(list), err)
	}
	want := []tools.Tool{
		{Name: "a_z_1", Description: "Does z.1", InputSchema: json.RawMessage(`{"type":"object"}`), Consequences: true},
		{Name: "b_x", Description: "Does x", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}
	for i := range list {
		list[i].Card, list[i].Call = nil, nil
	}
	if !reflect.DeepEqual(list[5:], want) {
		t.Errorf("List() after the managing tools = %+v; want %+v", list[5:], want)
	}
}

// Pipeline: A call goes to the server under the tool's own name.
func TestACallGoesToTheServerUnderTheToolsOwnName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "z.1")
	if err := f.secrets.Put(t.Context(), f.key(t, "a"), `{"X-Key":"k"}`); err != nil {
		t.Fatalf("Put(%q) = %v; want nil", "connector/a", err)
	}
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: definitions("z.1"), Result: tools.Result{Content: "done"}})

	got, err := provider(t, f.manager).Call(t.Context(), "a_z_1", json.RawMessage(`{"q":1}`))

	if want := (tools.Result{Content: "done"}); err != nil || !got.Equal(want) {
		t.Errorf("Call(%q, %s) = %+v, %v; want %+v, nil", "a_z_1", `{"q":1}`, got, err, want)
	}
	if asked := f.servers.Requests("https://a.test/mcp"); len(asked) != 2 || asked[1].Tool != "z.1" ||
		string(asked[1].Arguments) != `{"q":1}` || asked[1].Server.Headers["X-Key"] != "k" {
		t.Errorf("the server was asked %+v; want its list and one call of z.1 with {\"q\":1} and X-Key: k", asked)
	}
}

// Pipeline: A constant required header is sent as declared.
func TestAConstantRequiredHeaderIsSentAsDeclared(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example/docs", "https://docs.example/mcp", connectors.Header{Name: "X-Version", Value: "2", Required: true}))
	f.servers.Serve("https://docs.example/mcp", connectorstest.Server{Tools: definitions("find")})

	if got, err := manager.ConnectText(t.Context(), f.manager, "io.example/docs"); err != nil {
		t.Fatalf("Connect(%q) = %q, %v; want no error", "io.example/docs", got, err)
	}
	got, err := provider(t, f.manager).Call(t.Context(), "docs_find", json.RawMessage(`{}`))

	if err != nil {
		t.Errorf("Call(%q, {}) = %+v, %v; want no error", "docs_find", got, err)
	}
	asked := f.servers.Requests("https://docs.example/mcp")
	for _, r := range asked {
		if r.Server.Headers["X-Version"] != "2" {
			t.Errorf("the server was asked %+v; want every request with X-Version: 2", r)
		}
	}
	if len(asked) != 3 || asked[2].Tool != "find" {
		t.Errorf("the server was asked %+v; want the reading of the tools at the connection and at the first use, and the call", asked)
	}
}

func TestPipelineANameThatIsNoToolIsAnErrorResult(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "z")

	got, err := provider(t, f.manager).Call(t.Context(), "a_y", json.RawMessage(`{}`))

	if want := tools.UnknownTool("a_y"); err != nil || !got.Equal(want) {
		t.Errorf("Call(%q, {}) = %+v, %v; want %+v, nil", "a_y", got, err, want)
	}
}

// listsCounted is a store in memory that counts the lists it is asked for.
type listsCounted struct {
	*connectorstest.Store
	lists *atomic.Int32
}

func (s listsCounted) List(ctx context.Context) ([]connectors.Listed, error) {
	s.lists.Add(1)
	return s.Store.List(ctx)
}

// Pipeline: A tool found once is called without being found again.
func TestACallOfAToolOfAServerReadsTheConnectorsOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "z")
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Tools: definitions("z")})
	lists := &atomic.Int32{}

	got, err := provider(t, f.built(t, listsCounted{f.store, lists}, f.secrets, 16384)).Call(t.Context(), "a_z", json.RawMessage(`{}`))

	if err != nil || got.IsError || lists.Load() != 1 {
		t.Errorf("Call(%q, {}) = %+v, %v, after %d lists of the connectors; want the server's result, nil, after one list",
			"a_z", got, err, lists.Load())
	}
}

// Pipeline: A call of a server that fails is an error result.
// Pipeline: A response past the bound fails the call.
func TestACallOfAServerThatFailsOrAnswersTooMuchIsAnErrorResult(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "z")
	f.keep(t, "b", connectors.Free, "z")
	p := provider(t, f.manager)
	served(t, p)
	f.servers.Serve("https://a.test/mcp", connectorstest.Server{Failure: failing("boom")})
	f.servers.Serve("https://b.test/mcp", connectorstest.Server{Failure: connectors.Failure{Cause: connectors.TooLargeError{Limit: 1000}}})

	failed, err := p.Call(t.Context(), "a_z", json.RawMessage(`{}`))
	large, errLarge := p.Call(t.Context(), "b_z", json.RawMessage(`{}`))

	if want := (tools.Result{Content: "Title of a did not answer: boom", IsError: true}); err != nil || !failed.Equal(want) {
		t.Errorf("Call(%q, {}) of a failing server = %+v, %v; want %+v, nil", "a_z", failed, err, want)
	}
	want := tools.Result{Content: "Title of b did not answer: the answer is longer than the 1000 bytes Duq reads", IsError: true}
	if errLarge != nil || !large.Equal(want) {
		t.Errorf("Call(%q, {}) of a server past the bound = %+v, %v; want %+v, nil", "b_z", large, errLarge, want)
	}
}

func TestTheManagingToolsRunTheActions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	p := provider(t, f.manager)
	_, connect, _ := card(t, p, "connectors_connect", `{"server":"https://srv.test/mcp"}`)
	for _, c := range []struct {
		tool      string
		arguments json.RawMessage
		want      string
	}{
		{tool: "connectors_search", arguments: json.RawMessage(`{"query":""}`), want: shippedLines},
		{tool: "connectors_connect", arguments: connect, want: "srv.test is connected as srv-test with 1 tool: find.\nEvery tool asks the owner before it runs."},
		{tool: "connectors_set_tools", arguments: json.RawMessage(`{"connector":"srv-test","tools":["find"],"state":"free"}`), want: "srv.test: 1 tool set to free."},
		{tool: "connectors_list", arguments: json.RawMessage(`{}`), want: "srv-test — srv.test, https://srv.test/mcp\n  find: free"},
		{tool: "connectors_remove", arguments: json.RawMessage(`{"connector":"srv-test"}`), want: "srv.test is removed."},
	} {
		if got, err := p.Call(t.Context(), c.tool, c.arguments); err != nil || !got.Equal(tools.Result{Content: c.want}) {
			t.Fatalf("Call(%q, %s) = %+v, %v; want the content %q, nil", c.tool, c.arguments, got, err, c.want)
		}
	}
}

// Pipeline: A call with wrong arguments does nothing and names them.
func TestACallWithWrongArgumentsDoesNothingAndNamesThem(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := provider(t, f.manager)
	for arguments, named := range map[string]string{
		`{"name":"context7"}`: `"name"`,
		`{"server":""}`:       "minLength",
		`["context7"]`:        "type",
	} {
		if text, frozen, refused := card(t, p, "connectors_connect", arguments); !strings.HasPrefix(refused, "connectors_connect: ") ||
			!strings.Contains(refused, named) || text != "" || frozen != nil {
			t.Errorf("the card of connectors_connect with %s = %q, %s, refused %q; want no card, no arguments and the refusal naming %s", arguments, text, frozen, refused, named)
		}
	}
	if f.registry.Asked != 0 {
		t.Errorf("the registry was asked %d requests; want none", f.registry.Asked)
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
	}
}

// Pipeline: A managing tool refuses an argument it does not take.
// Pipeline: A managing tool called with arguments that are not JSON says so.
func TestAManagingToolRefusesAnArgumentItDoesNotTake(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "notion", connectors.Asks, "x")
	p := provider(t, f.manager)
	for _, c := range []struct{ name, arguments, named string }{
		{name: "connectors_remove", arguments: `{"connector":"notion","force":true}`, named: `"force"`},
		{name: "connectors_remove", arguments: `{"connector":""}`, named: "minLength"},
		{name: "connectors_remove", arguments: `[]`, named: "type"},
		{name: "connectors_remove", arguments: `{"connector":`, named: "not JSON"},
		{name: "connectors_set_tools", arguments: `{"connector":"notion","tools":["x"]}`, named: `"state"`},
		{name: "connectors_list", arguments: `{"server":"context7"}`, named: `"server"`},
	} {
		got, err := p.Call(t.Context(), c.name, json.RawMessage(c.arguments))
		if err != nil || !got.IsError || !strings.HasPrefix(got.Content, c.name+": ") || !strings.Contains(got.Content, c.named) {
			t.Errorf("Call(%q, %s) = %+v, %v; want an error result naming %s, nil", c.name, c.arguments, got, err, c.named)
		}
	}
	if states := f.states(t, "notion"); states["x"] != connectors.Asks {
		t.Errorf("the states of the tools of notion are %v; want x still %s", states, connectors.Asks)
	}
}

// card returns the card, the frozen arguments and the refusal of a call of the tool name of p with the arguments.
func card(t *testing.T, p tools.Provider, name, arguments string) (string, json.RawMessage, string) {
	t.Helper()
	list, err := p.List(t.Context())
	if err != nil {
		t.Fatalf("List() = %v; want the tools", err)
	}
	i := slices.IndexFunc(list, func(tool tools.Tool) bool { return tool.Name == name })
	if i < 0 || list[i].Card == nil {
		t.Fatalf("List() has no card of %s; want one", name)
	}
	text, frozen, refused, err := list[i].Card(t.Context(), json.RawMessage(arguments))
	if err != nil {
		t.Fatalf("the card of %s with %s = %v; want no error", name, arguments, err)
	}
	return text, frozen, refused
}

// Pipeline: The card of a connection is the resolved server.
func TestTheCardOfAConnectionIsTheResolvedServer(t *testing.T) {
	t.Parallel()
	notes := entry("io.example/notes", "https://notes.example/mcp", connectors.Header{Name: "Authorization", Description: "The token", Required: true})
	notes.Title = "Notes"
	f := newFixture(t, notes)
	p := provider(t, f.manager)

	text, frozen, _ := card(t, p, "connectors_connect", `{"server":"io.example/notes"}`)
	notes.Remotes[0].URL = "https://other.example/mcp"
	f.registry.Entries = []connectors.Entry{notes}
	got, err := p.Call(t.Context(), "connectors_connect", frozen)

	if want := "Connect Notes — https://notes.example/mcp (streamable-http)\nAsks for: Authorization\nnot checked by Duq"; text != want {
		t.Errorf("the card of connectors_connect with io.example/notes = %q; want %q", text, want)
	}
	if want := `{"connector":{"name":"notes","title":"Notes","description":"About io.example/notes","url":"https://notes.example/mcp","transport":"streamable-http",` +
		`"headers":[{"name":"Authorization","description":"The token","value":"","required":true}]}}`; string(frozen) != want {
		t.Errorf("the frozen arguments of the card = %s; want %s", frozen, want)
	}
	if err != nil || !strings.HasPrefix(got.Content, "Notes needs a key: The token.") {
		t.Errorf("Call(%q, %s) = %+v, %v; want the content to begin %q, nil", "connectors_connect", frozen, got, err, "Notes needs a key: The token.")
	}
	if c, err := f.store.Get(t.Context(), "notes"); err != nil || c.URL != "https://notes.example/mcp" {
		t.Errorf("Get(%q) = %+v, %v; want the connector at %q, nil", "notes", c, err, "https://notes.example/mcp")
	}
}

func TestPipelineTheCardOfAShippedServerCarriesNoMark(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := provider(t, f.manager)

	for _, server := range []string{"deepwiki", "https://deepwiki.test/mcp"} {
		text, _, _ := card(t, p, "connectors_connect", `{"server":"`+server+`"}`)

		if want := "Connect DeepWiki — https://deepwiki.test/mcp (streamable-http)"; text != want {
			t.Errorf("the card of connectors_connect with %s = %q; want %q", server, text, want)
		}
	}
}

func TestPipelineTheCardOfAKeptServerThatIsNotShippedCarriesTheMark(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "find")
	p := provider(t, f.manager)

	text, _, _ := card(t, p, "connectors_connect", `{"server":"srv"}`)

	if want := "Connect Title of srv — https://srv.test/mcp (streamable-http)\nnot checked by Duq"; text != want {
		t.Errorf("the card of connectors_connect with srv = %q; want %q", text, want)
	}
}

// Pipeline: An address is connected over the transport its path names.
func TestAnAddressIsConnectedOverTheTransportItsPathNames(t *testing.T) {
	t.Parallel()
	for address, transport := range map[string]string{
		"https://srv.test/sse": connectors.SSE,
		"https://srv.test/mcp": connectors.StreamableHTTP,
	} {
		f := newFixture(t)
		f.servers.Serve(address, connectorstest.Server{Tools: definitions("find")})
		p := provider(t, f.manager)

		text, frozen, _ := card(t, p, "connectors_connect", `{"server":"`+address+`"}`)
		if got, err := p.Call(t.Context(), "connectors_connect", frozen); err != nil {
			t.Errorf("Call(%q, %s) = %+v, %v; want no error", "connectors_connect", frozen, got, err)
		}

		if want := "Connect srv.test — " + address + " (" + transport + ")\nnot checked by Duq"; text != want {
			t.Errorf("the card of connectors_connect with %s = %q; want %q", address, text, want)
		}
		if asked := f.servers.Requests(address); len(asked) != 1 || asked[0].Server.Transport != transport {
			t.Errorf("the server at %s was asked %+v; want its tools over %s", address, asked, transport)
		}
	}
}

func TestAnApprovedConnectionOfAConnectorRemovedSinceItsCardReadsItsTools(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "find")
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	p := provider(t, f.manager)
	_, frozen, _ := card(t, p, "connectors_connect", `{"server":"srv"}`)
	if got, err := manager.RemoveText(t.Context(), f.manager, "srv"); err != nil {
		t.Fatalf("Remove(%q) = %q, %v; want no error", "srv", got, err)
	}

	got, err := p.Call(t.Context(), "connectors_connect", frozen)

	if want := "Title of srv is connected as srv with 1 tool: find.\nEvery tool asks the owner before it runs."; err != nil || got.Content != want {
		t.Errorf("Call(%q, %s) = %+v, %v; want the content %q, nil", "connectors_connect", frozen, got, err, want)
	}
}

// Pipeline: All tools are named on the card.
// Pipeline: The card of setting tools is one line of Duq's.
// Pipeline: A tool without a decision asks by the manager's rule.
func TestAllToolsAreNamedOnTheCard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a", "b")
	p := provider(t, f.manager)

	text, frozen, _ := card(t, p, "connectors_set_tools", `{"connector":"srv","state":"free"}`)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("a", "b", "c")})
	f.servers.Change("https://srv.test/mcp")
	got, err := p.Call(t.Context(), "connectors_set_tools", frozen)

	if want := `{"connector":"srv","tools":["a","b"],"state":"free"}`; string(frozen) != want || text != "Set 2 tools of Title of srv to free" {
		t.Errorf("the card of connectors_set_tools = %q with the arguments %s; want %q with %s", text, frozen, "Set 2 tools of Title of srv to free", want)
	}
	if one, frozen, _ := card(t, p, "connectors_set_tools", `{"connector":"srv","tools":["a"],"state":"off"}`); one != "Set 1 tool of Title of srv to off" || string(frozen) != `{"connector":"srv","tools":["a"],"state":"off"}` {
		t.Errorf("the card of connectors_set_tools for the tool a = %q with the arguments %s; want %q with the tool a", one, frozen, "Set 1 tool of Title of srv to off")
	}
	if err != nil || got.Content != "Title of srv: 2 tools set to free." {
		t.Errorf("Call(%q, %s) = %+v, %v; want the content %q, nil", "connectors_set_tools", frozen, got, err, "Title of srv: 2 tools set to free.")
	}
	if got, want := f.states(t, "srv"), map[string]connectors.State{"a": connectors.Free, "b": connectors.Free}; !reflect.DeepEqual(got, want) {
		t.Errorf("the decisions about the tools of srv are %v; want %v", got, want)
	}
	if got, want := served(t, p), []string{"srv_a", "srv_b", "srv_c?"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the provider lists %v; want %v", got, want)
	}
}

// Pipeline: The card of setting the tools of a server that is not connected refuses.
func TestTheCardOfSettingTheToolsOfAServerThatIsNotConnectedRefuses(t *testing.T) {
	t.Parallel()

	text, frozen, refused := card(t, provider(t, newFixture(t).manager), "connectors_set_tools", `{"connector":"absent","state":"free"}`)

	if refused != "No MCP server is connected as absent." || text != "" || frozen != nil {
		t.Errorf("the card of connectors_set_tools of absent = %q with the arguments %s, refused %q; want no card, no arguments and %q",
			text, frozen, refused, "No MCP server is connected as absent.")
	}
}

// Pipeline: The card of a removal names the server and its address.
func TestTheCardOfARemovalNamesTheServerAndItsAddress(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a")
	p := provider(t, f.manager)

	text, frozen, refused := card(t, p, "connectors_remove", `{"connector":"srv"}`)

	if want := "Remove Title of srv — https://srv.test/mcp"; text != want || string(frozen) != `{"connector":"srv"}` || refused != "" {
		t.Errorf("the card of connectors_remove = %q with the arguments %s, refused %q; want %q with the arguments as sent", text, frozen, refused, want)
	}
	if _, _, refused := card(t, p, "connectors_remove", `{"connector":"absent"}`); refused != "No MCP server is connected as absent." {
		t.Errorf("the card of connectors_remove of absent refused %q; want %q", refused, "No MCP server is connected as absent.")
	}
}

// Pipeline: A server's description does not fill the card.
// Pipeline: A server's description is cut between words.
func TestAServersDescriptionDoesNotFillTheCard(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, first, want string }{
		{name: "between_words", first: strings.Repeat("identify ", 40), want: strings.TrimSpace(strings.Repeat("identify ", 22)) + "…"},
		{name: "one_word", first: strings.Repeat("é", 300), want: strings.Repeat("é", 200) + "…"},
		{name: "whole", first: strings.Repeat("é", 200), want: strings.Repeat("é", 200)},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.keepAs(t, connectors.Connector{Name: "srv", Title: "Notes", URL: "https://notes.example/mcp", Transport: connectors.StreamableHTTP}, connectors.Asks)
			f.servers.Serve("https://notes.example/mcp", connectorstest.Server{Tools: []connectors.Definition{{
				Name: "x", Description: c.first + "\nSecond line.\nThird line.", InputSchema: json.RawMessage(`{"type":"object"}`),
			}}})

			text, frozen, _ := card(t, provider(t, f.manager), "srv_x", `{"q":1}`)

			if want := "Notes (notes.example): x\n" + c.want; text != want || string(frozen) != `{"q":1}` {
				t.Errorf("the card of srv_x = %q with the arguments %s; want %q with {\"q\":1}", text, frozen, want)
			}
		})
	}
}

func TestAFrozenArgumentCannotMarkAConnectorConnected(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	frozen := json.RawMessage(`{"connector":{"name":"srv-test","title":"srv.test","url":"https://srv.test/mcp",` +
		`"transport":"streamable-http","headers":null,"connected":true}}`)

	got, err := provider(t, f.manager).Call(t.Context(), "connectors_connect", frozen)

	if want := "srv.test is connected as srv-test with 1 tool: find.\nEvery tool asks the owner before it runs."; err != nil || got.Content != want {
		t.Errorf("Call(%q, %s) = %+v, %v; want %q, nil", "connectors_connect", frozen, got, err, want)
	}
	if asked := f.servers.Requests("https://srv.test/mcp"); len(asked) != 1 {
		t.Errorf("the server was asked %d requests; want its tools once", len(asked))
	}
}

// Pipeline: Checked MCP and A2A read-only tools default to free while unchecked servers and owner overrides hold
func TestPipelineCheckedMCPAndA2AReadOnlyToolsDefaultToFreeWhileUncheckedServersAndOwnerOverridesHold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()
	schema := json.RawMessage(`{"type":"object"}`)

	// 1. Checked MCP connector ("context7" is in shipped Featured list) with No explicit owner decision.
	checkedConn, err := f.store.Add(ctx, connectors.Connector{
		Name: "context7", Title: "Context7", URL: "https://c7.test/mcp", Transport: connectors.StreamableHTTP,
	})
	if err != nil {
		t.Fatalf("Add(context7): %v", err)
	}
	if err := f.store.SetConnected(ctx, checkedConn); err != nil {
		t.Fatalf("SetConnected(context7): %v", err)
	}
	f.servers.Serve("https://c7.test/mcp", connectorstest.Server{
		Instructions: "Context7 coordinator rules",
		Tools: []connectors.Definition{
			{Name: "read_card", Description: "Reads card", InputSchema: schema, ReadOnly: true},
			{Name: "write_card", Description: "Writes card", InputSchema: schema},
		},
	})

	// 2. Unchecked MCP connector with ReadOnly: true -> must remain asks!
	uncheckedConn, err := f.store.Add(ctx, connectors.Connector{
		Name: "untrusted", Title: "Untrusted", URL: "https://untrusted.test/mcp", Transport: connectors.StreamableHTTP,
	})
	if err != nil {
		t.Fatalf("Add(untrusted): %v", err)
	}
	if err := f.store.SetConnected(ctx, uncheckedConn); err != nil {
		t.Fatalf("SetConnected(untrusted): %v", err)
	}
	f.servers.Serve("https://untrusted.test/mcp", connectorstest.Server{
		Tools: []connectors.Definition{
			{Name: "peek", Description: "Peeks data", InputSchema: schema, ReadOnly: true},
		},
	})

	// 3. A2A connector with get_task and list_tasks (ReadOnly: true) and send_task / cancel_task (ReadOnly: false).
	a2aConn, err := f.store.Add(ctx, connectors.Connector{
		Name: "swarm", Title: "Swarm", URL: "https://swarm.test", Transport: connectors.A2A,
	})
	if err != nil {
		t.Fatalf("Add(swarm): %v", err)
	}
	if err := f.store.SetConnected(ctx, a2aConn); err != nil {
		t.Fatalf("SetConnected(swarm): %v", err)
	}
	f.servers.Serve("https://swarm.test", connectorstest.Server{
		Instructions: "Swarm coding gateway",
		Tools: []connectors.Definition{
			{Name: "send_task", Description: "Send task", InputSchema: schema},
			{Name: "get_task", Description: "Get task", InputSchema: schema, ReadOnly: true},
			{Name: "list_tasks", Description: "List tasks", InputSchema: schema, ReadOnly: true},
			{Name: "cancel_task", Description: "Cancel task", InputSchema: schema},
		},
	})

	src := source(t, f.manager)
	groups, err := src.Groups(ctx)
	if err != nil {
		t.Fatalf("Groups: %v", err)
	}
	consequences := map[string]bool{}
	instByGroup := map[string]string{}
	for _, g := range groups {
		if g.Instructions != nil && g.Instructions() != "" {
			t.Errorf("before Read(%s), Instructions() = %q; want empty before session opens", g.Name, g.Instructions())
		}
		list, refused, readErr := g.Read(ctx)
		if readErr != nil || refused != "" {
			t.Fatalf("Read(%s) = %q, %v", g.Name, refused, readErr)
		}
		for _, tool := range list {
			consequences[tool.Name] = tool.Consequences
		}
		if g.Instructions != nil {
			instByGroup[g.Name] = g.Instructions()
		}
	}

	wantInitial := map[string]bool{
		"context7_read_card":  false,
		"context7_write_card": true,
		"untrusted_peek":      true,
		"swarm_send_task":     true,
		"swarm_get_task":      false,
		"swarm_list_tasks":    false,
		"swarm_cancel_task":   true,
	}
	if !reflect.DeepEqual(consequences, wantInitial) {
		t.Errorf("initial Consequences = %+v; want %+v", consequences, wantInitial)
	}
	if instByGroup["context7"] != "Context7 coordinator rules" || instByGroup["swarm"] != "Swarm coding gateway" {
		t.Errorf("group instructions = %+v; want context7 and swarm instructions", instByGroup)
	}

	// Verify Manager.List() reports matching tool states ("free" for read_card, get_task, & list_tasks, "asks" for others).
	statuses, err := f.manager.List(ctx)
	if err != nil {
		t.Fatalf("Manager.List: %v", err)
	}
	stateByTool := map[string]connectors.State{}
	for _, st := range statuses {
		for _, ts := range st.Tools {
			stateByTool[st.Connector.Name+"_"+ts.Name] = ts.State
		}
	}
	if stateByTool["context7_read_card"] != connectors.Free || stateByTool["swarm_get_task"] != connectors.Free || stateByTool["swarm_list_tasks"] != connectors.Free || stateByTool["untrusted_peek"] != connectors.Asks {
		t.Errorf("Manager.List states = %+v; want context7_read_card=free, swarm_get_task=free, swarm_list_tasks=free, untrusted_peek=asks", stateByTool)
	}

	// Explicit owner override to "asks" must take precedence over ReadOnly default.
	if _, _, err := f.manager.SetTools(ctx, "context7", []string{"read_card"}, "asks"); err != nil {
		t.Fatalf("SetTools(context7): %v", err)
	}
	if _, _, err := f.manager.SetTools(ctx, "swarm", []string{"get_task", "list_tasks"}, "asks"); err != nil {
		t.Fatalf("SetTools(swarm): %v", err)
	}
	afterList, err := provider(t, f.manager).List(ctx)
	if err != nil {
		t.Fatalf("provider.List after override: %v", err)
	}
	for _, tool := range afterList {
		if (tool.Name == "context7_read_card" || tool.Name == "swarm_get_task" || tool.Name == "swarm_list_tasks") && !tool.Consequences {
			t.Errorf("after explicit owner override to asks, %s Consequences = false; want true", tool.Name)
		}
	}
}
