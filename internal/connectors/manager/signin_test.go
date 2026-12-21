package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// authHost is the host of the authorization server in these tests.
const authHost = "auth.test"

// authServer is the authorization server of these tests at authHost. It gives the token for the code "code" and
// for the refresh token "r", the renewed token; without one it refuses the renewal with the error refusal, or
// invalid_grant.
type authServer struct {
	// cimd reports whether it knows a client by its Client ID Metadata Document; otherwise it registers clients.
	cimd    bool
	token   string
	renewed string
	refusal string

	mu            sync.Mutex
	registrations []oauthex.ClientRegistrationMetadata
	// renewals counts the renewals asked for; the refresh token renews once.
	renewals int
}

// authorize has authHost answer as the authorization server a.
func (f *fixture) authorize(t *testing.T, a *authServer) *authServer {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		meta := oauthex.AuthServerMeta{
			Issuer: "https://" + authHost, AuthorizationEndpoint: "https://" + authHost + "/authorize",
			TokenEndpoint: "https://" + authHost + "/token", ResponseTypesSupported: []string{"code"},
			CodeChallengeMethodsSupported: []string{"S256"}, ClientIDMetadataDocumentSupported: a.cimd,
		}
		if !a.cimd {
			meta.RegistrationEndpoint = "https://" + authHost + "/register"
		}
		writeJSON(t, w, http.StatusOK, meta)
	})
	mux.HandleFunc("POST /register", func(w http.ResponseWriter, r *http.Request) {
		var m oauthex.ClientRegistrationMetadata
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			t.Error(err)
		}
		a.mu.Lock()
		a.registrations = append(a.registrations, m)
		a.mu.Unlock()
		writeJSON(t, w, http.StatusCreated, map[string]any{
			"client_id": "registered", "redirect_uris": m.RedirectURIs, "token_endpoint_auth_method": "none",
		})
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.FormValue("grant_type") == "authorization_code" && r.FormValue("code") == "code":
			writeJSON(t, w, http.StatusOK, map[string]any{
				"access_token": a.token, "token_type": "Bearer", "refresh_token": "r", "expires_in": 3600,
			})
		case r.FormValue("grant_type") == "refresh_token" && r.FormValue("refresh_token") == "r" && a.renewed != "" && a.renew():
			writeJSON(t, w, http.StatusOK, map[string]any{
				"access_token": a.renewed, "token_type": "Bearer", "refresh_token": "r", "expires_in": 3600,
			})
		case a.refusal != "":
			writeJSON(t, w, http.StatusBadRequest, map[string]any{"error": a.refusal})
		default:
			writeJSON(t, w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
		}
	})
	f.hosts.mu.Lock()
	defer f.hosts.mu.Unlock()
	f.hosts.handlers[authHost] = mux
	return a
}

// renew counts a renewal and reports whether it is the first.
func (a *authServer) renew() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.renewals++
	return a.renewals == 1
}

// writeJSON writes body as JSON with the status.
func writeJSON(t *testing.T, w http.ResponseWriter, status int, body any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Error(err)
	}
}

// protect has srv.test answer at /mcp as an MCP server of the SDK with the tools that lets in the bearer of one of the
// tokens only, and names authHost in its resource metadata.
func (f *fixture) protect(t *testing.T, tokens []string, tools ...*sdk.Tool) {
	t.Helper()
	const host = "srv.test"
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	for _, tool := range tools {
		server.AddTool(tool, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "done"}}}, nil
		})
	}
	verify := func(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		if !slices.Contains(tokens, token) {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{Expiration: time.Now().Add(time.Hour)}, nil
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: "https://" + host + "/.well-known/oauth-protected-resource/mcp",
	})(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server },
		&sdk.StreamableHTTPOptions{JSONResponse: true})))
	mux.Handle("/.well-known/oauth-protected-resource/mcp", auth.ProtectedResourceMetadataHandler(
		&oauthex.ProtectedResourceMetadata{Resource: "https://" + host + "/mcp", AuthorizationServers: []string{"https://" + authHost}}))
	f.hosts.mu.Lock()
	defer f.hosts.mu.Unlock()
	f.hosts.handlers[host] = mux
}

