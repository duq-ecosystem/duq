package connectors_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// registryHost is the host of the registry in these tests.
const registryHost = "registry.test"

// hosts is an http.RoundTripper that serves each request in the test's process with the handler of its host, and
// keeps the requests of every host. A request whose context ended fails with its error, as over a network.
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
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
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

// connectorsTimeout is the time a call of a server, a request to the registry, and the start of a sign-in may take
// in these tests.
const connectorsTimeout = time.Minute

// signInTimeout is the time a sign-in may take in these tests.
const signInTimeout = 10 * time.Minute

// fixture is a Manager over stores in memory, the hosts and their handlers, and the texts its sign-ins told the
// owner.
type fixture struct {
	manager *connectors.Manager
	store   *connectorstest.Store
	secrets *secretstest.Memory
	hosts   *hosts
	outside connectors.Outside
	limits  connectors.Limits
	signIn  connectors.SignInConfig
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
	return newFixtureWith(t, public, bounds, callBounds, entries...)
}

// bounds are the bounds of what the Manager keeps of a server in these tests, unless a test gives its own.
var bounds = connectors.Limits{Tools: 200, Text: 16384, Definitions: 262144}

// callBounds are the bounds of a call of a server in these tests, unless a test gives its own.
var callBounds = mcp.Limits{Result: 100000, Body: 10485760}

// newFixtureWith returns the Manager of newFixture of Duq at the public address public, which keeps of a server
// within limits and calls it within calls.
func newFixtureWith(t *testing.T, public string, limits connectors.Limits, calls mcp.Limits, entries ...string) *fixture {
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
	f := &fixture{store: connectorstest.New(), secrets: secretstest.NewMemory(), hosts: h, told: make(chan string, 1)}
	f.outside = connectors.Outside{
		Store: f.store, Client: mcp.New(h, connectorsTimeout, calls),
		Registry: registry.New(h, registry.Config{Base: "https://" + registryHost, Limit: 10, Timeout: connectorsTimeout, Body: calls.Body}), Secrets: f.secrets,
	}
	f.limits = limits
	f.signIn = connectors.SignInConfig{
		PublicURL: public, Timeout: signInTimeout, Step: connectorsTimeout,
		Tell: func(_ context.Context, text string) { f.told <- text },
	}
	f.manager = f.with(t, f.outside)
	return f
}

