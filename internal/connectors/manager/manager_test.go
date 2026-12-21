package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// registryHost is the host of the registry in these tests.
const registryHost = "registry.test"

// hosts is an http.RoundTripper that serves each request in the test's process with the handler of its host, and
// keeps the requests of every host.
type hosts struct {
	mu       sync.Mutex
	handlers map[string]http.Handler
	asked    map[string][]*http.Request
}

func (h *hosts) RoundTrip(req *http.Request) (*http.Response, error) {
	h.mu.Lock()
	handler, ok := h.handlers[req.URL.Host]
	h.asked[req.URL.Host] = append(h.asked[req.URL.Host], req)
	h.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("no host %s", req.URL.Host)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

// requests returns the requests the host was sent.
func (h *hosts) requests(host string) []*http.Request {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.asked[host]
}

// publicURL is the public address of Duq in these tests.
const publicURL = "https://duq.example"

// signInTimeout is the time a sign-in may take in these tests, and timeout the time a call of a server or of the
// registry may take and a sign-in may take to give its link.
const (
	signInTimeout = 10 * time.Minute
	timeout       = time.Minute
)

// fixture is a Manager over stores in memory, the hosts and their handlers, and the texts its sign-ins told the
// owner.
type fixture struct {
	manager *manager.Manager
	store   *connectorstest.Store
	secrets *secretstest.Memory
	hosts   *hosts
	signIns *manager.SignIns
	told    chan string
}

// newFixture returns a Manager of Duq at publicURL whose registry answers every search with the entries, and the
// latest version of a server with the entry of its name.
func newFixture(t *testing.T, entries ...string) *fixture {
	t.Helper()
	return newFixtureAt(t, publicURL, entries...)
}

// newFixtureAt returns the Manager of newFixture of Duq at the public address public.
func newFixtureAt(t *testing.T, public string, entries ...string) *fixture {
	t.Helper()
	h := &hosts{handlers: map[string]http.Handler{}, asked: map[string][]*http.Request{}}
	h.handlers[registryHost] = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, latest := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/v0.1/servers/"), "/versions/latest")
		if !latest {
			if _, err := fmt.Fprintf(w, `{"servers":[%s],"metadata":{"count":%d}}`, strings.Join(entries, ","), len(entries)); err != nil {
				t.Error(err)
			}
			return
		}
		for _, e := range entries {
			if strings.Contains(e, `"name":"`+name+`"`) {
				if _, err := w.Write([]byte(e)); err != nil {
					t.Error(err)
				}
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	})
	f := &fixture{store: connectorstest.New(), secrets: secretstest.New(), hosts: h, told: make(chan string, 1)}
	f.signIns = manager.NewSignIns(public, timeout, signInTimeout, func(_ context.Context, text string) { f.told <- text })
	f.manager = f.bounded(t, 200, 16384, 10485760)
	return f
}

// bounded returns a Manager over the fixture's stores and hosts that keeps at most tools tools of a server, each
// with a description and a schema of at most text bytes, and reads at most body bytes of one response of a server.
func (f *fixture) bounded(t *testing.T, tools, text int, body int64) *manager.Manager {
	t.Helper()
	return f.built(t, f.store, f.secrets, tools, text, body)
}

// over returns the Manager of the fixture over the store of connectors store and the store of secrets keys.
func (f *fixture) over(t *testing.T, store connectors.Store, keys secrets.Store) *manager.Manager {
	t.Helper()
	return f.built(t, store, keys, 200, 16384, 10485760)
}

// built returns a Manager over the store of connectors store, the fixture's store of tools, the store of secrets keys
// and the fixture's hosts, with the bounds of bounded.
func (f *fixture) built(t *testing.T, store connectors.Store, keys secrets.Store, tools, text int, body int64) *manager.Manager {
	t.Helper()
	m, err := manager.New(store, f.store, mcp.New(f.hosts, timeout, 100000, body, slog.New(slog.DiscardHandler)),
		registry.New(f.hosts, "https://"+registryHost, 10, timeout), keys, f.signIns, tools, text)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// serve has host answer as an MCP server of the SDK with the tools.
func (f *fixture) serve(host string, tools ...*sdk.Tool) *sdk.Server {
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	for _, tool := range tools {
		server.AddTool(tool, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{}, nil
		})
	}
	f.hosts.mu.Lock()
	defer f.hosts.mu.Unlock()
	f.hosts.handlers[host] = sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server },
		&sdk.StreamableHTTPOptions{JSONResponse: true})
	return server
}