// link returns the link of the text of a sign-in that begins with prefix, parsed.
func link(t *testing.T, text, prefix string) *url.URL {
	t.Helper()
	rest, ok := strings.CutPrefix(text, prefix)
	if !ok {
		t.Fatalf("the text is %q, want it to begin with %q", text, prefix)
	}
	u, err := url.Parse(rest)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// expire waits until the sign-ins under way end at their time; a synctest bubble ends only with its goroutines.
func (f *fixture) expire() {
	<-f.told
}

func TestTheLinkCarriesWhatTheSpecificationAsks(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))

		got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

		u := link(t, got, "srv.test asks for a sign-in. The owner opens: ")
		q := u.Query()
		if u.Host != authHost || q.Get("client_id") != publicURL+"/oauth/client.json" ||
			q.Get("redirect_uri") != publicURL+"/oauth/callback" || q.Get("code_challenge_method") != "S256" ||
			q.Get("resource") != "https://srv.test/mcp" || q.Get("state") == "" {
			t.Fatalf("the link is %s, want the authorization address of the specification", u)
		}
		f.expire()
	})
}

// code gives the sign-in of the state the code "code" as the callback does, and reports whether the state was known.
func (f *fixture) code(state string) bool {
	return f.signIns.Authorize(state, connectors.Authorization{Code: "code", State: state})
}

// signIn gives the sign-in of the state the code "code" and fails the test unless the state was known.
func (f *fixture) signIn(t *testing.T, state string) {
	t.Helper()
	if !f.code(state) {
		t.Fatalf("the state %q is not known", state)
	}
}

func TestTheCallbackFinishesTheConnection(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")

		f.signIn(t, state)

		want := "srv.test is connected as srv-test with 1 tools: find.\nEvery tool asks the owner before it runs."
		if told := <-f.told; told != want {
			t.Fatalf("the owner was told %q, want %q", told, want)
		}
		c, err := f.store.Get(t.Context(), "srv-test")
		if err != nil || !c.Connected {
			t.Fatalf("the store holds %+v, %v; want srv-test connected", c, err)
		}
		if tools := f.states(t, "srv-test"); !reflect.DeepEqual(tools, map[string]connectors.State{"find": connectors.Asks}) {
			t.Fatalf("the connector has the tools %v, want find asking", tools)
		}
	})
}

func TestAServerWithoutAClientIDMetadataDocumentRegistersDuq(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		a := f.authorize(t, &authServer{token: "t1"})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))

		got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

		u := link(t, got, "srv.test asks for a sign-in. The owner opens: ")
		a.mu.Lock()
		registrations := a.registrations
		a.mu.Unlock()
		if len(registrations) != 1 || registrations[0].ClientName != "Duq" ||
			!slices.Equal(registrations[0].RedirectURIs, []string{publicURL + "/oauth/callback"}) {
			t.Fatalf("the authorization server received the registrations %+v, want one of Duq", registrations)
		}
		if u.Query().Get("client_id") != "registered" {
			t.Fatalf("the link is %s, want the client_id the registration returned", u)
		}
		f.expire()
	})
}

func TestASecondRequestGetsTheSameLink(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
		first := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))
		asked := len(f.hosts.requests(authHost))

		second := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

		if second != first {
			t.Fatalf("the second request was answered %q, want %q", second, first)
		}
		if again := len(f.hosts.requests(authHost)); again != asked {
			t.Fatalf("the authorization server was asked %d more requests, want none", again-asked)
		}
		f.expire()
	})
}