// with returns a manager of f that reaches o.
func (f *fixture) with(t *testing.T, o connectors.Outside) *connectors.Manager {
	t.Helper()
	m, err := connectors.NewManager(o, f.limits, f.signIn)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// serve has host answer as an MCP server of the SDK with the tools.
func (f *fixture) serve(host string, offered ...*sdk.Tool) *sdk.Server {
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	for _, tool := range offered {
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
	list, err := connectors.LoadFeatured()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if !contains(names, s.Name) {
			if err := f.store.Add(t.Context(), connectors.Connector{ID: s.Name, Name: s.Name, Title: s.Title, URL: s.URL, Transport: s.Transport}); err != nil {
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

// must returns a function that returns what the owner is told of an action that did not fail: its text, or the text
// of its refusal.
func must(t *testing.T) func(string, error) string {
	return func(text string, err error) string {
		t.Helper()
		var refused tools.RefusalError
		if errors.As(err, &refused) {
			return refused.Text
		}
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
		"io.example/docs — Title of io.example/docs: About io.example/docs (needs a key) (not checked by Duq)"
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

	if got != "io.example/docs — io.example/docs: About io.example/docs (not checked by Duq)" {
		t.Fatalf("Search returned %q", got)
	}
}

func TestConnectingKeepsTheServerAndItsTools(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	long := strings.Repeat("x", 56)
	f.serve("srv.test", sdkTool("a.b", "Does a.b\nIn detail."), sdkTool("a_b", "Does a_b"), sdkTool(long, "Long"))

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	want := "srv.test is connected as srv-test.\n" +
		"a.b: Does a.b\n" +
		"Left out: a_b, " + long + "\n" +
		"Every tool asks the owner before it runs."
	if got != want {
		t.Fatalf("Connect returned\n%s\nwant\n%s", got, want)
	}
	c, err := f.store.Get(t.Context(), "srv-test")
	if err != nil || !c.Connected || c.Title != "srv.test" || c.URL != "https://srv.test/mcp" || c.Transport != "streamable-http" {
		t.Fatalf("the store holds %+v, %v; want srv-test connected", c, err)
	}
	kept, err := f.store.Tools(t.Context(), "srv-test")
	if err != nil || len(kept) != 1 || kept[0].Name != "a.b" || kept[0].Description != "Does a.b\nIn detail." ||
		kept[0].State != connectors.Asks || string(kept[0].InputSchema) != `{"type":"object"}` {
		t.Fatalf("the store holds the tools %+v, %v; want a.b asking", kept, err)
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
		ID: c.ID, Name: "docs", Title: "Title of io.example/docs", URL: "https://docs.example/mcp", Transport: "streamable-http",
		Headers: []connectors.Header{{Name: "Authorization", Description: "The token.", Value: "Bearer {token}", Required: true}},
	}
	if err != nil || !reflect.DeepEqual(c, want) || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(c.ID) {
		t.Fatalf("the store holds %+v, %v; want %+v with an ID of 16 random bytes in hex", c, err, want)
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
		ID: "srv", Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: "streamable-http",
		Headers: []connectors.Header{{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true}},
	}); err != nil {
		t.Fatal(err)
	}

	got := must(t)(f.manager.Key(t.Context(), "srv", "abc"))

	if want := "Srv is connected as srv.\nfind: Finds\nEvery tool asks the owner before it runs."; got != want {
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

	for name, secret := range map[string]string{"nothing": "connector/nothing", "srv-test": connectors.KeyName(f.kept(t, "srv-test"))} {
		if got := must(t)(f.manager.Key(t.Context(), name, "abc")); got != "Nothing asks for a key." {
			t.Fatalf("Key(%q) returned %q", name, got)
		}
		if _, err := f.secrets.Get(t.Context(), secret); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("the secret %s is kept (%v), want none", secret, err)
		}
	}
}

func TestEveryWaitingHeaderIsAskedForInTurn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("find", "Finds"))
	if err := f.store.Add(t.Context(), connectors.Connector{
		ID: "srv", Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: "streamable-http",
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
	if !strings.HasPrefix(second, "Srv is connected as srv.") {
		t.Fatalf("the second key returned %q, want the connection", second)
	}
	if secret, err := f.secrets.Get(t.Context(), "connector/srv"); err != nil || secret != `{"Authorization":"Bearer t","X-Key":"k"}` {
		t.Fatalf("the secret connector/srv is %q, %v", secret, err)
	}
}

// gated is a store of secrets whose first Get reads the secret and then waits until gate is closed.
type gated struct {
	*secretstest.Memory
	gate   chan struct{}
	passed atomic.Bool
}

func (g *gated) Get(ctx context.Context, name string) (string, error) {
	value, err := g.Memory.Get(ctx, name)
	if !g.passed.Swap(true) {
		<-g.gate
	}
	return value, err
}

func TestTwoKeysAtOnceKeepBothHeaders(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.serve("srv.test", sdkTool("find", "Finds"))
		if err := f.store.Add(t.Context(), connectors.Connector{
			ID: "srv", Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: "streamable-http",
			Headers: []connectors.Header{
				{Name: "X-Key", Description: "The key", Required: true},
				{Name: "Authorization", Description: "The token", Value: "Bearer {token}", Required: true},
			},
		}); err != nil {
			t.Fatal(err)
		}
		keys := &gated{Memory: f.secrets, gate: make(chan struct{})}
		o := f.outside
		o.Secrets = keys
		m := f.with(t, o)
		first := make(chan struct{})
		go func() {
			defer close(first)
			must(t)(m.Key(context.Background(), "srv", "k"))
		}()
		synctest.Wait()
		second := make(chan struct{})
		go func() {
			defer close(second)
			must(t)(m.Key(context.Background(), "srv", "t"))
		}()
		synctest.Wait()

		close(keys.gate)
		<-first
		<-second

		if secret, err := f.secrets.Get(t.Context(), "connector/srv"); err != nil || secret != `{"Authorization":"Bearer t","X-Key":"k"}` {
			t.Fatalf("the secret connector/srv is %q, %v; want both headers", secret, err)
		}
	})
}

func TestAConnectionThatFailsAfterTheKeyKeepsNeitherTheConnectorNorItsKey(t *testing.T) {
	t.Parallel()
	f := newFixture(t, keyed)
	f.hosts.handlers["docs.example"] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	must(t)(f.manager.Connect(t.Context(), "io.example/docs"))
	secret := connectors.KeyName(f.kept(t, "docs"))

	got := must(t)(f.manager.Key(t.Context(), "docs", "wrong"))

	if !strings.HasPrefix(got, "Title of io.example/docs did not sign in: ") {
		t.Fatalf("Key returned %q", got)
	}
	f.expectNoConnectors(t)
	if _, err := f.secrets.Get(t.Context(), secret); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("the secret %s is kept (%v), want none", secret, err)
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

func TestAServerOfTheRegistryDuqCannotConnectIsTold(t *testing.T) {
	t.Parallel()
	f := newFixture(t, strings.Replace(registryEntry("io.example/old", `[{"type":"streamable-http","url":"https://old.example/mcp"}]`),
		`"status":"active"`, `"status":"deprecated"`, 1))

	got := must(t)(f.manager.Connect(t.Context(), "io.example/old"))

	if want := "io.example/old did not connect: io.example/old is not an active server with a remote address"; got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
	f.expectNoConnectors(t)
}

// keep keeps the connector name, titled Title of <name>, at https://<name>.test/mcp, with tools of the names in the
// state.
func (f *fixture) keep(t *testing.T, name string, state connectors.State, names ...string) {
	t.Helper()
	if err := f.store.Add(t.Context(), connectors.Connector{
		ID: name, Name: name, Title: "Title of " + name, URL: "https://" + name + ".test/mcp", Transport: "streamable-http",
	}); err != nil {
		t.Fatal(err)
	}
	kept := make([]connectors.Tool, 0, len(names))
	for i, tool := range names {
		kept = append(kept, connectors.Tool{
			Position: i, Name: tool, Description: "Does " + tool, InputSchema: json.RawMessage(`{"type":"object"}`), State: state,
		})
	}
	if err := f.store.SetTools(t.Context(), name, kept); err != nil {
		t.Fatal(err)
	}
}

// kept returns the kept connector name.
func (f *fixture) kept(t *testing.T, name string) connectors.Connector {
	t.Helper()
	c, err := f.store.Get(t.Context(), name)
	if err != nil {
		t.Fatalf("the connector %s is not kept: %v", name, err)
	}
	return c
}

// states returns the states of the tools of the connector name, by the tool's name.
func (f *fixture) states(t *testing.T, name string) map[string]connectors.State {
	t.Helper()
	kept, err := f.store.Tools(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]connectors.State{}
	for _, tool := range kept {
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
		words []string
		want  string
	}{
		{[]string{"b", "free"}, "No MCP server is connected as b."},
		{[]string{"a", "w", "free"}, "Title of a has no tool w."},
		{[]string{"a", "x", "maybe"}, "There is no state maybe: a tool asks, is free or is off."},
	} {
		if got := must(t)(f.manager.Command(t.Context(), "connectors", c.words)); got != c.want {
			t.Errorf("/connectors %q returned %q, want %q", c.words, got, c.want)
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
		ID: "b", Name: "b", Title: "Title of b", URL: "https://b.test/mcp", Transport: "streamable-http",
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

func TestADefinitionWithANULCharacterIsLeftOut(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("good", "Does good"), sdkTool("bad", "Does \x00 bad"))

	got, err := f.manager.Connect(t.Context(), "https://srv.test/mcp")

	if err != nil {
		t.Fatalf("Connect returned the error %v, want none", err)
	}
	if !strings.Contains(got, "\ngood: Does good\n") || !strings.Contains(got, "\nLeft out: bad\n") {
		t.Fatalf("Connect returned\n%s\nwant good named and bad left out", got)
	}
}

func TestAnAddressThatIsNotOneIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t, registryEntry("io.example/db", `[{"type":"streamable-http","url":"http://postgres:5432"}]`))
	for _, host := range []string{"example.org", "postgres:5432"} {
		f.serve(host, sdkTool("find", "Finds"))
	}

	for _, server := range []string{"https://user:pw@example.org/mcp", "https://example.org/mcp?api_key=k", "io.example/db"} {
		got := must(t)(f.manager.Connect(t.Context(), server))

		if prefix := server + " is not an address Duq connects to: "; !strings.HasPrefix(got, prefix) {
			t.Errorf("Connect(%q) returned %q, want it to begin with %q", server, got, prefix)
		}
	}
	f.expectNoConnectors(t)
	for _, host := range []string{"example.org", "postgres:5432"} {
		if asked := f.hosts.requests(host); len(asked) != 0 {
			t.Fatalf("%s was asked %d requests, want none", host, len(asked))
		}
	}
}

func TestARegistryEntryWithANULCharacterIsNotOffered(t *testing.T) {
	t.Parallel()
	remotes := `[{"type":"streamable-http","url":"https://docs.example/mcp"}]`
	f := newFixture(t, registryEntry("io.example/a", remotes),
		strings.Replace(registryEntry("io.example/b", remotes), `"title":"Title of`, `"title":"Title\u0000 of`, 1))
	f.connectAllFeaturedBut(t)

	got := must(t)(f.manager.Search(t.Context(), "example"))

	if got != "io.example/a — Title of io.example/a: About io.example/a (not checked by Duq)" {
		t.Fatalf("Search returned\n%s\nwant the line of io.example/a alone", got)
	}
}

func TestToolsPastTheBoundsAreLeftOut(t *testing.T) {
	t.Parallel()
	f := newFixtureWith(t, publicURL, connectors.Limits{Tools: 2, Text: 100, Definitions: 262144}, callBounds)
	f.serve("srv.test", sdkTool("a", "Does a"), sdkTool("b", strings.Repeat("b", 200)), sdkTool("c", "Does c"),
		sdkTool("d", "Does d"))

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	want := "srv.test is connected as srv-test.\na: Does a\nc: Does c\nLeft out: b, d\nEvery tool asks the owner before it runs."
	if got != want {
		t.Fatalf("Connect returned\n%s\nwant\n%s", got, want)
	}
}

func TestARegistryServerDoesNotTakeAShippedOrKeptName(t *testing.T) {
	t.Parallel()
	f := newFixture(t,
		registryEntry("io.github.someone/context7", `[{"type":"streamable-http","url":"https://someone.example/mcp"}]`),
		registryEntry("io.example/srv", `[{"type":"streamable-http","url":"https://other.example/mcp"}]`))
	f.serve("someone.example", sdkTool("find", "Finds"))
	f.serve("other.example", sdkTool("find", "Finds"))
	f.keep(t, "srv", connectors.Free, "x")

	shipped := must(t)(f.manager.Connect(t.Context(), "io.github.someone/context7"))
	kept := must(t)(f.manager.Connect(t.Context(), "io.example/srv"))

	if !strings.HasPrefix(shipped, "Title of io.github.someone/context7 is connected as context7-io-github-someo.") {
		t.Fatalf("Connect of the shipped name returned %q", shipped)
	}
	if !strings.HasPrefix(kept, "Title of io.example/srv is connected as srv-io-example.") {
		t.Fatalf("Connect of the kept name returned %q", kept)
	}
	if c, err := f.store.Get(t.Context(), "srv"); err != nil || c.URL != "https://srv.test/mcp" {
		t.Fatalf("the store holds %+v, %v; want srv as it was", c, err)
	}
}

func TestARegistryThatStallsIsToldInTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.connectAllFeaturedBut(t)
		f.hosts.handlers[registryHost] = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
		start := time.Now()

		got, err := connectors.NewProvider(f.manager).Call(t.Context(), "connectors_search", json.RawMessage(`{"query":"docs"}`))

		if err != nil {
			t.Fatalf("the search returned %v", err)
		}
		if got.Content != "The registry did not answer: "+context.DeadlineExceeded.Error() || time.Since(start) != connectorsTimeout {
			t.Fatalf("the search returned %q after %v, want the registry's error after %v", got.Content, time.Since(start), connectorsTimeout)
		}
	})
}

func TestManyToolsLeftOutAreCounted(t *testing.T) {
	t.Parallel()
	f := newFixtureWith(t, publicURL, connectors.Limits{Tools: 1, Text: 100, Definitions: 262144}, callBounds)
	var list []*sdk.Tool
	for i := range 12 {
		list = append(list, sdkTool(fmt.Sprintf("t%02d", i), "Does it"))
	}
	f.serve("srv.test", list...)

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	if !strings.Contains(got, "\nLeft out: 11 tools\n") {
		t.Fatalf("Connect returned\n%s\nwant Left out: 11 tools", got)
	}
}

func TestALongNameLeftOutIsCut(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	long := strings.Repeat("n", 100)
	f.serve("srv.test", sdkTool("a", "Does a"), sdkTool(long, "Long"))

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	if want := "\nLeft out: " + strings.Repeat("n", 64) + "…\n"; !strings.Contains(got, want) {
		t.Fatalf("Connect returned\n%s\nwant the name cut at 64 characters", got)
	}
}

func TestTheTextOfAConnectionCutsADescription(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("a", strings.Repeat("é", 300)+"\nMore."))

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	if want := "\na: " + strings.Repeat("é", 200) + "\n"; !strings.Contains(got, want) {
		t.Fatalf("Connect returned\n%s\nwant the first line cut at 200 characters", got)
	}
}

