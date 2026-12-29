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
	"github.com/duq-ecosystem/duq/internal/tools"
)

// hubURL is the address of the hub in these tests.
const hubURL = "https://duq.example"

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

// refused is the failure of a server that answers 401.
var refused = connectors.Failure{Refused: true, Cause: errors.New("the server asks for a sign-in")}

// failing returns the failure of a server that answers with an error of its own, text.
func failing(text string) connectors.Failure {
	return connectors.Failure{Cause: errors.New(text)}
}

// fixture is a Manager over the stores, the servers and the registry in memory, and the notices its sign-ins gave
// the core.
type fixture struct {
	manager *manager.Manager
	store   *connectorstest.Store
	// secrets is the store of secrets of the database of store.
	secrets secrets.Store
	servers *connectorstest.Servers
	// reach is what the manager reaches the servers by: servers, unless a test wraps them.
	reach    connectors.Servers
	registry *connectorstest.Registry
	signIns  *manager.SignIns
	// ret is the return of the sign-ins, where a test hands a wait what the authorization server sent.
	ret     *connectorstest.Return
	notices chan string
	// stop ends the context the sign-ins run in, as the core's stop does.
	stop context.CancelFunc
}

// source returns the tools.Source of the connectors m manages.
func source(t *testing.T, m *manager.Manager) tools.Source {
	t.Helper()
	s, err := manager.NewProvider(m)
	if err != nil {
		t.Fatalf("NewProvider() = _, %v; want nil", err)
	}
	return s
}

// provider returns a tools.Provider view over m's tools.Source for tests that list or call tools directly.
func provider(t *testing.T, m *manager.Manager) tools.Provider {
	t.Helper()
	s := source(t, m)
	return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) {
		listed, err := s.List(ctx)
		if err != nil {
			return nil, err
		}
		groups, err := s.Groups(ctx)
		if err != nil {
			return nil, err
		}
		for _, g := range groups {
			groupTools, refused, err := g.Read(ctx)
			if err != nil {
				return nil, err
			}
			if refused == "" {
				listed = append(listed, groupTools...)
			}
		}
		return listed, nil
	})
}

// newFixture returns the fixture of Duq of the hub at hubURL whose registry holds the entries.
func newFixture(t *testing.T, entries ...connectors.Entry) *fixture {
	t.Helper()
	f := &fixture{
		store: connectorstest.New(), servers: connectorstest.NewServers(),
		registry: &connectorstest.Registry{Entries: entries}, ret: connectorstest.NewReturn(), notices: make(chan string, 1),
	}
	f.secrets = f.store.Secrets()
	run, stop := context.WithCancel(context.Background())
	f.signIns, f.stop, f.reach = manager.NewSignIns(run), stop, f.servers
	f.manager = f.built(t, f.store, f.secrets, 16384)
	return f
}