func TestCloseReturnsOnlyAfterTheSignInUnderWayEnded(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		authorization := f.hosts.handlers[authHost]
		var exchanged atomic.Bool
		f.hosts.handlers[authHost] = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/token" {
				authorization.ServeHTTP(w, r)
				return
			}
			<-r.Context().Done()
			exchanged.Store(true)
			w.WriteHeader(http.StatusServiceUnavailable)
		})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")
		f.signIn(t, state)
		synctest.Wait()

		f.signIns.Close()

		if !exchanged.Load() {
			t.Fatal("Close returned while the sign-in still waited for its token")
		}
	})
}

func TestAnUnknownStateIsRefused(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")

		unknown, first, second := f.code("unknown"), f.code(state), f.code(state)

		if unknown || !first || second {
			t.Fatalf("the states unknown, known and known again were known: %v, %v, %v; want false, true, false", unknown, first, second)
		}
		<-f.told
	})
}

func TestARefusalOfTheServiceIsTold(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")

		known, err := f.signIns.Refuse(state, "access_denied")

		if !known || err == nil || err.Error() != "the service refused: access_denied" {
			t.Fatalf("Refuse returned %v, %v; want the state known and the refusal", known, err)
		}
		if told, want := <-f.told, "srv.test did not sign in: the service refused: access_denied"; told != want {
			t.Fatalf("the owner was told %q, want %q", told, want)
		}
	})
}

func TestARemovedConnectorKeepsNoToken(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")
		must(t)(f.manager.Remove(t.Context(), "srv-test"))

		if f.code(state) {
			t.Fatal("the state of a removed connector is known")
		}
		synctest.Wait()
		if _, err := f.secrets.Get(t.Context(), "oauth/srv-test"); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("the secret oauth/srv-test is kept (%v), want none", err)
		}
	})
}

func TestAFailingTokenEndpointIsNotASignOut(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.hosts.handlers[authHost] = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, "t0", "1999-01-01T00:00:00Z")

		got, err := manager.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

		if err != nil || !got.IsError || !strings.HasPrefix(got.Content, "Title of srv did not answer: ") {
			t.Fatalf("Call returned %+v, %v; want the call's error", got, err)
		}
		for _, r := range f.hosts.requests(authHost) {
			if r.URL.Path != "/token" {
				t.Fatalf("the authorization server was asked %s, want no sign-in", r.URL)
			}
		}
	})
}

// grant keeps a sign-in of the connector srv with the access token, the refresh token "r" and the expiry.
func (f *fixture) grant(t *testing.T, token, expiry string) {
	t.Helper()
	value := `{"client_id":"` + publicURL + `/oauth/client.json","client_secret":"","token_url":"https://` + authHost +
		`/token","auth_style":0,"token":{"access_token":"` + token + `","token_type":"Bearer","refresh_token":"r","expiry":"` +
		expiry + `"}}`
	if err := f.secrets.Put(t.Context(), "oauth/srv", value); err != nil {
		t.Fatal(err)
	}
}

// keptToken returns the access token of the kept sign-in of the connector srv.
func (f *fixture) keptToken(t *testing.T) string {
	t.Helper()
	var kept struct {
		Token struct {
			AccessToken string `json:"access_token"`
		} `json:"token"`
	}
	value, err := f.secrets.Get(t.Context(), "oauth/srv")
	if err != nil || json.Unmarshal([]byte(value), &kept) != nil {
		t.Fatalf("the secret oauth/srv is %q, %v; want a grant", value, err)
	}
	return kept.Token.AccessToken
}

// never is the expiry of a token that does not expire.
const never = "0001-01-01T00:00:00Z"

// bearers returns the Authorization headers of the requests to host.
func (f *fixture) bearers(host string) []string {
	requests := f.hosts.requests(host)
	out := make([]string, 0, len(requests))
	for _, r := range requests {
		out = append(out, r.Header.Get("Authorization"))
	}
	return out
}