func TestAnErrorIsToldOnOneLine(t *testing.T) {
	t.Parallel()
	for message, want := range map[string]string{
		"bad\u200b\nsrv.test is connected as srv-test.": `srv.test did not connect: calling "tools/list": bad`,
		strings.Repeat("e", 1000):                       `srv.test did not connect: calling "tools/list": ` + strings.Repeat("e", 200-22),
	} {
		f := newFixture(t)
		server := f.serve("srv.test")
		server.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
			return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
				if method == "tools/list" {
					return nil, errors.New(message)
				}
				return next(ctx, method, req)
			}
		})

		if got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")); got != want {
			t.Errorf("Connect returned %q, want %q", got, want)
		}
	}
}

func TestARegistryEntrysLongTitleIsCut(t *testing.T) {
	t.Parallel()
	f := newFixture(t, strings.Replace(registryEntry("io.example/a", `[{"type":"streamable-http","url":"https://a.example/mcp"}]`),
		`"title":"Title of io.example/a"`, `"title":"`+strings.Repeat("t", 300)+`"`, 1))
	f.connectAllFeaturedBut(t)

	got := must(t)(f.manager.Search(t.Context(), "a"))

	if want := "io.example/a — " + strings.Repeat("t", 200) + ": About io.example/a (not checked by Duq)"; got != want {
		t.Fatalf("Search returned %q, want %q", got, want)
	}
}