// built returns a Manager of the fixture over the stores of connectors store and the store of secrets keys, that tells
// the end of a sign-in in at most text bytes.
func (f *fixture) built(t *testing.T, store connectorstest.Stores, keys secrets.Store, text int) *manager.Manager {
	t.Helper()
	return manager.New(manager.Dependencies{
		Store: store, Decisions: store, Servers: f.reach, Registry: f.registry, Featured: shipped, Keys: keys,
		SignIns: f.signIns, Return: f.ret, Notify: func(_ context.Context, text string) { f.notices <- text },
	}, manager.Config{
		HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: text,
	})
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

// add keeps the connector c, not connected.
func (f *fixture) add(t *testing.T, c connectors.Connector) {
	t.Helper()
	if _, err := f.store.Add(t.Context(), c); err != nil {
		t.Fatalf("Add(%+v) = %v; want nil", c, err)
	}
}

// key returns the name of the secret of the keys of the connector kept under name, and oauth the name of the secret
// of its sign-in.
func (f *fixture) key(t *testing.T, name string) secrets.Name {
	t.Helper()
	return secrets.Connector(f.kept(t, name).ID)
}

func (f *fixture) oauth(t *testing.T, name string) secrets.Name {
	t.Helper()
	return secrets.OAuth(f.kept(t, name).ID)
}

// keep keeps the connector name, titled Title of <name>, at https://<name>.test/mcp, connected, serves there a server
// that lists tools of the names, and keeps the state as the decision about each.
func (f *fixture) keep(t *testing.T, name string, state connectors.State, tools ...string) {
	t.Helper()
	f.keepAs(t, connectors.Connector{Name: name, Title: "Title of " + name, URL: "https://" + name + ".test/mcp", Transport: connectors.StreamableHTTP}, state, tools...)
}

// keepAs keeps the connector c, connected, serves at its address a server that lists tools of the names, and keeps the
// state as the decision about each.
func (f *fixture) keepAs(t *testing.T, c connectors.Connector, state connectors.State, tools ...string) {
	t.Helper()
	f.add(t, c)
	f.servers.Serve(c.URL, connectorstest.Server{Tools: definitions(tools...)})
	kept := f.kept(t, c.Name)
	if err := errors.Join(f.store.SetConnected(t.Context(), kept), f.store.SetState(t.Context(), kept, tools, state)); err != nil {
		t.Fatalf("SetConnected(%q) and SetState(%q, %v, %s) = %v; want nil", c.Name, c.Name, tools, state, err)
	}
}

// states returns the decisions about the tools of the connector name, by the tool's name.
func (f *fixture) states(t *testing.T, name string) map[string]connectors.State {
	t.Helper()
	list, err := f.store.List(t.Context())
	if err != nil {
		t.Fatalf("List() = %v; want nil", err)
	}
	for _, l := range list {
		if l.Connector.Name == name {
			return l.States
		}
	}
	t.Fatalf("List() holds no connector %q", name)
	return nil
}

// Pipeline: The search tells the shipped servers first and the registry's after.
func TestTheSearchTellsTheShippedServersFirstAndTheRegistrysAfter(t *testing.T) {
	t.Parallel()
	f := newFixture(t, connectors.Entry{Name: "io.example/packages"},
		entry("io.example/docs", "https://docs.example/mcp", connectors.Header{Name: "Authorization", Required: true}))
	f.keep(t, "deepwiki", connectors.Asks)

	got, err := manager.SearchText(t.Context(), f.manager, "io.example")

	if want := "context7 — Context7: Documentation\nio.example/docs — Title of io.example/docs: About io.example/docs (needs a key) (not checked by Duq)"; err != nil || got != want {
		t.Errorf("Search(%q) = %q, %v; want %q, nil", "io.example", got, err, want)
	}
}

// Pipeline: A search that finds nothing says so.
func TestASearchThatFindsNothingSaysSo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "context7", connectors.Asks)
	f.keep(t, "deepwiki", connectors.Asks)

	if got, err := manager.SearchText(t.Context(), f.manager, "zzz"); err != nil || got != `Nothing found for "zzz".` {
		t.Errorf("Search(%q) = %q, %v; want %q, nil", "zzz", got, err, `Nothing found for "zzz".`)
	}
}

// Pipeline: A search tells a registry that did not answer.
func TestASearchTellsARegistryThatDidNotAnswer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.registry = &connectorstest.Registry{Err: errors.New("the registry answered 503 Service Unavailable")}

	got, err := manager.SearchText(t.Context(), f.built(t, f.store, f.secrets, 16384), "docs")

	if want := shippedLines + "\nThe registry did not answer: the registry answered 503 Service Unavailable"; err != nil || got != want {
		t.Errorf("Search(%q) = %q, %v; want %q, nil", "docs", got, err, want)
	}
}

// Pipeline: A registry entry without a title is told by its name.
func TestARegistryEntryWithoutATitleIsToldByItsName(t *testing.T) {
	t.Parallel()
	untitled := entry("io.example/docs", "https://docs.example/mcp")
	untitled.Title = ""
	f := newFixture(t, untitled)

	got, err := manager.SearchText(t.Context(), f.manager, "docs")

	if want := shippedLines + "\nio.example/docs — io.example/docs: About io.example/docs (not checked by Duq)"; err != nil || got != want {
		t.Errorf("Search(%q) = %q, %v; want %q, nil", "docs", got, err, want)
	}
}