func TestTheTokenGoesWithEveryCallAndNowhereElse(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, "t1", never)

	got, err := manager.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

	if err != nil || got.Content != "done" {
		t.Fatalf("Call returned %+v, %v; want the server's text", got, err)
	}
	for _, bearer := range f.bearers("srv.test") {
		if bearer != "Bearer t1" {
			t.Fatalf("a request to the server had the Authorization %q, want Bearer t1", bearer)
		}
	}
	list, err := f.store.List(t.Context())
	tools := f.states(t, "srv")
	if kept := fmt.Sprint(list, tools, got); err != nil || strings.Contains(kept, "t1") {
		t.Fatalf("the store or the result holds the token: %s, %v", kept, err)
	}
}

func TestARenewedTokenIsKept(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.authorize(t, &authServer{cimd: true, token: "t1", renewed: "t2"})
	f.protect(t, []string{"t2"}, sdkTool("find", "Finds"))
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, "t1", "2000-01-01T00:00:00Z")

	got, err := manager.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

	if err != nil || got.Content != "done" {
		t.Fatalf("Call returned %+v, %v; want the server's text", got, err)
	}
	if bearers := f.bearers("srv.test"); len(bearers) == 0 || slices.ContainsFunc(bearers, func(b string) bool { return b != "Bearer t2" }) {
		t.Fatalf("the requests to the server had the Authorization %q, want Bearer t2", bearers)
	}
	if token := f.keptToken(t); token != "t2" {
		t.Fatalf("the kept token is %q, want t2", token)
	}
}

func TestPipelineOfTwoSessionsOnlyTheFirstRenewsAToken(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		a := f.authorize(t, &authServer{cimd: true, token: "t1", renewed: "t2"})
		f.protect(t, []string{"t2"}, sdkTool("find", "Finds"))
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, "t1", "1999-01-01T00:00:00Z")
		p := manager.NewProvider(f.manager)

		var wg sync.WaitGroup
		results := make([]string, 2)
		for i := range results {
			wg.Go(func() {
				got, err := p.Call(t.Context(), "srv_find", json.RawMessage(`{}`))
				if err != nil {
					t.Error(err)
				}
				results[i] = got.Content
			})
		}
		wg.Wait()

		if !reflect.DeepEqual(results, []string{"done", "done"}) {
			t.Fatalf("the calls returned %q, want both the server's text", results)
		}
		if a.renewals != 1 {
			t.Fatalf("the token endpoint was asked to renew %d times, want once", a.renewals)
		}
		if token := f.keptToken(t); token != "t2" {
			t.Fatalf("the kept token is %q, want the renewed t2", token)
		}
	})
}

func TestRemovingTheConnectorDeletesItsSignIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, "t1", never)

	must(t)(f.manager.Remove(t.Context(), "srv"))

	if _, err := f.secrets.Get(t.Context(), "oauth/srv"); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("the secret oauth/srv is kept (%v), want none", err)
	}
}

func TestACallOfAServerThatSignedDuqOutGivesALink(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, "t0", "1999-01-01T00:00:00Z")

		got, err := manager.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

		if err != nil {
			t.Fatal(err)
		}
		state := link(t, got.Content, "Title of srv asks for a sign-in again. The owner opens: ").Query().Get("state")
		if states := f.states(t, "srv"); !reflect.DeepEqual(states, map[string]connectors.State{"find": connectors.Free}) {
			t.Fatalf("the connector has the tools %v, want find free", states)
		}
		f.signIn(t, state)
		if told := <-f.told; told != "Title of srv is signed in." {
			t.Fatalf("the owner was told %q, want that the server is signed in", told)
		}
		if states := f.states(t, "srv"); !reflect.DeepEqual(states, map[string]connectors.State{"find": connectors.Free}) {
			t.Fatalf("after the sign-in the connector has the tools %v, want find free", states)
		}
	})
}

