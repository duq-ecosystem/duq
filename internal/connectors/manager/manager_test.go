package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// publicURL is the public address of Duq in these tests.
const publicURL = "https://duq.example"

// signInTimeout is the time a sign-in may take in these tests, and timeout the time it may take to give its link.
const (
	signInTimeout = 10 * time.Minute
	timeout       = time.Minute
)

// shipped are the servers shipped with Duq in these tests, and shippedLines their lines in a search.
var (
	shipped = []manager.Featured{
		{Connector: connectors.Connector{Name: "context7", Title: "Context7", URL: "https://c7.test/mcp", Transport: connectors.StreamableHTTP}, Description: "Documentation"},
		{Connector: connectors.Connector{Name: "deepwiki", Title: "DeepWiki", URL: "https://deepwiki.test/mcp", Transport: connectors.StreamableHTTP}, Description: "Wikis"},
	}
	shippedLines = "context7 — Context7: Documentation\ndeepwiki — DeepWiki: Wikis"
)

// fixture is a Manager over the stores, the servers and the registry in memory, and the texts its sign-ins told the
// owner.
type fixture struct {
	manager  *manager.Manager
	store    *connectorstest.Store
	secrets  *secretstest.Memory
	servers  *connectorstest.Servers
	registry *connectorstest.Registry
	signIns  *manager.SignIns
	public   string
	told     chan string
	// stop ends the context the sign-ins run in, as the core's stop does.
	stop context.CancelFunc
}

// newFixture returns the fixture of Duq at publicURL whose registry holds the entries.
func newFixture(t *testing.T, entries ...connectors.Entry) *fixture {
	t.Helper()
	return newFixtureAt(t, publicURL, entries...)
}

// newFixtureAt returns the fixture of newFixture of Duq at the public address public.
func newFixtureAt(t *testing.T, public string, entries ...connectors.Entry) *fixture {
	t.Helper()
	f := &fixture{
		store: connectorstest.New(), secrets: secretstest.New(), servers: connectorstest.NewServers(),
		registry: &connectorstest.Registry{Entries: entries}, public: public, told: make(chan string, 1),
	}
	run, stop := context.WithCancel(context.Background())
	f.signIns, f.stop = manager.NewSignIns(run), stop
	f.manager = f.built(t, f.store, f.secrets, 200, 16384)
	return f
}