// Pipeline: A registry server does not take a shipped name.
func TestARegistryServerDoesNotTakeAShippedName(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example.someone/context7", "https://other.test/mcp"))
	f.servers.Serve("https://other.test/mcp", connectorstest.Server{Tools: definitions("a")})

	got, err := manager.ConnectText(t.Context(), f.manager, "io.example.someone/context7")

	if want := "Title of io.example.someone/context7 is connected as context7-io-example-some with 1 tool: a."; err != nil || !strings.HasPrefix(got, want) {
		t.Errorf("Connect(%q) = %q, %v; want the text to begin %q, nil", "io.example.someone/context7", got, err, want)
	}
	if c, err := f.store.Get(t.Context(), "context7"); !errors.Is(err, connectors.ErrNotFound) {
		t.Errorf("Get(%q) = %+v, %v; want %v", "context7", c, err, connectors.ErrNotFound)
	}
}

// Pipeline: A connected server is not connected again.
func TestAConnectedServerIsNotConnectedAgain(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keepAs(t, shipped[0].Connector, connectors.Asks, "x")
	served(t, provider(t, f.manager))

	if got, err := manager.ConnectText(t.Context(), f.manager, "context7"); err != nil || got != "Context7 is already connected." {
		t.Errorf("Connect(%q) = %q, %v; want %q, nil", "context7", got, err, "Context7 is already connected.")
	}
	if asked := f.servers.Requests("https://c7.test/mcp"); len(asked) != 1 {
		t.Errorf("the server was asked %+v; want the one listing of the held list", asked)
	}
}

// Pipeline: A shipped server's address connects the shipped server.
// Pipeline: A shipped server resolves without the registry.
func TestAShippedServersAddressConnectsTheShippedServerWithoutTheRegistry(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://deepwiki.test/mcp", connectorstest.Server{Tools: definitions("ask")})

	if got, err := manager.ConnectText(t.Context(), f.manager, "https://deepwiki.test/mcp"); err != nil {
		t.Errorf("Connect(%q) = %q, %v; want no error", "https://deepwiki.test/mcp", got, err)
	}

	c, err := f.store.Get(t.Context(), "deepwiki")
	if err != nil || c.Title != "DeepWiki" || c.URL != "https://deepwiki.test/mcp" {
		t.Errorf("Get(%q) after Connect = %+v, %v; want deepwiki titled DeepWiki at https://deepwiki.test/mcp, nil", "deepwiki", c, err)
	}
	if f.registry.Asked != 0 {
		t.Errorf("the registry was asked %d times; want none", f.registry.Asked)
	}
}

func TestPipelineAnAddressThatOffersNoSignInAsksTheOwnerForItsKey(t *testing.T) {
	t.Parallel()
	for name, address := range map[string]string{"over_streamable_http": "https://srv.test/mcp", "over_sse": "https://srv.test/sse"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.servers.Serve(address, connectorstest.Server{Failure: refused, SignInFailure: connectors.Failure{Refused: true, Cause: connectors.ErrNoSignIn}})

			asked, err := manager.ConnectText(t.Context(), f.manager, address)

			if want := "srv.test needs a key: The token the server lets Duq in with. The owner sends: /key srv-test <key>"; err != nil || asked != want {
				t.Errorf("Connect(%q) = %q, %v; want %q, nil", address, asked, err, want)
			}
			refusal := run(t, f.manager, "key", "srv-test wrong")
			if want := "srv.test did not let Duq in: it wants a key Duq does not have."; refusal != want {
				t.Errorf("/key with a key the server refuses replied %q; want %q", refusal, want)
			}
			if _, err := manager.ConnectText(t.Context(), f.manager, address); err != nil {
				t.Fatal(err)
			}
			f.servers.Serve(address, connectorstest.Server{Tools: definitions("find")})

			connected := run(t, f.manager, "key", "srv-test t1")

			if !strings.HasPrefix(connected, "srv.test is connected as srv-test with 1 tool: find.") {
				t.Errorf("/key replied %q; want the text of the connection", connected)
			}
			sent := f.servers.Requests(address)
			if got := sent[len(sent)-1].Server.Headers["Authorization"]; got != "Bearer t1" {
				t.Errorf("the server was sent the Authorization %q; want %q", got, "Bearer t1")
			}
		})
	}
}