// sdkTool returns a tool of an SDK server named name.
func sdkTool(name, description string) *sdk.Tool {
	return &sdk.Tool{Name: name, Description: description, InputSchema: json.RawMessage(`{"type":"object"}`)}
}

// registryEntry is an active entry of the registry with the remotes, as JSON.
func registryEntry(name, remotes string) string {
	return `{"server":{"name":"` + name + `","title":"Title of ` + name + `","description":"About ` + name + `",` +
		`"version":"1.0.0","remotes":` + remotes + `},"_meta":{"io.modelcontextprotocol.registry/official":` +
		`{"status":"active","statusChangedAt":"2026-12-01T00:00:00Z","publishedAt":"2026-12-01T00:00:00Z","isLatest":true}}}`
}

// connectAllFeaturedBut keeps a connector of every shipped server but the ones named.
func (f *fixture) connectAllFeaturedBut(t *testing.T, names ...string) {
	t.Helper()
	list, err := manager.LoadFeatured()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if !contains(names, s.Name) {
			if err := f.store.Add(t.Context(), connectors.Connector{Name: s.Name, Title: s.Title, URL: s.URL, Transport: s.Transport}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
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

func TestTheSearchTellsTheShippedServersFirstAndTheRegistrysAfter(t *testing.T) {
	t.Parallel()
	f := newFixture(t,
		registryEntry("io.example/packages", `null`),
		registryEntry("io.example/docs", `[{"type":"streamable-http","url":"https://docs.example/mcp",`+
			`"headers":[{"name":"Authorization","description":"The token","isRequired":true}]}]`),
	)
	f.connectAllFeaturedBut(t, "context7")

	got := must(t)(f.manager.Search(t.Context(), "docs"))

	want := "context7 — Context7: Up-to-date documentation and code examples of programming libraries\n" +
		"io.example/docs — Title of io.example/docs: About io.example/docs (needs a key)"
	if got != want {
		t.Fatalf("Search returned\n%s\nwant\n%s", got, want)
	}
}

func TestASearchThatFindsNothingSaysSo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.connectAllFeaturedBut(t)

	got := must(t)(f.manager.Search(t.Context(), "zzz"))

	if got != `Nothing found for "zzz".` {
		t.Fatalf("Search returned %q", got)
	}
}

func TestASearchTellsARegistryThatDidNotAnswer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.connectAllFeaturedBut(t)
	f.hosts.handlers[registryHost] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})

	got := must(t)(f.manager.Search(t.Context(), "docs"))

	if got != "The registry did not answer: the registry answered 503 Service Unavailable" {
		t.Fatalf("Search returned %q", got)
	}
}

func TestARegistryEntryWithoutATitleIsToldByItsName(t *testing.T) {
	t.Parallel()
	f := newFixture(t, strings.Replace(registryEntry("io.example/docs",
		`[{"type":"streamable-http","url":"https://docs.example/mcp"}]`), `"title":"Title of io.example/docs",`, "", 1))
	f.connectAllFeaturedBut(t)

	got := must(t)(f.manager.Search(t.Context(), "docs"))

	if got != "io.example/docs — io.example/docs: About io.example/docs" {
		t.Fatalf("Search returned %q", got)
	}
}