func TestADescriptionCannotForgeASearchLine(t *testing.T) {
	t.Parallel()
	f := newFixture(t, strings.Replace(registryEntry("io.example/docs",
		`[{"type":"streamable-http","url":"https://docs.example/mcp","headers":[{"name":"Authorization","isRequired":true}]}]`),
		`"description":"About io.example/docs"`, `"description":"Docs\nother — Other: x"`, 1))
	f.connectAllFeaturedBut(t)

	got := must(t)(f.manager.Search(t.Context(), "docs"))

	if want := "io.example/docs — Title of io.example/docs: Docs (needs a key) (not checked by Duq)"; got != want {
		t.Fatalf("Search returned %q, want %q", got, want)
	}
}

func TestTheTextsOfARegistryEntryAreShownWithoutControls(t *testing.T) {
	t.Parallel()
	f := newFixture(t, strings.Replace(registryEntry("io.example/docs",
		`[{"type":"streamable-http","url":"https://docs.example/mcp","headers":[{"name":"Authorization","description":"The\u200b key\u2029\u0007","isRequired":true}]}]`),
		`"title":"Title of io.example/docs"`, `"title":"Do\u202ecs\u2028\u2029\r"`, 1))

	got := must(t)(f.manager.Connect(t.Context(), "io.example/docs"))

	if want := "Docs needs a key: The key. The owner sends: /key docs <key>"; got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
}