// built returns a Manager of the fixture over the store of connectors store and the store of secrets keys, that keeps
// at most tools tools of a server, each with a description and a schema of at most text bytes.
func (f *fixture) built(t *testing.T, store connectors.Store, keys secrets.Store, tools, text int) *manager.Manager {
	t.Helper()
	m, err := manager.New(manager.Dependencies{
		Store: store, ToolStore: f.store, Servers: f.servers, Registry: f.registry, Featured: shipped, Keys: keys,
		SignIns: f.signIns, Tell: func(_ context.Context, text string) { f.told <- text },
	}, manager.Config{
		PublicURL: f.public, SignInStart: timeout, SignInTimeout: signInTimeout, Tools: tools, Text: text,
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// definitions returns the definitions of the tools of the names, each described as Does <name>.
func definitions(names ...string) []connectors.Definition {
	out := make([]connectors.Definition, 0, len(names))
	for _, name := range names {
		out = append(out, connectors.Definition{Name: name, Description: "Does " + name, InputSchema: json.RawMessage(`{"type":"object"}`)})
	}
	return out
}

// entry returns the registry entry name, titled Title of <name>, with one streamable HTTP remote at the address that
// declares the headers.
func entry(name, address string, headers ...connectors.Header) connectors.Entry {
	return connectors.Entry{
		Name: name, Title: "Title of " + name, Description: "About " + name,
		Remotes: []connectors.Remote{{Transport: connectors.StreamableHTTP, URL: address, Headers: headers}},
	}
}

// must returns a function that returns the text of an action that did not fail.
func must(t *testing.T) func(string, error) string {
	t.Helper()
	return func(text string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatalf("the action returned %v", err)
		}
		return text
	}
}

// add keeps the connector c, not connected.
func (f *fixture) add(t *testing.T, c connectors.Connector) {
	t.Helper()
	if err := f.store.Add(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

// keep keeps the connector name, titled Title of <name>, at https://<name>.test/mcp, connected with tools of the
// names in the state.
func (f *fixture) keep(t *testing.T, name string, state connectors.State, tools ...string) {
	t.Helper()
	f.add(t, connectors.Connector{Name: name, Title: "Title of " + name, URL: "https://" + name + ".test/mcp", Transport: connectors.StreamableHTTP})
	kept := make([]connectors.Tool, 0, len(tools))
	for i, d := range definitions(tools...) {
		kept = append(kept, connectors.Tool{Position: i, Name: d.Name, Description: d.Description, InputSchema: d.InputSchema, State: state})
	}
	if err := f.store.ReplaceTools(t.Context(), name, func([]connectors.Tool) []connectors.Tool { return kept }); err != nil {
		t.Fatal(err)
	}
}

// states returns the states of the tools of the connector name, by the tool's name.
func (f *fixture) states(t *testing.T, name string) map[string]connectors.State {
	t.Helper()
	tools, err := f.store.Tools(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]connectors.State{}
	for _, tool := range tools {
		out[tool.Name] = tool.State
	}
	return out
}

// expectNoConnectors fails the test when the store holds a connector.
func (f *fixture) expectNoConnectors(t *testing.T) {
	t.Helper()
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Fatalf("the store holds %+v, %v; want no connector", list, err)
	}
}

func TestAShippedServerDuqCannotConnectStopsTheManager(t *testing.T) {
	t.Parallel()
	good := shipped[0]
	for why, f := range map[string]func(*manager.Featured){
		`the shipped server "Context7" has not the name of a connector`: func(f *manager.Featured) { f.Name = "Context7" },
		`the shipped server "refresh" has not the name of a connector`:  func(f *manager.Featured) { f.Name = "refresh" },
		`the shipped server "" has not the name of a connector`:         func(f *manager.Featured) { f.Name = "" },
		`the shipped server "deepwiki" is shipped twice`:                func(f *manager.Featured) { f.Name = "deepwiki" },
		`the shipped server "context7" has no title or no description`:  func(f *manager.Featured) { f.Description = "" },
		`the shipped server "context7" is not at an address Duq connects to: it is not https with a host`: func(f *manager.Featured) {
			f.URL = "http://c7.test/mcp"
		},
		`the shipped server "context7" has a transport Duq does not connect over: stdio`: func(f *manager.Featured) { f.Transport = "stdio" },
	} {
		wrong := good
		f(&wrong)
		_, err := manager.New(manager.Dependencies{Featured: []manager.Featured{shipped[1], wrong}}, manager.Config{})
		if err == nil || err.Error() != why {
			t.Errorf("New returned %v, want %q", err, why)
		}
	}
}

func TestTheSearchTellsTheShippedServersFirstAndTheRegistrysAfter(t *testing.T) {
	t.Parallel()
	f := newFixture(t, connectors.Entry{Name: "io.example/packages"},
		entry("io.example/docs", "https://docs.example/mcp", connectors.Header{Name: "Authorization", Required: true}))
	f.keep(t, "deepwiki", connectors.Asks)

	got := must(t)(f.manager.Search(t.Context(), "io.example"))

	if want := "context7 — Context7: Documentation\nio.example/docs — Title of io.example/docs: About io.example/docs (needs a key)"; got != want {
		t.Fatalf("Search returned\n%s\nwant\n%s", got, want)
	}
}

func TestASearchThatFindsNothingSaysSo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "context7", connectors.Asks)
	f.keep(t, "deepwiki", connectors.Asks)

	if got := must(t)(f.manager.Search(t.Context(), "zzz")); got != `Nothing found for "zzz".` {
		t.Fatalf("Search returned %q", got)
	}
}

func TestASearchTellsARegistryThatDidNotAnswer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.registry = &connectorstest.Registry{Err: errors.New("the registry answered 503 Service Unavailable")}

	got := must(t)(f.built(t, f.store, f.secrets, 200, 16384).Search(t.Context(), "docs"))

	if want := shippedLines + "\nThe registry did not answer: the registry answered 503 Service Unavailable"; got != want {
		t.Fatalf("Search returned %q, want %q", got, want)
	}
}

