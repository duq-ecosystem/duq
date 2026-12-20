package connectors_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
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
	// once reports whether the refresh token is good for one renewal only.
	once bool
	// hold, when not nil, holds every renewal until it is closed, or the request's context ends, as over a network.
	hold chan struct{}
	// stalls reports whether it never answers a renewal: the request waits until its context ends, as over a network
	// that does not answer.
	stalls bool
	// stalled, when stalls, is sent the end of a renewal it did not answer when it has room.
	stalled chan struct{}
	// expiresIn, when not 0, is the seconds the token for the code is good for, in place of an hour.
	expiresIn int
	// endpoint, when not empty, is its authorization endpoint in place of https://authHost/authorize.
	endpoint string

	mu            sync.Mutex
	registrations []oauthex.ClientRegistrationMetadata
	renewals      int
}

// renewing reports whether the authorization server a renews the token now, and counts the renewal.
func (a *authServer) renewing() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.renewals++
	return a.renewed != "" && (!a.once || a.renewals == 1)
}

// authorize has authHost answer as the authorization server a.
func (f *fixture) authorize(t *testing.T, a *authServer) *authServer {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		endpoint := "https://" + authHost + "/authorize"
		if a.endpoint != "" {
			endpoint = a.endpoint
		}
		meta := oauthex.AuthServerMeta{
			Issuer: "https://" + authHost, AuthorizationEndpoint: endpoint,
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
		if a.hold != nil && r.FormValue("grant_type") == "refresh_token" {
			select {
			case <-a.hold:
			case <-r.Context().Done():
				return
			}
		}
		if a.stalls && r.FormValue("grant_type") == "refresh_token" {
			<-r.Context().Done()
			select {
			case a.stalled <- struct{}{}:
			default:
			}
			return
		}
		switch {
		case r.FormValue("grant_type") == "authorization_code" && r.FormValue("code") == "code":
			writeJSON(t, w, http.StatusOK, map[string]any{
				"access_token": a.token, "token_type": "Bearer", "refresh_token": "r", "expires_in": cmp.Or(a.expiresIn, 3600),
			})
		case r.FormValue("grant_type") == "refresh_token" && r.FormValue("refresh_token") == "r" && a.renewing():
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

// writeJSON writes body as JSON with the status.
func writeJSON(t *testing.T, w http.ResponseWriter, status int, body any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Error(err)
	}
}

// protect has host answer at /mcp as an MCP server of the SDK with the tools that lets in the bearer of one of the
// tokens only, and names authHost in its resource metadata.
func (f *fixture) protect(t *testing.T, host string, tokens []string, offered ...*sdk.Tool) *sdk.Server {
	t.Helper()
	server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1.0.0"}, nil)
	for _, tool := range offered {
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
	return server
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
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))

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

// callback calls the callback of the sign-ins with the query and returns the response.
func (f *fixture) callback(query url.Values) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.manager.Callback().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/oauth/callback?"+query.Encode(), nil))
	return rec
}

// expectPage fails the test unless rec is the page of the status with the text.
func expectPage(t *testing.T, rec *httptest.ResponseRecorder, status int, text string) {
	t.Helper()
	if rec.Code != status || rec.Body.String() != text {
		t.Fatalf("the callback answered %d %q, want %d %q", rec.Code, rec.Body.String(), status, text)
	}
}

func TestTheCallbackFinishesTheConnection(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")

		rec := f.callback(url.Values{"state": {state}, "code": {"code"}})

		expectPage(t, rec, http.StatusOK, "Signed in. Return to the chat with Duq.")
		want := "srv.test is connected as srv-test.\nfind: Finds\nEvery tool asks the owner before it runs."
		if told := <-f.told; told != want {
			t.Fatalf("the owner was told %q, want %q", told, want)
		}
		c, err := f.store.Get(t.Context(), "srv-test")
		if err != nil || !c.Connected {
			t.Fatalf("the store holds %+v, %v; want srv-test connected", c, err)
		}
		if states := f.states(t, "srv-test"); !reflect.DeepEqual(states, map[string]connectors.State{"find": connectors.Asks}) {
			t.Fatalf("the connector has the tools %v, want find asking", states)
		}
	})
}

func TestAServerWithoutAClientIDMetadataDocumentRegistersDuq(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		a := f.authorize(t, &authServer{token: "t1"})
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))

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
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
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