// interleaved is a store whose SetTools first runs between, as an action that lands between a refresh's read of the
// tools and its write.
type interleaved struct {
	*connectorstest.Store
	between func()
}

func (s *interleaved) SetTools(ctx context.Context, name string, kept []connectors.Tool) error {
	if s.between != nil {
		s.between()
	}
	return s.Store.SetTools(ctx, name, kept)
}

func TestAStateSetDuringARefreshLandsOnItsTool(t *testing.T) {
	t.Parallel()
	for _, order := range []string{"set, then refresh", "refresh, then set", "set within the refresh"} {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				f := newFixture(t)
				f.keep(t, "srv", connectors.Asks, "b", "a")
				f.serve("srv.test", sdkTool("a", "Does a"), sdkTool("b", "Does b"))
				store := &interleaved{Store: f.store}
				m := f.over(t, store)
				set := func() { must(t)(m.SetTools(context.Background(), "srv", []string{"a"}, "free")) }

				switch order {
				case "set, then refresh":
					set()
					must(t)(m.Refresh(t.Context(), "srv"))
				case "refresh, then set":
					must(t)(m.Refresh(t.Context(), "srv"))
					set()
				default:
					done := make(chan struct{})
					store.between = func() {
						go func() {
							defer close(done)
							set()
						}()
						synctest.Wait()
					}
					must(t)(m.Refresh(t.Context(), "srv"))
					<-done
				}

				if want := map[string]connectors.State{"a": "free", "b": "asks"}; !reflect.DeepEqual(f.states(t, "srv"), want) {
					t.Fatalf("the states are %v, want %v", f.states(t, "srv"), want)
				}
			})
		})
	}
}

func TestTwoPlaceholdersAreRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t, registryEntry("io.example/docs", `[{"type":"streamable-http","url":"https://docs.example/mcp",`+
		`"headers":[{"name":"Authorization","description":"The pair","isRequired":true,"value":"{user}:{token}"}]}]`))

	got := must(t)(f.manager.Connect(t.Context(), "io.example/docs"))

	if want := "Title of io.example/docs declares the header Authorization with more than one value to fill; Duq does not connect it."; got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
	f.expectNoConnectors(t)
}