func TestASignInNobodyFinishedIsTold(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
		must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))
		start := time.Now()

		told := <-f.told

		if want := "srv.test was not signed in to: the link is no longer good. Ask Duq to connect it again."; told != want {
			t.Fatalf("the owner was told %q, want %q", told, want)
		}
		if waited := time.Since(start); waited != signInTimeout {
			t.Fatalf("the owner was told after %v, want %v", waited, signInTimeout)
		}
		want := "srv-test — srv.test, https://srv.test/mcp, waits for a sign-in"
		if got := must(t)(f.manager.List(t.Context())); got != want {
			t.Fatalf("List returned %q, want %q", got, want)
		}
	})
}

func TestAServerThatStallsItsSignInIsToldInTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.hosts.handlers["srv.test"] = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/mcp" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			<-r.Context().Done()
		})
		start := time.Now()

		got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

		if want := "srv.test did not sign in: its sign-in did not start in time"; got != want {
			t.Fatalf("Connect returned %q, want %q", got, want)
		}
		if waited := time.Since(start); waited != timeout {
			t.Fatalf("Connect returned after %v, want %v", waited, timeout)
		}
		f.expectNoConnectors(t)
	})
}

func TestAKeptServerThatIsNotConnectedIsGoneOnWith(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("find", "Finds"))
	if err := f.store.Add(t.Context(), connectors.Connector{
		Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: "streamable-http",
	}); err != nil {
		t.Fatal(err)
	}

	got := must(t)(f.manager.Connect(t.Context(), "srv"))

	if want := "Srv is connected as srv with 1 tools: find.\nEvery tool asks the owner before it runs."; got != want {
		t.Fatalf("Connect returned %q, want %q", got, want)
	}
}

func TestACallWhoseRenewalIsRefusedGivesALink(t *testing.T) {
	t.Parallel()
	for _, refusal := range []string{"invalid_grant"} {
		t.Run(refusal, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				f := newFixture(t)
				f.authorize(t, &authServer{cimd: true, token: "t1", refusal: refusal})
				f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
				f.keep(t, "srv", connectors.Free, "find")
				f.grant(t, "t0", "1999-01-01T00:00:00Z")

				got, err := manager.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

				if err != nil {
					t.Fatal(err)
				}
				state := link(t, got.Content, "Title of srv asks for a sign-in again. The owner opens: ").Query().Get("state")
				f.signIn(t, state)
				if told := <-f.told; told != "Title of srv is signed in." {
					t.Fatalf("the owner was told %q, want that the server is signed in", told)
				}
				if states := f.states(t, "srv"); !reflect.DeepEqual(states, map[string]connectors.State{"find": connectors.Free}) {
					t.Fatalf("the connector has the tools %v, want find free", states)
				}
				if token := f.keptToken(t); token != "t1" {
					t.Fatalf("the kept token is %q, want the new token t1", token)
				}
			})
		})
	}
}

// countedRemove is the store of connectors in memory that counts its removals.
type countedRemove struct {
	*connectorstest.Store
	removals *atomic.Int32
}

func (s countedRemove) Remove(ctx context.Context, name string) error {
	s.removals.Add(1)
	return s.Store.Remove(ctx, name)
}

func TestPipelineARemovedConnectorEndsItsSignInSilently(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, []string{"t1"}, sdkTool("find", "Finds"))
		removals := &atomic.Int32{}
		m := f.over(t, countedRemove{Store: f.store, removals: removals}, f.secrets)
		must(t)(m.Connect(t.Context(), "https://srv.test/mcp"))

		got := must(t)(m.Remove(t.Context(), "srv-test"))
		synctest.Wait()

		if got != "srv.test is removed." {
			t.Fatalf("Remove returned %q, want that it is removed", got)
		}
		select {
		case told := <-f.told:
			t.Fatalf("the owner was told %q, want nothing", told)
		default:
		}
		if n := removals.Load(); n != 1 {
			t.Fatalf("the connector was dropped %d times, want once", n)
		}
	})
}