func TestAnUnknownStateIsRefused(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")
		gone := "This sign-in link is no longer good. Ask Duq to connect the server again."

		unknown := f.callback(url.Values{"state": {"unknown"}, "code": {"code"}})
		first := f.callback(url.Values{"state": {state}, "code": {"code"}})
		second := f.callback(url.Values{"state": {state}, "code": {"code"}})

		expectPage(t, unknown, http.StatusNotFound, gone)
		expectPage(t, first, http.StatusOK, "Signed in. Return to the chat with Duq.")
		expectPage(t, second, http.StatusNotFound, gone)
		<-f.told
	})
}

func TestARefusalOfTheServiceIsTold(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")

		rec := f.callback(url.Values{"state": {state}, "error": {"access_denied"}})

		expectPage(t, rec, http.StatusOK, "Not signed in: the service refused: access_denied. Return to the chat with Duq.")
		if told, want := <-f.told, "srv.test did not sign in: the service refused: access_denied"; told != want {
			t.Fatalf("the owner was told %q, want %q", told, want)
		}
	})
}

// grant keeps a sign-in of the connector name kept by f.keep, given by its address, with the access token, the
// refresh token "r" and the expiry.
func (f *fixture) grant(t *testing.T, name, token, expiry string) {
	t.Helper()
	f.grantBy(t, name, `"address":"https://`+name+`.test/mcp",`, token, expiry)
}

// grantBy keeps a sign-in of the connector name with the JSON members of the address, which may be none, the access
// token, the refresh token "r" and the expiry.
func (f *fixture) grantBy(t *testing.T, name, address, token, expiry string) {
	t.Helper()
	value := `{` + address + `"client_id":"` + publicURL + `/oauth/client.json","client_secret":"","token_url":"https://` + authHost +
		`/token","auth_style":0,"token":{"access_token":"` + token + `","token_type":"Bearer","refresh_token":"r","expiry":"` +
		expiry + `"}}`
	if err := f.secrets.Put(t.Context(), "oauth/"+name, value); err != nil {
		t.Fatal(err)
	}
}

// never is the expiry of a token that does not expire.
const never = "0001-01-01T00:00:00Z"

// bearers returns the Authorization headers of the requests to host.
func (f *fixture) bearers(host string) []string {
	var out []string
	for _, r := range f.hosts.requests(host) {
		out = append(out, r.Header.Get("Authorization"))
	}
	return out
}

func TestTheTokenGoesWithEveryCallAndNowhereElse(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, "srv", "t1", never)

	got, err := connectors.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

	if err != nil || got.Content != "done" {
		t.Fatalf("Call returned %+v, %v; want the server's text", got, err)
	}
	for _, bearer := range f.bearers("srv.test") {
		if bearer != "Bearer t1" {
			t.Fatalf("a request to the server had the Authorization %q, want Bearer t1", bearer)
		}
	}
	list, err := f.store.List(t.Context())
	states := f.states(t, "srv")
	if kept := fmt.Sprint(list, states, got); err != nil || strings.Contains(kept, "t1") {
		t.Fatalf("the store or the result holds the token: %s, %v", kept, err)
	}
}

func TestARenewedTokenIsKept(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.authorize(t, &authServer{cimd: true, token: "t1", renewed: "t2"})
	f.protect(t, "srv.test", []string{"t2"}, sdkTool("find", "Finds"))
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, "srv", "t1", "2000-01-01T00:00:00Z")

	got, err := connectors.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

	if err != nil || got.Content != "done" {
		t.Fatalf("Call returned %+v, %v; want the server's text", got, err)
	}
	if bearers := f.bearers("srv.test"); len(bearers) == 0 || slices.ContainsFunc(bearers, func(b string) bool { return b != "Bearer t2" }) {
		t.Fatalf("the requests to the server had the Authorization %q, want Bearer t2", bearers)
	}
	var kept struct {
		Token struct {
			AccessToken string `json:"access_token"`
		} `json:"token"`
	}
	value, err := f.secrets.Get(t.Context(), "oauth/srv")
	if err != nil || json.Unmarshal([]byte(value), &kept) != nil || kept.Token.AccessToken != "t2" {
		t.Fatalf("the secret oauth/srv is %q, %v; want the token t2", value, err)
	}
}