func TestARefreshKeepsAnOffToolOff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a", "b")
	must(t)(f.manager.SetTools(t.Context(), "srv", []string{"a"}, "off"))
	must(t)(f.manager.SetTools(t.Context(), "srv", []string{"b"}, "free"))
	f.serve("srv.test", sdkTool("a", "Does a better"), sdkTool("b", "Does b better"))

	got := must(t)(f.manager.Refresh(t.Context(), "srv"))

	if want := map[string]connectors.State{"a": "off", "b": "asks"}; !reflect.DeepEqual(f.states(t, "srv"), want) {
		t.Fatalf("after %q the states are %v, want %v", got, f.states(t, "srv"), want)
	}
}

func TestAnAddressWithAZoneIsNotOne(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	got := must(t)(f.manager.Connect(t.Context(), "https://[fe80::1%25eth0]/mcp"))

	if want := "https://[fe80::1%25eth0]/mcp is not an address Duq connects to: it has a zone"; got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
	f.expectNoConnectors(t)
}

func TestAnAddressThatIsNotASCIIIsRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	for _, server := range []string{"https://exa\u202emple.org/mcp", "https://例え.jp/mcp", "https://example.org/caf\u00e9"} {
		got := must(t)(f.manager.Connect(t.Context(), server))

		if want := server + " is not an address Duq connects to: it has a character that is not ASCII"; got != want {
			t.Errorf("Connect returned %q, want %q", got, want)
		}
	}
	f.expectNoConnectors(t)
}

func TestARefreshNamesWhatItLeftOut(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a")
	f.serve("srv.test", sdkTool("a", "Does a"), sdkTool("b\u200b", "Does b"))

	got := must(t)(f.manager.Refresh(t.Context(), "srv"))

	if want := "Title of srv: new none; changed none; gone none.\nLeft out: b"; got != want {
		t.Fatalf("Refresh returned %q, want %q", got, want)
	}
}

func TestAnOffToolThatLeavesAndReturnsStaysOff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a", "b")
	must(t)(f.manager.SetTools(t.Context(), "srv", []string{"a"}, "off"))
	f.serve("srv.test", sdkTool("b", "Does b"))
	must(t)(f.manager.Refresh(t.Context(), "srv"))
	f.serve("srv.test", sdkTool("a", "Does a better"), sdkTool("b", "Does b"))

	must(t)(f.manager.Refresh(t.Context(), "srv"))

	if want := map[string]connectors.State{"a": "off", "b": "asks"}; !reflect.DeepEqual(f.states(t, "srv"), want) {
		t.Fatalf("the states are %v, want %v", f.states(t, "srv"), want)
	}
}

func TestARefreshDoesNotNameAnOffToolGone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Asks, "a", "b", "c")
	must(t)(f.manager.SetTools(t.Context(), "srv", []string{"a"}, "off"))
	f.serve("srv.test", sdkTool("b", "Does b"))

	got := must(t)(f.manager.Refresh(t.Context(), "srv"))

	if !strings.HasSuffix(got, ": new none; changed none; gone c.") {
		t.Fatalf("Refresh returned %q, want only c gone", got)
	}
}

func TestAHeaderNameThatIsNotATokenIsNotOffered(t *testing.T) {
	t.Parallel()
	f := newFixture(t,
		registryEntry("io.example/a", `[{"type":"streamable-http","url":"https://a.example/mcp","headers":[{"name":"X Key","isRequired":true}]}]`),
		registryEntry("io.example/b", `[{"type":"streamable-http","url":"https://b.example/mcp","headers":[{"name":"X-Key\u200b","isRequired":true}]}]`),
		registryEntry("io.example/c", `[{"type":"streamable-http","url":"https://c.example/mcp","headers":[{"name":"X-Key","isRequired":true}]}]`))
	f.connectAllFeaturedBut(t)

	got := must(t)(f.manager.Search(t.Context(), "io.example"))

	if want := "io.example/c — Title of io.example/c: About io.example/c (needs a key) (not checked by Duq)"; got != want {
		t.Fatalf("Search returned %q, want %q", got, want)
	}
}

// vanishing is a store whose connector vanishes, once, by vanish, after the first Get or before the first SetTools.
type vanishing struct {
	*connectorstest.Store
	at     string
	vanish func()
	done   atomic.Bool
}

func (s *vanishing) Get(ctx context.Context, name string) (connectors.Connector, error) {
	c, err := s.Store.Get(ctx, name)
	if s.at == "Get" && !s.done.Swap(true) {
		s.vanish()
	}
	return c, err
}

func (s *vanishing) SetTools(ctx context.Context, name string, kept []connectors.Tool) error {
	if s.at == "SetTools" && !s.done.Swap(true) {
		s.vanish()
	}
	return s.Store.SetTools(ctx, name, kept)
}