func TestAServerThatCannotBeSignedInToSaysWhy(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Failure: refused, SignInFailure: failing("no resource metadata")})

	if got, err := manager.ConnectText(t.Context(), f.manager, "https://srv.test/mcp"); err != nil || got != "srv.test did not sign in: no resource metadata" {
		t.Errorf("Connect(%q) = %q, %v; want %q, nil", "https://srv.test/mcp", got, err, "srv.test did not sign in: no resource metadata")
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
	}
}

// Pipeline: A server that fails is told with its cause.
func TestAServerThatFailsIsToldWithItsCause(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Failure: failing(`calling "tools/list": boom`)})

	if got, err := manager.ConnectText(t.Context(), f.manager, "https://srv.test/mcp"); err != nil || got != `srv.test did not connect: calling "tools/list": boom` {
		t.Errorf("Connect(%q) = %q, %v; want %q, nil", "https://srv.test/mcp", got, err, `srv.test did not connect: calling "tools/list": boom`)
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
	}
}

// token is a required header of the token that the owner fills.
var token = connectors.Header{Name: "Authorization", Description: "The token.", Value: "Bearer {token}", Required: true}

// Pipeline: A server of the registry that needs a key waits for it.
func TestAServerOfTheRegistryThatNeedsAKeyWaitsForIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example/docs", "https://docs.example/mcp", token))

	got, err := manager.ConnectText(t.Context(), f.manager, "io.example/docs")

	if want := "Title of io.example/docs needs a key: The token. The owner sends: /key docs <key>"; err != nil || got != want {
		t.Errorf("Connect(%q) = %q, %v; want %q, nil", "io.example/docs", got, err, want)
	}
	c, err := f.store.Get(t.Context(), "docs")
	want := connectors.Connector{
		ID: c.ID, Name: "docs", Title: "Title of io.example/docs", Description: "About io.example/docs", URL: "https://docs.example/mcp", Transport: connectors.StreamableHTTP,
		Headers: []connectors.Header{token},
	}
	if err != nil || !reflect.DeepEqual(c, want) {
		t.Errorf("Get(%q) after Connect = %+v, %v; want %+v, nil", "docs", c, err, want)
	}
	if asked := f.servers.Requests("https://docs.example/mcp"); len(asked) != 0 {
		t.Errorf("the server was asked %+v; want no request", asked)
	}
}

// Pipeline: The key fills the declared value.
// TestTheKeyFillsTheDeclaredValue shows Pipeline: A server is reached with its kept key, too.
// Pipeline: A server is reached with its kept key.
func TestTheKeyFillsTheDeclaredValue(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP, Headers: []connectors.Header{token}})

	got, err := giveKey(t, f.manager, "srv", "abc")

	if want := "Srv is connected as srv with 1 tool: find.\nEvery tool asks the owner before it runs."; err != nil || got != want {
		t.Errorf("Key(%q, %q) = %q, %v; want %q, nil", "srv", "abc", got, err, want)
	}
	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); err != nil || secret != `{"Authorization":"Bearer abc"}` {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %q, nil", "connector/srv", secret, err, `{"Authorization":"Bearer abc"}`)
	}
	if asked := f.servers.Requests("https://srv.test/mcp"); len(asked) != 1 || asked[0].Server.Headers["Authorization"] != "Bearer abc" {
		t.Errorf("the server was asked %+v; want one request with Authorization: Bearer abc", asked)
	}
}

// Pipeline: A key nobody asked for is refused.
func TestAKeyNobodyAskedForIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "find")

	for _, name := range []string{"nothing", "srv"} {
		if got, err := giveKey(t, f.manager, name, "abc"); err != nil || got != "Nothing asks for a key." {
			t.Errorf("Key(%q, %q) = %q, %v; want %q, nil", name, "abc", got, err, "Nothing asks for a key.")
		}
	}
	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %v", f.key(t, "srv"), secret, err, secrets.ErrNotFound)
	}
}

// Pipeline: Every waiting header is asked for in turn.
func TestEveryWaitingHeaderIsAskedForInTurn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP, Headers: []connectors.Header{
		{Name: "X-Key", Description: "The key", Required: true}, {Name: "X-Region", Description: "The region"}, token,
	}})

	first, err := giveKey(t, f.manager, "srv", "k")
	if want := "Srv needs a key: The token. The owner sends: /key srv <key>"; err != nil || first != want {
		t.Errorf("the first Key(%q, %q) = %q, %v; want %q, nil", "srv", "k", first, err, want)
	}
	second, err := giveKey(t, f.manager, "srv", "t")
	if want := "Srv is connected as srv with 1 tool: find."; err != nil || !strings.HasPrefix(second, want) {
		t.Errorf("the second Key(%q, %q) = %q, %v; want the text to begin %q, nil", "srv", "t", second, err, want)
	}

	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); err != nil || secret != `{"Authorization":"Bearer t","X-Key":"k"}` {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %q, nil", "connector/srv", secret, err, `{"Authorization":"Bearer t","X-Key":"k"}`)
	}
}