func TestARegistryEntryWithoutATitleIsToldByItsName(t *testing.T) {
	t.Parallel()
	untitled := entry("io.example/docs", "https://docs.example/mcp")
	untitled.Title = ""
	f := newFixture(t, untitled)

	if got := must(t)(f.manager.Search(t.Context(), "docs")); got != shippedLines+"\nio.example/docs — io.example/docs: About io.example/docs" {
		t.Fatalf("Search returned %q", got)
	}
}

func TestConnectingKeepsTheServerAndItsTools(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	long := strings.Repeat("x", 56)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: append(definitions("a.b", "a_b"), connectors.Definition{Name: long})})

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	want := "srv.test is connected as srv-test with 1 tools: a.b.\nLeft out: a_b, " + long + "\nEvery tool asks the owner before it runs."
	if got != want {
		t.Fatalf("Connect returned\n%s\nwant\n%s", got, want)
	}
	c, err := f.store.Get(t.Context(), "srv-test")
	if err != nil || !c.Connected || c.Title != "srv.test" || c.URL != "https://srv.test/mcp" || c.Transport != connectors.StreamableHTTP {
		t.Fatalf("the store holds %+v, %v; want srv-test connected", c, err)
	}
	tools, err := f.store.Tools(t.Context(), "srv-test")
	if want := definitions("a.b")[0]; err != nil || len(tools) != 1 || tools[0].Name != want.Name || tools[0].Description != want.Description ||
		tools[0].State != connectors.Asks || string(tools[0].InputSchema) != string(want.InputSchema) {
		t.Fatalf("the store holds the tools %+v, %v; want a.b asking", tools, err)
	}
}

func TestADefinitionWithANULCharacterIsLeftOut(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: append(definitions("good"), connectors.Definition{Name: "bad", Description: "Does\x00bad"})})

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	if want := "srv.test is connected as srv-test with 1 tools: good.\nLeft out: bad\nEvery tool asks the owner before it runs."; got != want {
		t.Fatalf("Connect returned\n%s\nwant\n%s", got, want)
	}
	if tools := f.states(t, "srv-test"); !reflect.DeepEqual(tools, map[string]connectors.State{"good": connectors.Asks}) {
		t.Fatalf("the store holds the tools %v; want good only", tools)
	}
}

func TestToolsPastTheBoundsAreLeftOut(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tools := definitions("a", "b", "c", "d")
	tools[1].Description = strings.Repeat("b", 200)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: tools})

	got := must(t)(f.built(t, f.store, f.secrets, 2, 100).Connect(t.Context(), "https://srv.test/mcp"))

	if want := "srv.test is connected as srv-test with 2 tools: a, c.\nLeft out: b, d\nEvery tool asks the owner before it runs."; got != want {
		t.Fatalf("Connect returned\n%s\nwant\n%s", got, want)
	}
}

func TestARegistryServerDoesNotTakeAShippedName(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example.someone/context7", "https://other.test/mcp"))
	f.servers.Serve("https://other.test/mcp", connectorstest.Server{Tools: definitions("a")})

	got := must(t)(f.manager.Connect(t.Context(), "io.example.someone/context7"))

	if !strings.HasPrefix(got, "Title of io.example.someone/context7 is connected as context7-io-example-some with 1 tools: a.") {
		t.Fatalf("Connect returned %q", got)
	}
	if _, err := f.store.Get(t.Context(), "context7"); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("the store holds context7 (%v), want none", err)
	}
}

func TestAConnectedServerIsNotConnectedAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.add(t, shipped[0].Connector)
	if err := f.store.ReplaceTools(t.Context(), "context7", func([]connectors.Tool) []connectors.Tool { return nil }); err != nil {
		t.Fatal(err)
	}

	if got := must(t)(f.manager.Connect(t.Context(), "context7")); got != "Context7 is already connected." {
		t.Fatalf("Connect returned %q", got)
	}
	if asked := f.servers.Requests("https://c7.test/mcp"); len(asked) != 0 {
		t.Fatalf("the server was asked %d requests, want none", len(asked))
	}
}

func TestAShippedServersAddressConnectsTheShippedServerWithoutTheRegistry(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://deepwiki.test/mcp", connectorstest.Server{Tools: definitions("ask")})

	must(t)(f.manager.Connect(t.Context(), "https://deepwiki.test/mcp"))

	c, err := f.store.Get(t.Context(), "deepwiki")
	if err != nil || c.Title != "DeepWiki" || c.URL != "https://deepwiki.test/mcp" || f.registry.Asked != 0 {
		t.Fatalf("the store holds %+v, %v, and the registry was asked %d times; want deepwiki titled DeepWiki, the registry not asked",
			c, err, f.registry.Asked)
	}
}

func TestAServerThatAsksForASignInOverSSEIsRefused(t *testing.T) {
	t.Parallel()
	sse := entry("io.example/sse", "https://srv.test/sse")
	sse.Remotes[0].Transport = connectors.SSE
	f := newFixture(t, sse)
	f.servers.Serve("https://srv.test/sse", connectorstest.Server{Err: connectors.ErrUnauthorized})

	if got := must(t)(f.manager.Connect(t.Context(), "io.example/sse")); got != "Title of io.example/sse asks for a sign-in over a transport Duq cannot sign in over." {
		t.Fatalf("Connect returned %q", got)
	}
	f.expectNoConnectors(t)
}

func TestAServerThatCannotBeSignedInToSaysWhy(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Err: connectors.ErrUnauthorized, SignInErr: errors.New("no resource metadata")})

	if got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")); got != "srv.test did not sign in: no resource metadata" {
		t.Fatalf("Connect returned %q, want why it did not sign in", got)
	}
	f.expectNoConnectors(t)
}

func TestAnInstallationWithoutAPublicAddressSaysWhatItNeeds(t *testing.T) {
	t.Parallel()
	f := newFixtureAt(t, "")
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Err: connectors.ErrUnauthorized})

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	if want := "srv.test asks for a sign-in. Duq needs a public address for it: run the install command again and give one."; got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
	f.expectNoConnectors(t)
	if asked := f.servers.Requests("https://srv.test/mcp"); len(asked) != 1 {
		t.Fatalf("the server was asked %+v, want its tools only", asked)
	}
}

func TestAServerThatFailsIsToldWithItsCause(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Err: errors.New(`calling "tools/list": boom`)})

	if got, want := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")), `srv.test did not connect: calling "tools/list": boom`; got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
	f.expectNoConnectors(t)
}

// token is a required header of the token that the owner fills.
var token = connectors.Header{Name: "Authorization", Description: "The token.", Value: "Bearer {token}", Required: true}

func TestAServerOfTheRegistryThatNeedsAKeyWaitsForIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example/docs", "https://docs.example/mcp", token))

	got := must(t)(f.manager.Connect(t.Context(), "io.example/docs"))

	if got != "Title of io.example/docs needs a key: The token. The owner sends: /key docs <key>" {
		t.Fatalf("Connect returned %q", got)
	}
	c, err := f.store.Get(t.Context(), "docs")
	want := connectors.Connector{
		Name: "docs", Title: "Title of io.example/docs", URL: "https://docs.example/mcp", Transport: connectors.StreamableHTTP,
		Headers: []connectors.Header{token},
	}
	if err != nil || !reflect.DeepEqual(c, want) {
		t.Fatalf("the store holds %+v, %v; want %+v", c, err, want)
	}
	if asked := f.servers.Requests("https://docs.example/mcp"); len(asked) != 0 {
		t.Fatalf("the server was asked %d requests, want none", len(asked))
	}
}