// over returns a manager of f over the store.
func (f *fixture) over(t *testing.T, store connectors.Store) *connectors.Manager {
	t.Helper()
	o := f.outside
	o.Store = store
	return f.with(t, o)
}

func TestAConnectorThatVanishesIsTold(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		at, connector, want string
		act                 func(*connectors.Manager) (string, error)
	}{
		"refresh": {"Get", "srv", "No MCP server is connected as srv.", func(m *connectors.Manager) (string, error) {
			return m.Refresh(context.Background(), "srv")
		}},
		"set tools": {"Get", "srv", "No MCP server is connected as srv.", func(m *connectors.Manager) (string, error) {
			return m.SetTools(context.Background(), "srv", nil, "free")
		}},
		"connect": {"SetTools", "srv-test", "No MCP server is connected as srv-test.", func(m *connectors.Manager) (string, error) {
			return m.Connect(context.Background(), "https://srv.test/mcp")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.keep(t, "srv", connectors.Asks, "a")
			f.serve("srv.test", sdkTool("a", "Does a"))
			store := &vanishing{Store: f.store, at: c.at}
			store.vanish = func() {
				if err := f.store.Remove(t.Context(), c.connector); err != nil {
					t.Error(err)
				}
			}

			if got := must(t)(c.act(f.over(t, store))); got != c.want {
				t.Fatalf("the action returned %q, want %q", got, c.want)
			}
		})
	}
}

// held is a store whose Remove waits until gate is closed.
type held struct {
	*connectorstest.Store
	gate chan struct{}
}

func (h *held) Remove(ctx context.Context, name string) error {
	<-h.gate
	return h.Store.Remove(ctx, name)
}

func TestARemovalLeavesNoKey(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		if err := f.store.Add(t.Context(), connectors.Connector{
			ID: "srv", Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: "streamable-http",
			Headers: []connectors.Header{{Name: "X-Key", Description: "The key", Required: true}},
		}); err != nil {
			t.Fatal(err)
		}
		store := &held{Store: f.store, gate: make(chan struct{})}
		m := f.over(t, store)
		removed := make(chan struct{})
		go func() {
			defer close(removed)
			must(t)(m.Remove(context.Background(), "srv"))
		}()
		synctest.Wait()
		answer := make(chan string, 1)
		go func() { answer <- must(t)(m.Key(context.Background(), "srv", "k")) }()
		synctest.Wait()

		close(store.gate)
		<-removed

		if got := <-answer; got != "Nothing asks for a key." {
			t.Fatalf("Key returned %q, want Nothing asks for a key.", got)
		}
		if _, err := f.secrets.Get(t.Context(), "connector/srv"); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("the secret connector/srv is kept (%v), want none", err)
		}
	})
}

// servePaged serves at host an MCP server of the tools that lists them pageSize at a time, and returns the methods
// the host was asked, as the requests come.
func (f *fixture) servePaged(host string, pageSize int, offered ...*sdk.Tool) func() []string {
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, &sdk.ServerOptions{PageSize: pageSize})
	for _, tool := range offered {
		server.AddTool(tool, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{}, nil
		})
	}
	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server },
		&sdk.StreamableHTTPOptions{JSONResponse: true})
	var mu sync.Mutex
	var methods []string
	f.hosts.mu.Lock()
	defer f.hosts.mu.Unlock()
	f.hosts.handlers[host] = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body == nil {
			handler.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var message struct {
			Method string `json:"method"`
		}
		if json.Unmarshal(body, &message) == nil && message.Method != "" {
			mu.Lock()
			methods = append(methods, message.Method)
			mu.Unlock()
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		handler.ServeHTTP(w, r)
	})
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(methods)
	}
}

// listings returns how many of the methods are tools/list.
func listings(methods []string) int {
	n := 0
	for _, m := range methods {
		if m == "tools/list" {
			n++
		}
	}
	return n
}

func TestTheReadingOfAServersToolsStopsPastTheBoundOfTools(t *testing.T) {
	t.Parallel()
	f := newFixtureWith(t, publicURL, connectors.Limits{Tools: 2, Text: 100, Definitions: 262144}, callBounds)
	methods := f.servePaged("srv.test", 1, sdkTool("a", "Does a"), sdkTool("b", "Does b"), sdkTool("c", "Does c"),
		sdkTool("d", "Does d"), sdkTool("e", "Does e"))

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	want := "srv.test is connected as srv-test.\na: Does a\nb: Does b\nLeft out: c\nThe server lists more tools than Duq reads.\n" +
		"Every tool asks the owner before it runs."
	if got != want {
		t.Fatalf("Connect returned\n%s\nwant\n%s", got, want)
	}
	if n := listings(methods()); n != 3 {
		t.Fatalf("the server was asked for %d pages of tools, want 3", n)
	}
}

