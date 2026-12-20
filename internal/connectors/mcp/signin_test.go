package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

// client is the client Duq is known as in these tests.
var client = ClientMetadata{
	ClientID:                "https://duq.example/oauth/client.json",
	ClientName:              "Duq",
	RedirectURIs:            []string{"https://duq.example/oauth/callback"},
	GrantTypes:              []string{"authorization_code", "refresh_token"},
	ResponseTypes:           []string{"code"},
	TokenEndpointAuthMethod: "none",
}

// protected returns the handler of the hosts server.test, an MCP server of the tools that lets in the bearer of the
// token, and auth.test, its authorization server, which knows clients by their Client ID Metadata Document and
// gives the token for any code.
func protected(t *testing.T, token string, tools ...*sdk.Tool) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	verify := func(_ context.Context, got string, _ *http.Request) (*auth.TokenInfo, error) {
		if got != token {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{Expiration: time.Now().Add(time.Hour)}, nil
	}
	server := newServer(tools...)
	mux.Handle("server.test/mcp", auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: "https://server.test/.well-known/oauth-protected-resource/mcp",
	})(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)))
	mux.Handle("server.test/.well-known/oauth-protected-resource/mcp", auth.ProtectedResourceMetadataHandler(
		&oauthex.ProtectedResourceMetadata{Resource: "https://server.test/mcp", AuthorizationServers: []string{"https://auth.test"}}))
	mux.HandleFunc("auth.test/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, oauthex.AuthServerMeta{ //nolint:gosec // G101: the addresses of a test's authorization server, not a credential.
			Issuer: "https://auth.test", AuthorizationEndpoint: "https://auth.test/authorize",
			TokenEndpoint: "https://auth.test/token", ResponseTypesSupported: []string{"code"},
			CodeChallengeMethodsSupported: []string{"S256"}, ClientIDMetadataDocumentSupported: true,
		})
	})
	mux.HandleFunc("auth.test/token", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, map[string]any{"access_token": token, "token_type": "Bearer", "refresh_token": "r", "expires_in": 3600})
	})
	return mux
}

// memory is the grant of one server kept in memory: it keeps the grants it is given, in order, and makes one
// renewal at a time.
type memory struct {
	mu    sync.Mutex
	grant *Grant
	kept  []Grant
}

// newMemory returns the grant of a server that keeps g, or nothing when g is nil.
func newMemory(g *Grant) *memory {
	return &memory{grant: g}
}

func (m *memory) Keep(_ context.Context, g Grant) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.grant = &g
	m.kept = append(m.kept, g)
	return nil
}

func (m *memory) Renew(ctx context.Context, renew func(context.Context, Grant) (Grant, error)) (Grant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.grant.Token.Valid() {
		return *m.grant, nil
	}
	g, err := renew(ctx, *m.grant)
	if err != nil {
		return Grant{}, err
	}
	m.grant = &g
	m.kept = append(m.kept, g)
	return g, nil
}

// writeJSON writes body as JSON.
func writeJSON(t *testing.T, w http.ResponseWriter, body any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Error(err)
	}
}

func TestSignInGivesTheLinkAndReadsTheToolsWithTheToken(t *testing.T) {
	t.Parallel()
	c := New(handlerTransport{t: t, handler: protected(t, "t1", &sdk.Tool{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)})}, timeout, limits)
	var link string
	grants := newMemory(nil)
	fetch := func(_ context.Context, l string) (Authorization, error) {
		link = l
		u, err := url.Parse(l)
		if err != nil {
			return Authorization{}, err
		}
		return Authorization{Code: "code", State: u.Query().Get("state")}, nil
	}

	got, err := c.SignIn(t.Context(), Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &OAuth{Client: client, Grants: grants},
	}, fetch, wide)

	if err != nil || len(got.Definitions) != 1 || got.Definitions[0].Name != "c" {
		t.Fatalf("SignIn returned %+v, %v; want the tool c", got, err)
	}
	u, err := url.Parse(link)
	if err != nil || u.Host != "auth.test" || u.Query().Get("client_id") != client.ClientID {
		t.Fatalf("the fetcher was given %q, want the authorization link of auth.test for the client", link)
	}
	if kept := grants.kept; len(kept) != 1 || kept[0].ClientID != client.ClientID || kept[0].TokenURL != "https://auth.test/token" ||
		kept[0].Token.AccessToken != "t1" || kept[0].Token.RefreshToken != "r" {
		t.Fatalf("SignIn kept %+v, want the grant of t1", kept)
	}
}

func TestSignInIsNotBoundedByTheCallTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := New(handlerTransport{t: t, handler: protected(t, "t1")}, timeout, limits)
		fetch := func(ctx context.Context, l string) (Authorization, error) {
			wait, cancel := context.WithTimeout(ctx, 2*timeout)
			defer cancel()
			<-wait.Done()
			u, err := url.Parse(l)
			if err != nil {
				return Authorization{}, err
			}
			return Authorization{Code: "code", State: u.Query().Get("state")}, nil
		}

		got, err := c.SignIn(t.Context(), Server{
			URL: "https://server.test/mcp", Transport: "streamable-http",
			OAuth: &OAuth{Client: client, Grants: newMemory(nil)},
		}, fetch, wide)

		if err != nil || !reflect.DeepEqual(got, Listing{}) {
			t.Fatalf("SignIn returned %+v, %v; want no tools and no error", got, err)
		}
	})
}

func TestAFetchThatFailsEndsTheSignInWithItsError(t *testing.T) {
	t.Parallel()
	c := New(handlerTransport{t: t, handler: protected(t, "t1")}, timeout, limits)
	refused := errors.New("refused")

	_, err := c.SignIn(t.Context(), Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &OAuth{Client: client, Grants: newMemory(nil)},
	}, func(context.Context, string) (Authorization, error) { return Authorization{}, refused }, wide)

	if !errors.Is(err, refused) {
		t.Fatalf("SignIn returned %v, want the error of the fetch", err)
	}
}

// downTransport fails every request to the host down.test and serves the others with its handler.
type downTransport struct {
	handlerTransport
}

func (d downTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host == "down.test" {
		return nil, errors.New("unreachable")
	}
	return d.handlerTransport.RoundTrip(req)
}

// expired returns the OAuth of a server with a kept expired token that has a refresh token, renewed at tokenURL.
func expired(tokenURL string) *OAuth {
	g := Grant{
		ClientID: client.ClientID, TokenURL: tokenURL,
		Token: &oauth2.Token{AccessToken: "t0", RefreshToken: "r", Expiry: time.Now().Add(-time.Hour)},
	}
	return &OAuth{Client: client, Grant: &g, Grants: newMemory(&g)}
}

func TestOnlyARenewalRefusedAsInvalidGrantIsUnauthorized(t *testing.T) {
	t.Parallel()
	for refusal, unauthorized := range map[string]bool{"invalid_grant": true, "invalid_client": false} {
		t.Run(refusal, func(t *testing.T) {
			t.Parallel()
			mux := http.NewServeMux()
			mux.Handle("server.test/", protected(t, "t1"))
			mux.HandleFunc("refusing.test/token", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				if _, err := w.Write([]byte(`{"error":"` + refusal + `"}`)); err != nil {
					t.Error(err)
				}
			})
			c := New(handlerTransport{t: t, handler: mux}, timeout, limits)

			_, err := c.Tools(t.Context(), Server{URL: "https://server.test/mcp", Transport: "streamable-http",
				OAuth: expired("https://refusing.test/token")}, wide)

			if err == nil || errors.Is(err, ErrUnauthorized) != unauthorized {
				t.Fatalf("Tools returned %v, want ErrUnauthorized %v", err, unauthorized)
			}
		})
	}
}

func TestAnUnreachableTokenEndpointIsNotUnauthorized(t *testing.T) {
	t.Parallel()
	c := New(downTransport{handlerTransport{t: t, handler: protected(t, "t1")}}, timeout, limits)

	_, err := c.Tools(t.Context(), Server{URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: expired("https://down.test/token")}, wide)

	if err == nil || errors.Is(err, ErrUnauthorized) || !strings.Contains(err.Error(), "unreachable") {
		t.Fatalf("Tools returned %v, want the error of the token endpoint", err)
	}
}

// recording is an http.RoundTripper that keeps the host and path of every request before its handlerTransport
// serves it.
type recording struct {
	handlerTransport
	mu    sync.Mutex
	asked []string
	// keyed are the hosts of the requests that carried the header X-Key.
	keyed []string
}

func (r *recording) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.asked = append(r.asked, req.URL.Host+req.URL.Path)
	if req.Header.Get("X-Key") != "" {
		r.keyed = append(r.keyed, req.URL.Host)
	}
	r.mu.Unlock()
	return r.handlerTransport.RoundTrip(req)
}