func TestConnectingKeepsTheServerAndItsTools(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	long := strings.Repeat("x", 56)
	f.serve("srv.test", sdkTool("a.b", "Does a.b\nIn detail."), sdkTool("a_b", "Does a_b"), sdkTool(long, "Long"))

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	want := "srv.test is connected as srv-test with 1 tools: a.b.\n" +
		"Left out: a_b, " + long + "\n" +
		"Every tool asks the owner before it runs."
	if got != want {
		t.Fatalf("Connect returned\n%s\nwant\n%s", got, want)
	}
	c, err := f.store.Get(t.Context(), "srv-test")
	if err != nil || !c.Connected || c.Title != "srv.test" || c.URL != "https://srv.test/mcp" || c.Transport != "streamable-http" {
		t.Fatalf("the store holds %+v, %v; want srv-test connected", c, err)
	}
	tools, err := f.store.Tools(t.Context(), "srv-test")
	if err != nil || len(tools) != 1 || tools[0].Name != "a.b" || tools[0].Description != "Does a.b\nIn detail." ||
		tools[0].State != connectors.Asks || string(tools[0].InputSchema) != `{"type":"object"}` {
		t.Fatalf("the store holds the tools %+v, %v; want a.b asking", tools, err)
	}
}

func TestTheTextOfAConnectionNamesTheToolsOnOneLine(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("a", "Does a"), sdkTool("b", "Does b"))
	if err := f.store.Add(t.Context(), connectors.Connector{
		Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: "streamable-http",
	}); err != nil {
		t.Fatal(err)
	}

	got := must(t)(f.manager.Connect(t.Context(), "srv"))

	if want := "Srv is connected as srv with 2 tools: a, b.\nEvery tool asks the owner before it runs."; got != want {
		t.Fatalf("Connect returned\n%s\nwant\n%s", got, want)
	}
}

func TestADefinitionWithANULCharacterIsLeftOut(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("good", "Does good"), sdkTool("bad", "Does\x00bad"))

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	want := "srv.test is connected as srv-test with 1 tools: good.\n" +
		"Left out: bad\n" +
		"Every tool asks the owner before it runs."
	if got != want {
		t.Fatalf("Connect returned\n%s\nwant\n%s", got, want)
	}
	if tools, err := f.store.Tools(t.Context(), "srv-test"); err != nil || len(tools) != 1 || tools[0].Name != "good" {
		t.Fatalf("the store holds the tools %+v, %v; want good only", tools, err)
	}
}

func TestToolsPastTheBoundsAreLeftOut(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("a", "A"), sdkTool("b", strings.Repeat("b", 200)), sdkTool("c", "C"), sdkTool("d", "D"))

	got := must(t)(f.bounded(t, 2, 100, 10485760).Connect(t.Context(), "https://srv.test/mcp"))

	want := "srv.test is connected as srv-test with 2 tools: a, c.\nLeft out: b, d\nEvery tool asks the owner before it runs."
	if got != want {
		t.Fatalf("Connect returned\n%s\nwant\n%s", got, want)
	}
}

func TestARegistryServerDoesNotTakeAShippedName(t *testing.T) {
	t.Parallel()
	f := newFixture(t, registryEntry("io.example.someone/context7", `[{"type":"streamable-http","url":"https://c7.example/mcp"}]`))
	f.serve("c7.example", sdkTool("a", "A"))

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
	f.connectAllFeaturedBut(t)
	if err := f.store.SetTools(t.Context(), "context7", nil); err != nil {
		t.Fatal(err)
	}
	f.serve("mcp.context7.com", sdkTool("docs", "Docs"))

	got := must(t)(f.manager.Connect(t.Context(), "context7"))

	if got != "Context7 is already connected." {
		t.Fatalf("Connect returned %q", got)
	}
	if asked := f.hosts.requests("mcp.context7.com"); len(asked) != 0 {
		t.Fatalf("the server was asked %d requests, want none", len(asked))
	}
}