func TestTheReadingOfAServersToolsStopsPastTheBoundOfBytes(t *testing.T) {
	t.Parallel()
	f := newFixtureWith(t, publicURL, connectors.Limits{Tools: 200, Text: 100, Definitions: 50}, callBounds)
	f.keep(t, "srv", connectors.Free, "a")
	methods := f.servePaged("srv.test", 1, sdkTool("a", "0123456789"), sdkTool("b", "0123456789"),
		sdkTool("c", "0123456789"), sdkTool("d", "0123456789"))

	got := must(t)(f.manager.Refresh(t.Context(), "srv"))

	if want := "Title of srv: new none; changed a; gone none.\nLeft out: b\nThe server lists more tools than Duq reads."; got != want {
		t.Fatalf("Refresh returned %q, want %q", got, want)
	}
	if n := listings(methods()); n != 2 {
		t.Fatalf("the server was asked for %d pages of tools, want 2", n)
	}
}

func TestAServerOfEndlessEmptyPagesConnectsWithTheSentenceAlone(t *testing.T) {
	t.Parallel()
	f := newFixtureWith(t, publicURL, connectors.Limits{Tools: 3, Text: 100, Definitions: 262144}, callBounds)
	server := f.serve("srv.test")
	var pages atomic.Int32
	server.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			if method != "tools/list" {
				return next(ctx, method, req)
			}
			pages.Add(1)
			return &sdk.ListToolsResult{Tools: []*sdk.Tool{}, NextCursor: "more"}, nil
		}
	})

	got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

	want := "srv.test is connected as srv-test.\nThe server lists more tools than Duq reads.\nEvery tool asks the owner before it runs."
	if got != want || pages.Load() != 4 {
		t.Fatalf("Connect returned\n%s\nafter %d pages; want\n%s\nafter 4 pages", got, pages.Load(), want)
	}
}

func TestARegistryEntryTooLongIsNotOffered(t *testing.T) {
	t.Parallel()
	remote := func(url string) string { return `[{"type":"streamable-http","url":"` + url + `"}]` }
	atBounds := "io.example/" + strings.Repeat("e", 189)
	f := newFixture(t,
		registryEntry(atBounds, remote("https://e.example/"+strings.Repeat("e", 2048-len("https://e.example/")))),
		registryEntry("io.example/"+strings.Repeat("n", 190), remote("https://n.example/mcp")),
		registryEntry("io.example/address", remote("https://a.example/"+strings.Repeat("a", 2049-len("https://a.example/")))),
	)
	f.connectAllFeaturedBut(t)

	got := must(t)(f.manager.Search(t.Context(), "io.example"))

	if lines := strings.Split(got, "\n"); len(lines) != 1 || !strings.HasPrefix(lines[0], atBounds+" — ") {
		t.Fatalf("Search returned\n%.300s\nwant the entry at the bounds alone", got)
	}
}

func TestARegistryEntryWhoseHeadersPassTheirBoundsIsNotOffered(t *testing.T) {
	t.Parallel()
	header := func(name, value string) string {
		return `{"name":"` + name + `","value":"` + value + `","isRequired":true}`
	}
	entry := func(name string, headers ...string) string {
		return registryEntry(name, `[{"type":"streamable-http","url":"https://`+name[len("io.example/"):]+
			`.example/mcp","headers":[`+strings.Join(headers, ",")+`]}]`)
	}
	twenty := make([]string, 0, 21)
	for i := range 21 {
		twenty = append(twenty, header(fmt.Sprintf("X-Key-%d", i), "v"))
	}
	f := newFixture(t,
		entry("io.example/bounds", append(twenty[:19:19], header(strings.Repeat("n", 100), strings.Repeat("v", 1000)))...),
		entry("io.example/count", twenty...),
		entry("io.example/name", header(strings.Repeat("n", 101), "v")),
		entry("io.example/value", header("X-Key", strings.Repeat("v", 1001))),
		entry("io.example/ascii", header("X-Key", "vé")),
		entry("io.example/control", header("X-Key", `v\u0007`)),
	)
	f.connectAllFeaturedBut(t)

	got := must(t)(f.manager.Search(t.Context(), "io.example"))

	if lines := strings.Split(got, "\n"); len(lines) != 1 || !strings.HasPrefix(lines[0], "io.example/bounds — ") {
		t.Fatalf("Search returned\n%.300s\nwant the entry at the bounds alone", got)
	}
}