// Pipeline: A connection that fails after the key keeps neither the connector nor its key.
func TestAConnectionThatFailsAfterTheKeyKeepsNeitherTheConnectorNorItsKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example/docs", "https://docs.example/mcp", token))
	f.servers.Serve("https://docs.example/mcp", connectorstest.Server{Failure: refused, SignInFailure: failing("no resource metadata")})
	if got, err := manager.ConnectText(t.Context(), f.manager, "io.example/docs"); err != nil {
		t.Fatalf("Connect(%q) = %q, %v; want no error", "io.example/docs", got, err)
	}
	key := f.key(t, "docs")

	if got, err := giveKey(t, f.manager, "docs", "wrong"); err != nil || !strings.HasPrefix(got, "Title of io.example/docs did not sign in: ") {
		t.Errorf("Key(%q, %q) = %q, %v; want the text to begin %q, nil", "docs", "wrong", got, err, "Title of io.example/docs did not sign in: ")
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
	}
	if secret, err := f.secrets.Get(t.Context(), key); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %v", key, secret, err, secrets.ErrNotFound)
	}
}

// Pipeline: A server the registry does not know or Duq cannot reach is told.
// Pipeline: A server without a name of its own takes the second or is refused.
func TestAServerTheRegistryDoesNotKnowOrDuqCannotReachIsTold(t *testing.T) {
	t.Parallel()
	f := newFixture(t, connectors.Entry{Name: "io.example/packages", Remotes: []connectors.Remote{{Transport: "stdio"}}},
		entry("_/-", "https://srv.test/mcp"))
	for server, want := range map[string]string{
		"io.example/missing":  "io.example/missing did not connect: the registry has no io.example/missing",
		"io.example/packages": "io.example/packages did not connect: io.example/packages has neither an address Duq connects to nor a package Duq runs",
		"_/-":                 "_/- did not connect: _/- has no name Duq can give it",
	} {
		if got, err := manager.ConnectText(t.Context(), f.manager, server); err != nil || got != want {
			t.Errorf("Connect(%q) = %q, %v; want %q, nil", server, got, err, want)
		}
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
	}
}

// Pipeline: An address that is not one is refused.
func TestAnAddressThatIsNotOneIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example/db", "http://postgres:5432"))

	for _, server := range []string{"https://user:pw@example.org/mcp", "https://example.org/mcp?api_key=k", "io.example/db"} {
		if got, err := manager.ConnectText(t.Context(), f.manager, server); err != nil || !strings.HasPrefix(got, server+" is not an address Duq connects to: ") {
			t.Errorf("Connect(%q) = %q, %v; want the text to begin %q, nil", server, got, err, server+" is not an address Duq connects to: ")
		}
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
	}
}

// Pipeline: Two placeholders are refused.
func TestTwoPlaceholdersAreRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t, entry("io.example/docs", "https://docs.example/mcp", connectors.Header{Name: "Authorization", Value: "{user}:{token}", Required: true}))

	got, err := manager.ConnectText(t.Context(), f.manager, "io.example/docs")

	if want := "Title of io.example/docs declares the header Authorization with more than one value to fill; Duq does not connect it."; err != nil || got != want {
		t.Errorf("Connect(%q) = %q, %v; want %q, nil", "io.example/docs", got, err, want)
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
	}
}