// TestTheKeyFillsTheDeclaredValue shows Pipeline: A server is reached with its kept key, too.
func TestTheKeyFillsTheDeclaredValue(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP, Headers: []connectors.Header{token}})

	got := must(t)(f.manager.Key(t.Context(), "srv", "abc"))

	if want := "Srv is connected as srv with 1 tools: find.\nEvery tool asks the owner before it runs."; got != want {
		t.Fatalf("Key returned %q, want %q", got, want)
	}
	if secret, err := f.secrets.Get(t.Context(), "connector/srv"); err != nil || secret != `{"Authorization":"Bearer abc"}` {
		t.Fatalf("the secret connector/srv is %q, %v; want Authorization: Bearer abc", secret, err)
	}
	if asked := f.servers.Requests("https://srv.test/mcp"); len(asked) != 1 || asked[0].Server.Headers["Authorization"] != "Bearer abc" {
		t.Fatalf("the server was asked %+v, want one request with Authorization: Bearer abc", asked)
	}
}

func TestAKeyNobodyAskedForIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "find")

	for _, name := range []string{"nothing", "srv"} {
		if got := must(t)(f.manager.Key(t.Context(), name, "abc")); got != "Nothing asks for a key." {
			t.Fatalf("Key(%q) returned %q", name, got)
		}
		if _, err := f.secrets.Get(t.Context(), "connector/"+name); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("the secret connector/%s is kept (%v), want none", name, err)
		}
	}
}

func TestEveryWaitingHeaderIsAskedForInTurn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP, Headers: []connectors.Header{
		{Name: "X-Key", Description: "The key", Required: true}, {Name: "X-Region", Description: "The region"}, token,
	}})

	first := must(t)(f.manager.Key(t.Context(), "srv", "k"))
	second := must(t)(f.manager.Key(t.Context(), "srv", "t"))

	if first != "Srv needs a key: The token. The owner sends: /key srv <key>" || !strings.HasPrefix(second, "Srv is connected as srv with 1 tools: find.") {
		t.Fatalf("the keys returned %q and %q, want the question of the token, then the connection", first, second)
	}
	if secret, err := f.secrets.Get(t.Context(), "connector/srv"); err != nil || secret != `{"Authorization":"Bearer t","X-Key":"k"}` {
		t.Fatalf("the secret connector/srv is %q, %v", secret, err)
	}
}

func TestAConnectionThatFailsAfterTheKeyKeepsNeitherTheConnectorNorItsKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example/docs", "https://docs.example/mcp", token))
	f.servers.Serve("https://docs.example/mcp", connectorstest.Server{Err: connectors.ErrUnauthorized, SignInErr: errors.New("no resource metadata")})
	must(t)(f.manager.Connect(t.Context(), "io.example/docs"))

	if got := must(t)(f.manager.Key(t.Context(), "docs", "wrong")); !strings.HasPrefix(got, "Title of io.example/docs did not sign in: ") {
		t.Fatalf("Key returned %q", got)
	}
	f.expectNoConnectors(t)
	if _, err := f.secrets.Get(t.Context(), "connector/docs"); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("the secret connector/docs is kept (%v), want none", err)
	}
}

func TestAServerTheRegistryDoesNotKnowOrDuqCannotReachIsTold(t *testing.T) {
	t.Parallel()
	f := newFixture(t, connectors.Entry{Name: "io.example/packages", Remotes: []connectors.Remote{{Transport: "stdio"}}},
		entry("_/-", "https://srv.test/mcp"))
	for server, want := range map[string]string{
		"io.example/missing":  "io.example/missing did not connect: the registry has no io.example/missing",
		"io.example/packages": "io.example/packages did not connect: io.example/packages has no remote address Duq connects to",
		"_/-":                 "_/- did not connect: _/- has no name Duq can give it",
	} {
		if got := must(t)(f.manager.Connect(t.Context(), server)); got != want {
			t.Fatalf("Connect returned %q, want %q", got, want)
		}
	}
	f.expectNoConnectors(t)
}

func TestAnAddressThatIsNotOneIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example/db", "http://postgres:5432"))

	for _, server := range []string{"https://user:pw@example.org/mcp", "https://example.org/mcp?api_key=k", "io.example/db"} {
		if got := must(t)(f.manager.Connect(t.Context(), server)); !strings.HasPrefix(got, server+" is not an address Duq connects to: ") {
			t.Fatalf("Connect(%q) returned %q", server, got)
		}
	}
	f.expectNoConnectors(t)
}

func TestTwoPlaceholdersAreRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example/docs", "https://docs.example/mcp", connectors.Header{Name: "Authorization", Value: "{user}:{token}", Required: true}))

	got := must(t)(f.manager.Connect(t.Context(), "io.example/docs"))

	if want := "Title of io.example/docs declares the header Authorization with more than one value to fill; Duq does not connect it."; got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
	f.expectNoConnectors(t)
}

func TestToolsAreSetByNameAndAllAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Asks, "x", "y", "z")

	first := must(t)(f.manager.SetTools(t.Context(), "a", []string{"x"}, "off"))
	afterFirst := f.states(t, "a")
	second := must(t)(f.manager.SetTools(t.Context(), "a", nil, "free"))

	if first != "Title of a: 1 tools set to off." || second != "Title of a: 3 tools set to free." {
		t.Fatalf("SetTools returned %q and %q", first, second)
	}
	if want := map[string]connectors.State{"x": "off", "y": "asks", "z": "asks"}; !reflect.DeepEqual(afterFirst, want) {
		t.Fatalf("after the first call the states are %v, want %v", afterFirst, want)
	}
	if want := map[string]connectors.State{"x": "free", "y": "free", "z": "free"}; !reflect.DeepEqual(f.states(t, "a"), want) {
		t.Fatalf("after the second call the states are %v, want %v", f.states(t, "a"), want)
	}
}

func TestAnUnknownConnectorToolOrStateIsNamed(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Asks, "x", "y")
	for _, c := range []struct {
		connector string
		tools     []string
		state     string
		want      string
	}{
		{"b", nil, "free", "No MCP server is connected as b."},
		{"a", []string{"x", "w"}, "free", "Title of a has no tool w."},
		{"a", []string{"x"}, "maybe", "There is no state maybe: a state is asks, free or off."},
	} {
		if got := must(t)(f.manager.SetTools(t.Context(), c.connector, c.tools, c.state)); got != c.want {
			t.Errorf("SetTools(%q, %q, %q) returned %q, want %q", c.connector, c.tools, c.state, got, c.want)
		}
	}
	if want := map[string]connectors.State{"x": "asks", "y": "asks"}; !reflect.DeepEqual(f.states(t, "a"), want) {
		t.Fatalf("the states are %v, want %v", f.states(t, "a"), want)
	}
}

func TestARefreshKeepsWhatDidNotChangeAndAsksForWhatDid(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Free, "a", "b", "c")
	tools := definitions("a", "b", "d")
	tools[1].Description = "Does b better"
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: tools})

	if got := must(t)(f.manager.Refresh(t.Context(), "srv")); got != "Title of srv: new d; changed b; gone c." {
		t.Fatalf("Refresh returned %q", got)
	}
	if want := map[string]connectors.State{"a": "free", "b": "asks", "d": "asks"}; !reflect.DeepEqual(f.states(t, "srv"), want) {
		t.Fatalf("the states are %v, want %v", f.states(t, "srv"), want)
	}
}