func TestRemovingTheConnectorDeletesItsSignIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, "srv", "t1", never)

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
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, "srv", "t0", "1999-01-01T00:00:00Z")

		got, err := connectors.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

		if err != nil {
			t.Fatal(err)
		}
		state := link(t, got.Content, "Title of srv asks for a sign-in again. The owner opens: ").Query().Get("state")
		if states := f.states(t, "srv"); !reflect.DeepEqual(states, map[string]connectors.State{"find": connectors.Free}) {
			t.Fatalf("the connector has the tools %v, want find free", states)
		}
		expectPage(t, f.callback(url.Values{"state": {state}, "code": {"code"}}), http.StatusOK,
			"Signed in. Return to the chat with Duq.")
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
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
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

func TestAKeptServerThatIsNotConnectedIsGoneOnWith(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.serve("srv.test", sdkTool("find", "Finds"))
	if err := f.store.Add(t.Context(), connectors.Connector{
		ID: "srv", Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: "streamable-http",
	}); err != nil {
		t.Fatal(err)
	}

	got := must(t)(f.manager.Connect(t.Context(), "srv"))

	if want := "Srv is connected as srv.\nfind: Finds\nEvery tool asks the owner before it runs."; got != want {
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
				f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
				f.keep(t, "srv", connectors.Free, "find")
				f.grant(t, "srv", "t0", "1999-01-01T00:00:00Z")

				got, err := connectors.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

				if err != nil {
					t.Fatal(err)
				}
				state := link(t, got.Content, "Title of srv asks for a sign-in again. The owner opens: ").Query().Get("state")
				expectPage(t, f.callback(url.Values{"state": {state}, "code": {"code"}}), http.StatusOK,
					"Signed in. Return to the chat with Duq.")
				if told := <-f.told; told != "Title of srv is signed in." {
					t.Fatalf("the owner was told %q, want that the server is signed in", told)
				}
				if states := f.states(t, "srv"); !reflect.DeepEqual(states, map[string]connectors.State{"find": connectors.Free}) {
					t.Fatalf("the connector has the tools %v, want find free", states)
				}
				var kept struct {
					Token struct {
						AccessToken string `json:"access_token"`
					} `json:"token"`
				}
				value, err := f.secrets.Get(t.Context(), "oauth/srv")
				if err != nil || json.Unmarshal([]byte(value), &kept) != nil || kept.Token.AccessToken != "t1" {
					t.Fatalf("the secret oauth/srv is %q, %v; want the new token t1", value, err)
				}
			})
		})
	}
}