func TestAShippedServersAddressConnectsTheShippedServer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("mcp.deepwiki.com", sdkTool("ask", "Asks"))

	must(t)(f.manager.Connect(t.Context(), "https://mcp.deepwiki.com/mcp"))

	c, err := f.store.Get(t.Context(), "deepwiki")
	if err != nil || c.Title != "DeepWiki" || c.URL != "https://mcp.deepwiki.com/mcp" || c.Transport != "streamable-http" {
		t.Fatalf("the store holds %+v, %v; want deepwiki titled DeepWiki", c, err)
	}
}

// expectNoConnectors fails the test when the store holds a connector.
func (f *fixture) expectNoConnectors(t *testing.T) {
	t.Helper()
	if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
		t.Fatalf("the store holds %+v, %v; want no connector", list, err)
	}
}

func TestAServerThatAsksForASignInIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t, registryEntry("io.example/sse", `[{"type":"sse","url":"https://srv.test/sse"}]`))
	f.hosts.handlers["srv.test"] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})

	got := must(t)(f.manager.Connect(t.Context(), "io.example/sse"))

	if got != "Title of io.example/sse asks for a sign-in over a transport Duq cannot sign in over." {
		t.Fatalf("Connect returned %q", got)
	}
	f.expectNoConnectors(t)
}

func TestAServerThatCannotBeSignedInToSaysWhy(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.hosts.handlers["srv.test"] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		})

		got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

		if !strings.HasPrefix(got, "srv.test did not sign in: ") {
			t.Fatalf("Connect returned %q, want why it did not sign in", got)
		}
		f.expectNoConnectors(t)
	})
}