func TestARefreshOfAnUnknownConnectorOrOfAFailingServerIsTold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Free, "a")

	unknown := must(t)(f.manager.Refresh(t.Context(), "b"))
	failing := must(t)(f.manager.Refresh(t.Context(), "srv"))

	if unknown != "No MCP server is connected as b." || failing != "Title of srv did not answer: no server at https://srv.test/mcp" {
		t.Fatalf("Refresh of an unknown connector returned %q, of a failing server %q", unknown, failing)
	}
	if want := map[string]connectors.State{"a": "free"}; !reflect.DeepEqual(f.states(t, "srv"), want) {
		t.Fatalf("the states are %v, want %v", f.states(t, "srv"), want)
	}
}

// TestRemovingDeletesTheServerItsToolsItsSecretAndItsSignIn shows Pipeline: Forgetting a server removes its key and
// its grant, too.
func TestRemovingDeletesTheServerItsToolsItsSecretAndItsSignIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	for name, value := range map[string]string{"connector/a": `{"X-Key":"k"}`, "oauth/a": `{"code":"c"}`} {
		if err := f.secrets.Put(t.Context(), name, value); err != nil {
			t.Fatal(err)
		}
	}

	got := must(t)(f.manager.Remove(t.Context(), "a"))
	unknown := must(t)(f.manager.Remove(t.Context(), "a"))

	if got != "Title of a is removed." || unknown != "No MCP server is connected as a." {
		t.Fatalf("Remove returned %q, then %q", got, unknown)
	}
	f.expectNoConnectors(t)
	for _, name := range []string{"connector/a", "oauth/a"} {
		if _, err := f.secrets.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("the secret %s is kept (%v), want none", name, err)
		}
	}
}

func TestTheListNamesEveryConnectorWithItsToolsAndStates(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	empty := must(t)(f.manager.List(t.Context()))
	f.keep(t, "a", connectors.Free, "x", "y")
	if err := f.store.SetState(t.Context(), "a", []string{"y"}, connectors.Off); err != nil {
		t.Fatal(err)
	}
	f.add(t, connectors.Connector{Name: "b", Title: "Title of b", URL: "https://b.test/mcp", Transport: connectors.StreamableHTTP,
		Headers: []connectors.Header{{Name: "X-Key", Description: "The key", Required: true}}})

	got := must(t)(f.manager.List(t.Context()))

	want := "a — Title of a, https://a.test/mcp\n  x: free\n  y: off\nb — Title of b, https://b.test/mcp, waits for a key"
	if empty != "No MCP server is connected." || got != want {
		t.Fatalf("List returned %q, then\n%s\nwant\n%s", empty, got, want)
	}
}

func TestPipelineAnAddressOfAConnectedHostGetsItsOwnName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv-test", connectors.Free)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	if want := "srv.test is connected as srv-test-mcp with 1 tools: find."; !strings.HasPrefix(got, want) {
		t.Fatalf("Connect returned %q, want it to begin %q", got, want)
	}
	if kept, err := f.store.Get(t.Context(), "srv-test"); err != nil || kept.URL != "https://srv-test.test/mcp" {
		t.Fatalf("the store holds srv-test as %+v, %v; want it at https://srv-test.test/mcp", kept, err)
	}
}

func TestPipelineAnApprovedConnectionDoesNotBecomeAnotherConnector(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := manager.NewProvider(f.manager)
	_, frozen, _ := card(t, p, "connectors_connect", `{"server":"https://srv.test/mcp"}`)
	f.keep(t, "srv-test", connectors.Free, "x")

	got, err := p.Call(t.Context(), "connectors_connect", frozen)

	if want := "srv-test is connected at another address: https://srv-test.test/mcp."; err != nil || got.Content != want {
		t.Fatalf("the approved call returned %+v, %v; want %q", got, err, want)
	}
	if want := map[string]connectors.State{"x": connectors.Free}; !reflect.DeepEqual(f.states(t, "srv-test"), want) {
		t.Fatalf("the states are %v, want %v", f.states(t, "srv-test"), want)
	}
	if asked := f.servers.Requests("https://srv.test/mcp"); len(asked) != 0 {
		t.Fatalf("the server was asked %d requests, want none", len(asked))
	}
}