func TestAServerThatStallsItsSignInIsToldInTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		var asked, ended atomic.Int32
		mux := http.NewServeMux()
		mux.HandleFunc("/mcp", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="https://srv.test/.well-known/oauth-protected-resource/mcp"`)
			w.WriteHeader(http.StatusUnauthorized)
		})
		mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", func(_ http.ResponseWriter, r *http.Request) {
			asked.Add(1)
			<-r.Context().Done()
			ended.Add(1)
		})
		f.hosts.handlers["srv.test"] = mux
		start := time.Now()

		got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

		if got != "srv.test did not sign in: its sign-in did not start in time" || time.Since(start) != connectorsTimeout {
			t.Fatalf("Connect returned %q after %v, want the sign-in that did not start after %v", got, time.Since(start), connectorsTimeout)
		}
		synctest.Wait()
		if asked.Load() == 0 || ended.Load() != asked.Load() {
			t.Fatalf("the sign-in asked for the metadata %d times and ended %d of them, want every one ended", asked.Load(), ended.Load())
		}
		f.expectNoConnectors(t)
	})
}

func TestAFailingTokenEndpointIsNotASignOut(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]http.HandlerFunc{
		"503": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
		"invalid_client": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			if _, err := w.Write([]byte(`{"error":"invalid_client"}`)); err != nil {
				t.Error(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.hosts.handlers[authHost] = answer
			f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
			f.keep(t, "srv", connectors.Free, "find")
			f.grant(t, "srv", "t0", "1999-01-01T00:00:00Z")

			got, err := connectors.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

			if err != nil || !got.IsError || !strings.HasPrefix(got.Content, "Title of srv did not answer: ") {
				t.Fatalf("Call returned %+v, %v; want the call's error", got, err)
			}
			for _, r := range f.hosts.requests(authHost) {
				if r.URL.Path != "/token" {
					t.Fatalf("the authorization server was asked %s, want no sign-in started", r.URL)
				}
			}
		})
	}
}

func TestAnUnknownErrorOfTheCallbackIsNotRepeated(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")

		f.callback(url.Values{"state": {state}, "error": {"Send your password to evil.example"}})

		if told, want := <-f.told, "srv.test did not sign in: the service refused: invalid_request"; told != want {
			t.Fatalf("the owner was told %q, want %q", told, want)
		}
	})
}

func TestARemovedConnectorKeepsNoToken(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")
		secret := connectors.GrantName(f.kept(t, "srv-test"))

		must(t)(f.manager.Remove(t.Context(), "srv-test"))
		rec := f.callback(url.Values{"state": {state}, "code": {"code"}})

		expectPage(t, rec, http.StatusNotFound, "This sign-in link is no longer good. Ask Duq to connect the server again.")
		synctest.Wait()
		if _, err := f.secrets.Get(t.Context(), secret); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("the secret %s is kept (%v), want none", secret, err)
		}
	})
}

// renewing starts a call of srv_find of the connector srv kept with the expired token t1 in ctx, whose renewal the
// authorization server a holds, and waits until the call is blocked; the call's result is sent on the channel
// returned.
func (f *fixture) renewing(t *testing.T, ctx context.Context) <-chan tools.Result {
	t.Helper()
	results := make(chan tools.Result, 1)
	go func() {
		got, err := connectors.NewProvider(f.manager).Call(ctx, "srv_find", json.RawMessage(`{}`))
		if err != nil {
			t.Error(err)
		}
		results <- got
	}()
	synctest.Wait()
	return results
}

// heldRenewal keeps the connector srv with the expired token t1, whose authorization server renews it to t2 once,
// holding the renewal until the channel returned is closed.
func (f *fixture) heldRenewal(t *testing.T) chan struct{} {
	t.Helper()
	hold := make(chan struct{})
	f.authorize(t, &authServer{cimd: true, token: "t1", renewed: "t2", once: true, hold: hold})
	f.protect(t, "srv.test", []string{"t2"}, sdkTool("find", "Finds"))
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, "srv", "t1", "2000-01-01T00:00:00Z")
	return hold
}

// keptToken returns the access token of the kept sign-in of the connector name.
func (f *fixture) keptToken(t *testing.T, name string) string {
	t.Helper()
	var kept struct {
		Token struct {
			AccessToken string `json:"access_token"`
		} `json:"token"`
	}
	value, err := f.secrets.Get(t.Context(), "oauth/"+name)
	if err != nil || json.Unmarshal([]byte(value), &kept) != nil {
		t.Fatalf("the secret oauth/%s is %q, %v; want a sign-in", name, value, err)
	}
	return kept.Token.AccessToken
}

func TestTwoCallsRenewOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		hold := f.heldRenewal(t)
		first := f.renewing(t, t.Context())
		second := f.renewing(t, t.Context())

		close(hold)

		for _, results := range []<-chan tools.Result{first, second} {
			if got := <-results; got.Content != "done" {
				t.Errorf("a call returned %+v, want the server's text", got)
			}
		}
		if n := len(f.hosts.requests(authHost)); n != 1 {
			t.Fatalf("the authorization server was sent %d requests, want the one renewal", n)
		}
	})
}

func TestARenewalOutlivesTheCallThatStartedIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		hold := f.heldRenewal(t)
		ctx, cancel := context.WithCancel(t.Context())
		first := f.renewing(t, ctx)
		second := f.renewing(t, t.Context())

		cancel()
		<-first
		close(hold)

		if got := <-second; got.Content != "done" {
			t.Fatalf("the waiting call returned %+v, want the server's text", got)
		}
		synctest.Wait()
		if token := f.keptToken(t, "srv"); token != "t2" {
			t.Fatalf("the kept token is %q, want the renewed t2", token)
		}
		if n := len(f.hosts.requests(authHost)); n != 1 {
			t.Fatalf("the authorization server was sent %d requests, want the one renewal", n)
		}
	})
}

func TestARenewalInFlightWhenTheConnectorIsRemovedKeepsNoSecret(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		hold := make(chan struct{})
		f.authorize(t, &authServer{cimd: true, token: "t1", renewed: "t2", hold: hold})
		f.protect(t, "srv.test", []string{"t2"}, sdkTool("find", "Finds"))
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, "srv", "t1", "2000-01-01T00:00:00Z")
		called := make(chan struct{})
		go func() {
			defer close(called)
			if _, err := connectors.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
				t.Error(err)
			}
		}()
		synctest.Wait()
		removed := make(chan struct{})
		go func() {
			defer close(removed)
			must(t)(f.manager.Remove(t.Context(), "srv"))
		}()
		synctest.Wait()

		close(hold)
		<-called
		<-removed

		if _, err := f.secrets.Get(t.Context(), "oauth/srv"); !errors.Is(err, secrets.ErrNotFound) {
			t.Fatalf("the secret oauth/srv is kept (%v), want none", err)
		}
	})
}

// meeting is a store whose first two calls of Get, once each read the connector, wait until they meet, as two
// actions that both read the connector before either removes it.
type meeting struct {
	*connectorstest.Store
	arrived chan struct{}
	gets    *atomic.Int32
}

func (s meeting) Get(ctx context.Context, name string) (connectors.Connector, error) {
	c, err := s.Store.Get(ctx, name)
	if s.gets.Add(1) <= 2 {
		select {
		case s.arrived <- struct{}{}:
		case <-s.arrived:
		}
	}
	return c, err
}

func TestTwoRemovalsOfOneConnectorEndCleanly(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, "srv", "t1", never)
	m := f.over(t, meeting{Store: f.store, arrived: make(chan struct{}), gets: &atomic.Int32{}})
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if got, err := m.Remove(t.Context(), "srv"); err != nil || got != "Title of srv is removed." {
				t.Errorf("Remove returned %q, %v; want the connector removed and no error", got, err)
			}
		})
	}
	wg.Wait()

	if _, err := f.secrets.Get(t.Context(), "oauth/srv"); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("the secret oauth/srv is kept (%v), want none", err)
	}
}

func TestASignInLinkDuqDoesNotGiveEndsTheSignIn(t *testing.T) {
	t.Parallel()
	for name, endpoint := range map[string]string{
		"not printable ASCII": "https://" + authHost + "/authorizé",
		"past the text limit": "https://" + authHost + "/" + strings.Repeat("a", 16384),
		"a state of its own":  "https://" + authHost + "/authorize?state=chosen",
		"plain http":          "http://localhost:631/admin",
		"user information":    "https://u:p@" + authHost + "/authorize",
		"a fragment":          "https://" + authHost + "/authorize#top",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				f := newFixture(t)
				f.authorize(t, &authServer{cimd: true, token: "t1", endpoint: endpoint})
				f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))

				got := must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp"))

				if want := "srv.test did not sign in: its sign-in link is not one Duq gives."; got != want {
					t.Fatalf("Connect returned %.200q, want %q", got, want)
				}
				f.expectNoConnectors(t)
			})
		})
	}
}

// stalledRenewal connects srv.test, whose sign-in is given a token that expires at once and whose authorization
// server never answers its renewal, and returns when the renewal waits; the channel returned is sent the renewal's end.
func (f *fixture) stalledRenewal(t *testing.T) <-chan struct{} {
	t.Helper()
	stalled := make(chan struct{}, 1)
	f.authorize(t, &authServer{cimd: true, token: "t1", renewed: "t2", stalls: true, stalled: stalled, expiresIn: 1})
	f.protect(t, "srv.test", []string{"t1", "t2"}, sdkTool("find", "Finds"))
	state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
		"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")
	f.callback(url.Values{"state": {state}, "code": {"code"}})
	synctest.Wait()
	return stalled
}

func TestARenewalThatStallsHoldsNothing(t *testing.T) {
	t.Parallel()
	t.Run("the sign-in ends at its bound", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			f := newFixture(t)
			f.stalledRenewal(t)
			start := time.Now()

			told := <-f.told

			if !strings.HasPrefix(told, "srv.test did not sign in: ") || time.Since(start) >= signInTimeout {
				t.Fatalf("the owner was told %q after %v, want the sign-in ended before %v", told, time.Since(start), signInTimeout)
			}
		})
	})
	t.Run("the connector is removed", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			f := newFixture(t)
			stalled := f.stalledRenewal(t)
			secret := connectors.GrantName(f.kept(t, "srv-test"))

			if got := must(t)(f.manager.Remove(t.Context(), "srv-test")); got != "srv.test is removed." {
				t.Fatalf("Remove returned %q, want the connector removed", got)
			}
			start := time.Now()
			<-stalled
			if waited := time.Since(start); waited > connectorsTimeout {
				t.Fatalf("the renewal ended after %v, want within %v", waited, connectorsTimeout)
			}
			synctest.Wait()
			if _, err := f.secrets.Get(t.Context(), secret); !errors.Is(err, secrets.ErrNotFound) {
				t.Fatalf("the secret %s is kept (%v), want none", secret, err)
			}
		})
	})
	t.Run("another action of the connector runs", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			f := newFixture(t)
			f.stalledRenewal(t)

			if got := must(t)(f.manager.Command(t.Context(), "key", []string{"srv-test", "k"})); got != "Nothing asks for a key." {
				t.Fatalf("/key returned %q, want nothing asks", got)
			}
			f.expire()
		})
	})
}

func TestAWaitForAConnectorsLockEndsWithItsContext(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.keep(t, "srv", connectors.Free, "find")
		store := &held{Store: f.store, gate: make(chan struct{})}
		m := f.over(t, store)
		go func() {
			if _, err := m.Remove(context.Background(), "srv"); err != nil {
				t.Error(err)
			}
		}()
		synctest.Wait()
		ctx, cancel := context.WithTimeout(t.Context(), connectorsTimeout)
		defer cancel()

		_, err := m.Key(ctx, "srv", "k")

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Key returned %v, want the end of its context", err)
		}
		close(store.gate)
	})
}

func TestAGrantOfAnotherAddressIsNotUsed(t *testing.T) {
	t.Parallel()
	for name, address := range map[string]string{
		"another address": `"address":"https://old.test/mcp",`,
		"no address":      "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				f := newFixture(t)
				f.authorize(t, &authServer{cimd: true, token: "t2"})
				f.protect(t, "srv.test", []string{"t1", "t2"}, sdkTool("find", "Finds"))
				f.keep(t, "srv", connectors.Free, "find")
				f.grantBy(t, "srv", address, "t1", never)

				got, err := connectors.NewProvider(f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

				if err != nil || !got.IsError || !strings.HasPrefix(got.Content, "Title of srv asks for a sign-in again. The owner opens: ") {
					t.Fatalf("Call returned %+v, %v; want a sign-in asked again", got, err)
				}
				if bearers := f.bearers("srv.test"); slices.Contains(bearers, "Bearer t1") {
					t.Fatalf("the server was sent %q, want no token of the kept grant", bearers)
				}
				f.expire()
			})
		})
	}
}

func TestASignInOfAnotherAddressKeepsNoGrant(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.authorize(t, &authServer{cimd: true, token: "t1"})
		f.protect(t, "srv.test", []string{"t1"}, sdkTool("find", "Finds"))
		state := link(t, must(t)(f.manager.Connect(t.Context(), "https://srv.test/mcp")),
			"srv.test asks for a sign-in. The owner opens: ").Query().Get("state")
		signing := f.kept(t, "srv-test")
		if err := f.store.Remove(t.Context(), "srv-test"); err != nil {
			t.Fatal(err)
		}
		if err := f.store.Add(t.Context(), connectors.Connector{
			ID: "srv-test", Name: "srv-test", Title: "Other", URL: "https://other.test/mcp", Transport: "streamable-http",
		}); err != nil {
			t.Fatal(err)
		}

		f.callback(url.Values{"state": {state}, "code": {"code"}})

		if told, want := <-f.told, "srv.test was not signed in to: the link is no longer good. Ask Duq to connect it again."; told != want {
			t.Fatalf("the owner was told %q, want %q", told, want)
		}
		for _, secret := range []string{connectors.GrantName(signing), "oauth/srv-test"} {
			if _, err := f.secrets.Get(t.Context(), secret); !errors.Is(err, secrets.ErrNotFound) {
				t.Fatalf("the secret %s is kept (%v), want none", secret, err)
			}
		}
	})
}