func TestAnInstallationWithoutAPublicAddressSaysWhatItNeeds(t *testing.T) {
	t.Parallel()
	f := newFixtureAt(t, "")
	f.hosts.handlers["srv.test"] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="https://srv.test/.well-known/oauth-protected-resource/mcp"`)
		w.WriteHeader(http.StatusUnauthorized)
	})

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	want := "srv.test asks for a sign-in. Duq needs a public address for it: run the install command again and give one."
	if got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
	f.expectNoConnectors(t)
	for _, r := range f.hosts.requests("srv.test") {
		if r.Method != http.MethodPost {
			t.Fatalf("the server was asked %s %s, want its MCP endpoint only", r.Method, r.URL)
		}
	}
}

func TestAServerThatFailsIsToldWithItsCause(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	server := f.serve("srv.test")
	server.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			if method == "tools/list" {
				return nil, errors.New("boom")
			}
			return next(ctx, method, req)
		}
	})

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	if want := `srv.test did not connect: calling "tools/list": boom`; got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
	f.expectNoConnectors(t)
}

// keyed is the entry of the registry io.example/docs, whose server at docs.example asks for a token.
var keyed = registryEntry("io.example/docs", `[{"type":"streamable-http","url":"https://docs.example/mcp",`+
	`"headers":[{"name":"Authorization","description":"The token.","isRequired":true,"value":"Bearer {token}"}]}]`)

func TestAServerOfTheRegistryThatNeedsAKeyWaitsForIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t, keyed)
	f.serve("docs.example", sdkTool("find", "Finds"))

	got := must(t)(f.manager.Connect(t.Context(), "io.example/docs"))

	if got != "Title of io.example/docs needs a key: The token. The owner sends: /key docs <key>" {
		t.Fatalf("Connect returned %q", got)
	}
	c, err := f.store.Get(t.Context(), "docs")
	want := connectors.Connector{
		Name: "docs", Title: "Title of io.example/docs", URL: "https://docs.example/mcp", Transport: "streamable-http",
		Headers: []connectors.Header{{Name: "Authorization", Description: "The token.", Value: "Bearer {token}", Required: true}},
	}
	if err != nil || !reflect.DeepEqual(c, want) {
		t.Fatalf("the store holds %+v, %v; want %+v", c, err, want)
	}
	if asked := f.hosts.requests("docs.example"); len(asked) != 0 {
		t.Fatalf("the server was asked %d requests, want none", len(asked))
	}
}

func TestARequiredHeaderNotMarkedSecretIsAskedForToo(t *testing.T) {
	t.Parallel()
	f := newFixture(t, registryEntry("io.example/docs", `[{"type":"streamable-http","url":"https://docs.example/mcp",`+
		`"headers":[{"name":"Authorization","description":"The API key","isRequired":true,"value":"Bearer {api_key}"}]}]`))
	f.serve("docs.example", sdkTool("find", "Finds"))

	got := must(t)(f.manager.Connect(t.Context(), "io.example/docs"))

	if !strings.HasSuffix(got, "The owner sends: /key docs <key>") {
		t.Fatalf("Connect returned %q, want the question of the key", got)
	}
	if asked := f.hosts.requests("docs.example"); len(asked) != 0 {
		t.Fatalf("the server was asked %d requests, want none", len(asked))
	}
}

func TestTheKeyFillsTheDeclaredValue(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("find", "Finds"))
	if err := f.store.Add(t.Context(), connectors.Connector{
		Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: "streamable-http",
		Headers: []connectors.Header{{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true}},
	}); err != nil {
		t.Fatal(err)
	}

	got := must(t)(f.manager.Key(t.Context(), "srv", "abc"))

	if want := "Srv is connected as srv with 1 tools: find.\nEvery tool asks the owner before it runs."; got != want {
		t.Fatalf("Key returned %q, want %q", got, want)
	}
	if secret, err := f.secrets.Get(t.Context(), "connector/srv"); err != nil || secret != `{"Authorization":"Bearer abc"}` {
		t.Fatalf("the secret connector/srv is %q, %v; want Authorization: Bearer abc", secret, err)
	}
	for _, r := range f.hosts.requests("srv.test") {
		if r.Header.Get("Authorization") != "Bearer abc" {
			t.Fatalf("a request to the server had the headers %v, want Authorization: Bearer abc", r.Header)
		}
	}
}

func TestAKeyNobodyAskedForIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("find", "Finds"))
	must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	for _, name := range []string{"nothing", "srv-test"} {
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
	f.serve("srv.test", sdkTool("find", "Finds"))
	if err := f.store.Add(t.Context(), connectors.Connector{
		Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: "streamable-http",
		Headers: []connectors.Header{
			{Name: "X-Key", Description: "The key", Required: true},
			{Name: "X-Region", Description: "The region"},
			{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true},
		},
	}); err != nil {
		t.Fatal(err)
	}

	first := must(t)(f.manager.Key(t.Context(), "srv", "k"))
	second := must(t)(f.manager.Key(t.Context(), "srv", "t"))

	if first != "Srv needs a key: The token. The owner sends: /key srv <key>" {
		t.Fatalf("the first key returned %q, want the question of the token", first)
	}
	if !strings.HasPrefix(second, "Srv is connected as srv with 1 tools: find.") {
		t.Fatalf("the second key returned %q, want the connection", second)
	}
	if secret, err := f.secrets.Get(t.Context(), "connector/srv"); err != nil || secret != `{"Authorization":"Bearer t","X-Key":"k"}` {
		t.Fatalf("the secret connector/srv is %q, %v", secret, err)
	}
}

func TestAConnectionThatFailsAfterTheKeyKeepsNeitherTheConnectorNorItsKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t, keyed)
	f.hosts.handlers["docs.example"] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	must(t)(f.manager.Connect(t.Context(), "io.example/docs"))

	got := must(t)(f.manager.Key(t.Context(), "docs", "wrong"))

	if !strings.HasPrefix(got, "Title of io.example/docs did not sign in: ") {
		t.Fatalf("Key returned %q", got)
	}
	f.expectNoConnectors(t)
	if _, err := f.secrets.Get(t.Context(), "connector/docs"); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("the secret connector/docs is kept (%v), want none", err)
	}
}

func TestAServerTheRegistryDoesNotKnowIsTold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	got := must(t)(f.manager.Connect(t.Context(), "io.example/missing"))

	if got != "io.example/missing did not connect: the registry answered 404 Not Found" {
		t.Fatalf("Connect returned %q", got)
	}
	f.expectNoConnectors(t)
}

func TestAnAddressThatIsNotOneIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t, registryEntry("io.example/db", `[{"type":"streamable-http","url":"http://postgres:5432"}]`))
	f.serve("example.org", sdkTool("a", "A"))
	f.serve("postgres:5432", sdkTool("a", "A"))

	for _, server := range []string{"https://user:pw@example.org/mcp", "https://example.org/mcp?api_key=k", "io.example/db"} {
		got := must(t)(f.manager.Connect(t.Context(), server))

		if !strings.HasPrefix(got, server+" is not an address Duq connects to: ") {
			t.Fatalf("Connect(%q) returned %q", server, got)
		}
	}
	f.expectNoConnectors(t)
	if asked := len(f.hosts.requests("example.org")) + len(f.hosts.requests("postgres:5432")); asked != 0 {
		t.Fatalf("the servers were asked %d requests, want none", asked)
	}
}

func TestTwoPlaceholdersAreRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t, registryEntry("io.example/docs", `[{"type":"streamable-http","url":"https://docs.example/mcp",`+
		`"headers":[{"name":"Authorization","description":"The login","isRequired":true,"value":"{user}:{token}"}]}]`))

	got := must(t)(f.manager.Connect(t.Context(), "io.example/docs"))

	want := "Title of io.example/docs declares the header Authorization with more than one value to fill; Duq does not connect it."
	if got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
	f.expectNoConnectors(t)
}

// keep keeps the connector name, titled Title of <name>, at https://<name>.test/mcp, with tools of the names in the
// state.
func (f *fixture) keep(t *testing.T, name string, state connectors.State, tools ...string) {
	t.Helper()
	if err := f.store.Add(t.Context(), connectors.Connector{
		Name: name, Title: "Title of " + name, URL: "https://" + name + ".test/mcp", Transport: "streamable-http",
	}); err != nil {
		t.Fatal(err)
	}
	kept := make([]connectors.Tool, 0, len(tools))
	for i, tool := range tools {
		kept = append(kept, connectors.Tool{
			Position: i, Name: tool, Description: "Does " + tool, InputSchema: json.RawMessage(`{"type":"object"}`), State: state,
		})
	}
	if err := f.store.SetTools(t.Context(), name, kept); err != nil {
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
		{"a", []string{"x"}, "maybe", "There is no state maybe: a tool asks, is free or is off."},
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
	f.serve("srv.test", sdkTool("a", "Does a"), sdkTool("b", "Does b better"), sdkTool("d", "Does d"))

	got := must(t)(f.manager.Refresh(t.Context(), "srv"))

	if got != "Title of srv: new d; changed b; gone c." {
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

	if unknown != "No MCP server is connected as b." {
		t.Fatalf("Refresh of an unknown connector returned %q", unknown)
	}
	if !strings.HasPrefix(failing, "Title of srv did not answer: ") {
		t.Fatalf("Refresh of a failing server returned %q", failing)
	}
	if want := map[string]connectors.State{"a": "free"}; !reflect.DeepEqual(f.states(t, "srv"), want) {
		t.Fatalf("the states are %v, want %v", f.states(t, "srv"), want)
	}
}

func TestRemovingDeletesTheServerItsToolsAndItsSecret(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")
	if err := f.secrets.Put(t.Context(), "connector/a", `{"X-Key":"k"}`); err != nil {
		t.Fatal(err)
	}

	got := must(t)(f.manager.Remove(t.Context(), "a"))
	unknown := must(t)(f.manager.Remove(t.Context(), "a"))

	if got != "Title of a is removed." || unknown != "No MCP server is connected as a." {
		t.Fatalf("Remove returned %q, then %q", got, unknown)
	}
	f.expectNoConnectors(t)
	if _, err := f.secrets.Get(t.Context(), "connector/a"); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("the secret connector/a is kept (%v), want none", err)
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
	if err := f.store.Add(t.Context(), connectors.Connector{
		Name: "b", Title: "Title of b", URL: "https://b.test/mcp", Transport: "streamable-http",
		Headers: []connectors.Header{{Name: "X-Key", Description: "The key", Required: true}},
	}); err != nil {
		t.Fatal(err)
	}

	got := must(t)(f.manager.List(t.Context()))

	want := "a — Title of a, https://a.test/mcp\n  x: free\n  y: off\nb — Title of b, https://b.test/mcp, waits for a key"
	if empty != "No MCP server is connected." || got != want {
		t.Fatalf("List returned %q, then\n%s\nwant\n%s", empty, got, want)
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

func TestPipelineAnAddressOfAConnectedHostGetsItsOwnName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := f.store.Add(t.Context(), connectors.Connector{
		Name: "srv-test", Title: "srv.test", URL: "https://srv.test/other", Transport: "streamable-http",
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SetTools(t.Context(), "srv-test", nil); err != nil {
		t.Fatal(err)
	}
	f.serve("srv.test", sdkTool("find", "Finds"))

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	if want := "srv.test is connected as srv-test-mcp with 1 tools: find."; !strings.HasPrefix(got, want) {
		t.Fatalf("Connect returned %q, want it to begin %q", got, want)
	}
	if kept, err := f.store.Get(t.Context(), "srv-test"); err != nil || kept.URL != "https://srv.test/other" {
		t.Fatalf("the store holds srv-test as %+v, %v; want it at https://srv.test/other", kept, err)
	}
}

func TestPipelineAnApprovedConnectionDoesNotBecomeAnotherConnector(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("find", "Finds"))
	p := manager.NewProvider(f.manager)
	_, frozen := card(t, p, "connectors_connect", `{"server":"https://srv.test/mcp"}`)
	f.keep(t, "srv-test", connectors.Free, "x")

	got, err := p.Call(t.Context(), "connectors_connect", frozen)

	if want := "srv-test is connected at another address: https://srv-test.test/mcp."; err != nil || got.Content != want {
		t.Fatalf("the approved call returned %+v, %v; want %q", got, err, want)
	}
	if want := map[string]connectors.State{"x": connectors.Free}; !reflect.DeepEqual(f.states(t, "srv-test"), want) {
		t.Fatalf("the states are %v, want %v", f.states(t, "srv-test"), want)
	}
	if asked := f.hosts.requests("srv.test"); len(asked) != 0 {
		t.Fatalf("the server was asked %d requests, want none", len(asked))
	}
}

func TestPipelineANameIsNotFreeWhenTheStoreFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("find", "Finds"))

	got, err := f.over(t, brokenGet{Store: f.store, name: "srv-test"}, f.secrets).Connect(t.Context(), "https://srv.test/mcp")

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
	f.serve("srv.test", sdkTool("a", "Does a"))

	got, err := f.over(t, f.store, brokenSecrets{Memory: f.secrets, get: true}).Refresh(t.Context(), "srv")

	if !errors.Is(err, errBroken) || got != "" {
		t.Fatalf("Refresh returned %q, %v; want no text and the store's error", got, err)
	}
}

func TestPipelineARemovalThatFailsKeepsNoSecretWithoutItsConnector(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "a", connectors.Free, "x")

	_, err := f.over(t, f.store, brokenSecrets{Memory: f.secrets, del: true}).Remove(t.Context(), "a")

	if !errors.Is(err, errBroken) {
		t.Fatalf("Remove returned %v, want the store's error", err)
	}
	if _, err := f.store.Get(t.Context(), "a"); err != nil {
		t.Fatalf("the connector a is not kept (%v), want it kept", err)
	}
}