func TestEveryRequestOfTheSignInGoesThroughTheGivenTransport(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var grants []string
	mux := http.NewServeMux()
	verify := func(_ context.Context, got string, _ *http.Request) (*auth.TokenInfo, error) {
		if got != "t1" && got != "t2" {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{Expiration: time.Now().Add(time.Hour)}, nil
	}
	server := newServer()
	mux.Handle("server.test/mcp", auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: "https://server.test/.well-known/oauth-protected-resource/mcp",
	})(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, nil)))
	mux.Handle("server.test/.well-known/oauth-protected-resource/mcp", auth.ProtectedResourceMetadataHandler(
		&oauthex.ProtectedResourceMetadata{Resource: "https://server.test/mcp", AuthorizationServers: []string{"https://auth.test"}}))
	mux.HandleFunc("auth.test/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, oauthex.AuthServerMeta{ //nolint:gosec // G101: the addresses of a test's authorization server, not a credential.
			Issuer: "https://auth.test", AuthorizationEndpoint: "https://auth.test/authorize",
			TokenEndpoint: "https://auth.test/token", RegistrationEndpoint: "https://auth.test/register",
			ResponseTypesSupported: []string{"code"}, CodeChallengeMethodsSupported: []string{"S256"},
		})
	})
	mux.HandleFunc("auth.test/register", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		writeJSON(t, w, map[string]any{"client_id": "registered"})
	})
	mux.HandleFunc("auth.test/token", func(w http.ResponseWriter, r *http.Request) {
		grant := r.FormValue("grant_type")
		mu.Lock()
		grants = append(grants, grant)
		mu.Unlock()
		token := map[string]string{"authorization_code": "t1", "refresh_token": "t2"}[grant]
		writeJSON(t, w, map[string]any{"access_token": token, "token_type": "Bearer", "refresh_token": "r", "expires_in": 3600})
	})
	transport := &recording{handlerTransport: handlerTransport{t: t, handler: mux}}
	c := New(transport, timeout, limits)
	kept := newMemory(nil)
	fetch := func(_ context.Context, l string) (Authorization, error) {
		u, err := url.Parse(l)
		if err != nil {
			return Authorization{}, err
		}
		return Authorization{Code: "code", State: u.Query().Get("state")}, nil
	}
	s := Server{
		URL: "https://server.test/mcp", Transport: "streamable-http", Headers: map[string]string{"X-Key": "k"},
		OAuth: &OAuth{Client: client, Grants: kept},
	}
	if _, err := c.SignIn(t.Context(), s, fetch, wide); err != nil {
		t.Fatalf("SignIn returned %v", err)
	}
	expired := *kept.grant
	token := *expired.Token
	token.Expiry = time.Now().Add(-time.Hour)
	expired.Token = &token
	kept.grant = &expired
	s.OAuth = &OAuth{Client: client, Grant: &expired, Grants: kept}

	if _, err := c.Tools(t.Context(), s, wide); err != nil {
		t.Fatalf("Tools with an expired token returned %v", err)
	}

	for _, want := range []string{"auth.test/.well-known/oauth-authorization-server", "auth.test/register", "auth.test/token"} {
		if !slices.Contains(transport.asked, want) {
			t.Errorf("the transport was asked %v, want %s among them", transport.asked, want)
		}
	}
	if !reflect.DeepEqual(grants, []string{"authorization_code", "refresh_token"}) {
		t.Fatalf("the token endpoint was asked for %v, want the code's token and then its renewal", grants)
	}
	if slices.Contains(transport.keyed, "auth.test") {
		t.Fatalf("the owner's key was sent to %v, want server.test only", transport.keyed)
	}
}

func TestTwoCallsReadTheKeptTokenAtOnce(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("auth.test/token", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, map[string]any{"access_token": "t1", "token_type": "Bearer", "refresh_token": "r", "expires_in": 3600})
	})
	o := expired("https://auth.test/token")
	transport := handlerTransport{t: t, handler: mux}
	renewing := context.WithValue(t.Context(), oauth2.HTTPClient, &http.Client{Transport: transport})
	source := New(transport, timeout, limits).source(renewing, o.Grants, *o.Grant)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if token, err := source.Token(); err != nil || token.AccessToken != "t1" {
				t.Errorf("Token returned %+v, %v; want t1", token, err)
			}
		})
	}
	wg.Wait()
}