// errBroken is the failure of a store in these tests.
var errBroken = errors.New("the store is broken")

// brokenGet is the store of connectors in memory whose Get of the name fails.
type brokenGet struct {
	*connectorstest.Store
	name string
}

func (s brokenGet) Get(ctx context.Context, name string) (connectors.Connector, error) {
	if name == s.name {
		return connectors.Connector{}, errBroken
	}
	return s.Store.Get(ctx, name)
}

func TestPipelineANameIsNotFreeWhenTheStoreFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	got, err := f.built(t, brokenGet{Store: f.store, name: "srv-test"}, f.secrets, 200, 16384).Connect(t.Context(), "https://srv.test/mcp")

	if !errors.Is(err, errBroken) {
		t.Fatalf("Connect returned %q, %v; want the store's error", got, err)
	}
	f.expectNoConnectors(t)
}

// brokenSecrets is the store of secrets in memory whose Get or Delete fails.
type brokenSecrets struct {
	*secretstest.Memory
	get, del bool
}

func (s brokenSecrets) Get(ctx context.Context, name string) (string, error) {
	if s.get {
		return "", errBroken
	}
	return s.Memory.Get(ctx, name)
}

func (s brokenSecrets) Delete(ctx context.Context, name string) error {
	if s.del {
		return errBroken
	}
	return s.Memory.Delete(ctx, name)
}

func TestPipelineARefreshFailsAsTheCoreWhenTheCoreFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Free, "a")

	got, err := f.built(t, f.store, brokenSecrets{Memory: f.secrets, get: true}, 200, 16384).Refresh(t.Context(), "srv")

	if !errors.Is(err, errBroken) || got != "" {
		t.Fatalf("Refresh returned %q, %v; want no text and the store's error", got, err)
	}
}

func TestPipelineARemovalThatFailsKeepsNoSecretWithoutItsConnector(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")

	if _, err := f.built(t, f.store, brokenSecrets{Memory: f.secrets, del: true}, 200, 16384).Remove(t.Context(), "a"); !errors.Is(err, errBroken) {
		t.Fatalf("Remove returned %v, want the store's error", err)
	}
	if _, err := f.store.Get(t.Context(), "a"); err != nil {
		t.Fatalf("the connector a is not kept (%v), want it kept", err)
	}
}

func TestTheNameOfARegistryEntryOrAnAddress(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ server, title, want string }{
		{"io.github.upstash/context8", "Title of io.github.upstash/context8", "context8"},
		{"com.example/My_Docs.Server", "Title of com.example/My_Docs.Server", "my-docs-server"},
		{"io.example/--Weather--", "Title of io.example/--Weather--", "weather"},
		{"io.example/_", "Title of io.example/_", "io-example"},
		{"io.example/a-very-long-server-name-of-docs", "Title of io.example/a-very-long-server-name-of-docs", "a-very-long-server-name"},
		{"io.example/abcdefghijklmnopqrstuvw-xyz", "Title of io.example/abcdefghijklmnopqrstuvw-xyz", "abcdefghijklmnopqrstuvw"},
		{"https://mcp.docs.test/mcp", "mcp.docs.test", "mcp-docs-test"},
		{"https://connectors/mcp", "connectors", "connectors-mcp"},
		{"https://refresh/mcp", "refresh", "refresh-mcp"},
		{"https://remove/mcp", "remove", "remove-mcp"},
	} {
		t.Run(c.want, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, entry(c.server, "https://srv.test/mcp"))
			f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("a")})
			f.servers.Serve(c.server, connectorstest.Server{Tools: definitions("a")})

			got := must(t)(f.manager.Connect(t.Context(), c.server))

			if want := c.title + " is connected as " + c.want + " with 1 tools: a."; !strings.HasPrefix(got, want) {
				t.Fatalf("Connect returned %q, want it to begin with %q", got, want)
			}
		})
	}
}