// Pipeline: Tools are set by name, and all at once.
func TestToolsAreSetByNameAndAllAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Asks, "x", "y", "z")

	first, err := manager.SetToolsText(t.Context(), f.manager, "a", []string{"x"}, "off")
	if err != nil || first != "Title of a: 1 tool set to off." {
		t.Errorf("SetTools(%q, %q, %q) = %q, %v; want %q, nil", "a", []string{"x"}, "off", first, err, "Title of a: 1 tool set to off.")
	}
	if got, want := f.states(t, "a"), map[string]connectors.State{"x": "off", "y": "asks", "z": "asks"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after the first SetTools the states are %v; want %v", got, want)
	}
	second, err := manager.SetToolsText(t.Context(), f.manager, "a", nil, "free")
	if err != nil || second != "Title of a: 3 tools set to free." {
		t.Errorf("SetTools(%q, nil, %q) = %q, %v; want %q, nil", "a", "free", second, err, "Title of a: 3 tools set to free.")
	}
	if got, want := f.states(t, "a"), map[string]connectors.State{"x": "free", "y": "free", "z": "free"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after the second SetTools the states are %v; want %v", got, want)
	}
}

// Pipeline: The number of the tools set is told with its noun.
func TestTheNumberOfTheToolsSetIsToldWithItsNoun(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Asks, "x", "y", "z")
	f.keep(t, "b", connectors.Asks)
	for _, c := range []struct {
		connector string
		tools     []string
		state     string
		want      string
	}{
		{connector: "a", tools: []string{"x"}, state: "off", want: "Title of a: 1 tool set to off."},
		{connector: "a", tools: nil, state: "free", want: "Title of a: 3 tools set to free."},
		{connector: "b", tools: nil, state: "free", want: "Title of b: 0 tools set to free."},
	} {
		if got, err := manager.SetToolsText(t.Context(), f.manager, c.connector, c.tools, c.state); err != nil || got != c.want {
			t.Errorf("SetTools(%q, %q, %q) = %q, %v; want %q, nil", c.connector, c.tools, c.state, got, err, c.want)
		}
	}
}

// Pipeline: An unknown connector, tool or state is named.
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
		{connector: "b", tools: nil, state: "free", want: "No MCP server is connected as b."},
		{connector: "a", tools: []string{"x", "w"}, state: "free", want: "Title of a has no tool w."},
		{connector: "a", tools: []string{"x"}, state: "maybe", want: "There is no state maybe: a state is asks, free or off."},
	} {
		if got, err := manager.SetToolsText(t.Context(), f.manager, c.connector, c.tools, c.state); err != nil || got != c.want {
			t.Errorf("SetTools(%q, %q, %q) = %q, %v; want %q, nil", c.connector, c.tools, c.state, got, err, c.want)
		}
	}
	if got, want := f.states(t, "a"), map[string]connectors.State{"x": "asks", "y": "asks"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the states of the tools of a are %v; want %v", got, want)
	}
}

// Pipeline: Removing the connector deletes its sign-in.
// TestRemovingDeletesTheServerItsToolsItsSecretAndItsSignIn shows Pipeline: Forgetting a server removes its key and
// its grant, too.
// Pipeline: Forgetting a server removes its key and its grant.
func TestRemovingDeletesTheServerItsToolsItsSecretAndItsSignIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	key, grant := f.key(t, "a"), f.oauth(t, "a")
	for name, value := range map[secrets.Name]string{key: `{"X-Key":"k"}`, grant: `{"code":"c"}`} {
		if err := f.secrets.Put(t.Context(), name, value); err != nil {
			t.Fatalf("Put(%q) = %v; want nil", name, err)
		}
	}

	if got, err := manager.RemoveText(t.Context(), f.manager, "a"); err != nil || got != "Title of a is removed." {
		t.Errorf("Remove(%q) = %q, %v; want %q, nil", "a", got, err, "Title of a is removed.")
	}
	if got, err := manager.RemoveText(t.Context(), f.manager, "a"); err != nil || got != "No MCP server is connected as a." {
		t.Errorf("the second Remove(%q) = %q, %v; want %q, nil", "a", got, err, "No MCP server is connected as a.")
	}

	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
	}
	for _, name := range []secrets.Name{key, grant} {
		if secret, err := f.secrets.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get(%q) of the secrets = %q, %v; want %v", name, secret, err, secrets.ErrNotFound)
		}
	}
}

// Pipeline: The list names every connector with its tools and states.
func TestTheListNamesEveryConnectorWithItsToolsAndStates(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if empty, err := manager.ListText(t.Context(), f.manager); err != nil || empty != "No MCP server is connected." {
		t.Errorf("List() of no connector = %q, %v; want %q, nil", empty, err, "No MCP server is connected.")
	}
	f.keep(t, "a", connectors.Free, "x", "y")
	if err := f.store.SetState(t.Context(), f.kept(t, "a"), []string{"y"}, connectors.Off); err != nil {
		t.Fatalf("SetState(%q, [y], off) = %v; want nil", "a", err)
	}
	f.add(t, connectors.Connector{Name: "b", Title: "Title of b", URL: "https://b.test/mcp", Transport: connectors.StreamableHTTP,
		Headers: []connectors.Header{{Name: "X-Key", Description: "The key", Required: true}}})

	got, err := manager.ListText(t.Context(), f.manager)

	want := "a — Title of a, https://a.test/mcp\n  x: free\n  y: off\nb — Title of b, https://b.test/mcp, waits for a key"
	if err != nil || got != want {
		t.Errorf("List() = %q, %v; want %q, nil", got, err, want)
	}
}

// Pipeline: A taken name gets the second part after a dash.
func TestPipelineAnAddressOfAConnectedHostGetsItsOwnName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv-test", connectors.Free)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("find")})

	got, err := manager.ConnectText(t.Context(), f.manager, "https://srv.test/mcp")

	if want := "srv.test is connected as srv-test-mcp with 1 tool: find."; err != nil || !strings.HasPrefix(got, want) {
		t.Errorf("Connect(%q) = %q, %v; want the text to begin %q, nil", "https://srv.test/mcp", got, err, want)
	}
	if kept, err := f.store.Get(t.Context(), "srv-test"); err != nil || kept.URL != "https://srv-test.test/mcp" {
		t.Errorf("Get(%q) = %+v, %v; want the connector at %q, nil", "srv-test", kept, err, "https://srv-test.test/mcp")
	}
}

// Pipeline: A name kept elsewhere after the card is told with its address.
func TestPipelineAnApprovedConnectionDoesNotBecomeAnotherConnector(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := provider(t, f.manager)
	_, frozen, _ := card(t, p, "connectors_connect", `{"server":"https://srv.test/mcp"}`)
	f.keep(t, "srv-test", connectors.Free, "x")

	got, err := p.Call(t.Context(), "connectors_connect", frozen)

	if want := "srv-test is connected at another address: https://srv-test.test/mcp."; err != nil || got.Content != want {
		t.Errorf("Call(%q, %s) = %+v, %v; want the content %q, nil", "connectors_connect", frozen, got, err, want)
	}
	if got, want := f.states(t, "srv-test"), map[string]connectors.State{"x": connectors.Free}; !reflect.DeepEqual(got, want) {
		t.Errorf("the states of the tools of srv-test are %v; want %v", got, want)
	}
	if asked := f.servers.Requests("https://srv.test/mcp"); len(asked) != 0 {
		t.Errorf("the server was asked %+v; want no request", asked)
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

	got, err := manager.ConnectText(t.Context(), f.built(t, brokenGet{Store: f.store, name: "srv-test"}, f.secrets, 16384), "https://srv.test/mcp")

	if !errors.Is(err, errBroken) {
		t.Errorf("Connect(%q) over a store whose Get fails = %q, %v; want %v", "https://srv.test/mcp", got, err, errBroken)
	}
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
	}
}

// brokenSecrets is the store of secrets in memory whose Get or Put fails.
type brokenSecrets struct {
	secrets.Store
	get, put bool
}

func (s brokenSecrets) Put(ctx context.Context, name secrets.Name, value string) error {
	if s.put {
		return errBroken
	}
	return s.Store.Put(ctx, name, value)
}

func (s brokenSecrets) Get(ctx context.Context, name secrets.Name) (string, error) {
	if s.get {
		return "", errBroken
	}
	return s.Store.Get(ctx, name)
}

func TestPipelineAListingFailsAsTheCoreWhenTheCoreFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Free, "a")

	got, err := provider(t, f.built(t, f.store, brokenSecrets{Store: f.secrets, get: true}, 16384)).List(t.Context())

	if !errors.Is(err, errBroken) || len(got) != 0 {
		t.Errorf("List() over secrets whose Get fails = %d tools, %v; want none and %v", len(got), err, errBroken)
	}
}

// Pipeline: A name is made of a registry name or of a host.
func TestTheNameOfARegistryEntryOrAnAddress(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ server, title, want string }{
		{server: "io.github.upstash/context8", title: "Title of io.github.upstash/context8", want: "context8"},
		{server: "com.example/My_Docs.Server", title: "Title of com.example/My_Docs.Server", want: "my-docs-server"},
		{server: "io.example/--Weather--", title: "Title of io.example/--Weather--", want: "weather"},
		{server: "io.example/_", title: "Title of io.example/_", want: "io-example"},
		{server: "io.example/a-very-long-server-name-of-docs", title: "Title of io.example/a-very-long-server-name-of-docs", want: "a-very-long-server-name"},
		{server: "io.example/abcdefghijklmnopqrstuvw-xyz", title: "Title of io.example/abcdefghijklmnopqrstuvw-xyz", want: "abcdefghijklmnopqrstuvw"},
		{server: "https://mcp.docs.test/mcp", title: "mcp.docs.test", want: "mcp-docs-test"},
		{server: "https://connectors/mcp", title: "connectors", want: "connectors-mcp"},
		{server: "https://refresh/mcp", title: "refresh", want: "refresh"},
		{server: "https://remove/mcp", title: "remove", want: "remove-mcp"},
	} {
		t.Run(c.want, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t, entry(c.server, "https://srv.test/mcp"))
			f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Tools: definitions("a")})
			f.servers.Serve(c.server, connectorstest.Server{Tools: definitions("a")})

			got, err := manager.ConnectText(t.Context(), f.manager, c.server)

			if want := c.title + " is connected as " + c.want + " with 1 tool: a."; err != nil || !strings.HasPrefix(got, want) {
				t.Errorf("Connect(%q) = %q, %v; want the text to begin %q, nil", c.server, got, err, want)
			}
		})
	}
}

func TestPipelineAStoreThatFailsWhileACallRenewsItsTokenIsTheCallsError(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Free, "find")
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Renews: true, Tools: definitions("find"), Result: tools.Result{Content: "found"}})
	if err := f.secrets.Put(t.Context(), f.oauth(t, "srv"), `{"n":1}`); err != nil {
		t.Fatalf("Put(%q) = %v; want nil", "oauth/srv", err)
	}

	got, err := provider(t, f.built(t, f.store, brokenSecrets{Store: f.secrets, put: true}, 16384)).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

	if !errors.Is(err, errBroken) || !got.Equal(tools.Result{}) {
		t.Errorf("Call(%q) over secrets whose Put fails = %+v, %v; want no result and %v", "srv_find", got, err, errBroken)
	}
	if got, want := f.states(t, "srv"), map[string]connectors.State{"find": connectors.Free}; !reflect.DeepEqual(got, want) {
		t.Errorf("the states of the tools of srv are %v; want %v", got, want)
	}
	if grant, err := f.secrets.Get(t.Context(), f.oauth(t, "srv")); err != nil || grant != `{"n":1}` {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %q, nil", "oauth/srv", grant, err, `{"n":1}`)
	}
}

func TestPipelineAStoreThatFailsWhileTheToolsAreReadKeepsTheConnector(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{Renews: true, Tools: definitions("find")})
	f.add(t, connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP})
	if err := f.secrets.Put(t.Context(), f.oauth(t, "srv"), `{"n":1}`); err != nil {
		t.Fatalf("Put(%q) = %v; want nil", "oauth/srv", err)
	}

	got, err := manager.ConnectText(t.Context(), f.built(t, f.store, brokenSecrets{Store: f.secrets, put: true}, 16384), "srv")

	if !errors.Is(err, errBroken) || got != "" {
		t.Errorf("Connect(%q) over secrets whose Put fails = %q, %v; want no text and %v", "srv", got, err, errBroken)
	}
	if c, err := f.store.Get(t.Context(), "srv"); err != nil || c.Connected {
		t.Errorf("Get(%q) = %+v, %v; want the connector kept, not connected", "srv", c, err)
	}
	if grant, err := f.secrets.Get(t.Context(), f.oauth(t, "srv")); err != nil || grant != `{"n":1}` {
		t.Errorf("Get(%q) of the secrets = %q, %v; want %q, nil", "oauth/srv", grant, err, `{"n":1}`)
	}
}
