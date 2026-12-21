package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// client is the client Duq is known as in these tests.
var client = connectors.ClientMetadata{
	ClientID:                "https://duq.example/oauth/client.json",
	ClientName:              "Duq",
	RedirectURIs:            []string{"https://duq.example/oauth/callback"},
	GrantTypes:              []string{"authorization_code", "refresh_token"},
	ResponseTypes:           []string{"code"},
	TokenEndpointAuthMethod: "none",
}

// protected returns the handler of the hosts server.test, an MCP server of the tools that lets in the bearer of the
// token t1, and auth.test, its authorization server, which knows clients by their Client ID Metadata Document and
// gives the token for any code.
func protected(t *testing.T, tools ...*sdk.Tool) http.Handler {
	t.Helper()
	const token = "t1"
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
	c := New(handlerTransport{t: t, handler: protected(t, &sdk.Tool{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)})}, timeout, resultLimit, bodyLimit)
	var link string
	var kept []json.RawMessage
	fetch := func(_ context.Context, l string) (connectors.Authorization, error) {
		link = l
		u, err := url.Parse(l)
		if err != nil {
			return connectors.Authorization{}, err
		}
		return connectors.Authorization{Code: "code", State: u.Query().Get("state")}, nil
	}

	got, err := c.SignIn(t.Context(), connectors.Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &connectors.OAuth{Client: client, Renewals: &sync.Mutex{}, Keep: func(_ context.Context, g json.RawMessage) error {
			kept = append(kept, g)
			return nil
		}, Kept: func(context.Context) (json.RawMessage, error) { return kept[len(kept)-1], nil }},
	}, fetch)

	if err != nil || len(got) != 1 || got[0].Name != "c" {
		t.Fatalf("SignIn returned %+v, %v; want the tool c", got, err)
	}
	u, err := url.Parse(link)
	if err != nil || u.Host != "auth.test" || u.Query().Get("client_id") != client.ClientID {
		t.Fatalf("the fetcher was given %q, want the authorization link of auth.test for the client", link)
	}
	var g grant
	if len(kept) != 1 || json.Unmarshal(kept[0], &g) != nil || g.ClientID != client.ClientID ||
		g.TokenURL != "https://auth.test/token" || g.Token.AccessToken != "t1" || g.Token.RefreshToken != "r" {
		t.Fatalf("SignIn kept %+v, want the grant of t1", kept)
	}
}

func TestPipelineAKeptSignInKeepsItsForm(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := New(handlerTransport{t: t, handler: protected(t)}, timeout, resultLimit, bodyLimit)
		var kept []string
		fetch := func(_ context.Context, l string) (connectors.Authorization, error) {
			u, err := url.Parse(l)
			if err != nil {
				return connectors.Authorization{}, err
			}
			return connectors.Authorization{Code: "code", State: u.Query().Get("state")}, nil
		}

		_, err := c.SignIn(t.Context(), connectors.Server{
			URL: "https://server.test/mcp", Transport: "streamable-http",
			OAuth: &connectors.OAuth{Client: client, Renewals: &sync.Mutex{}, Keep: func(_ context.Context, g json.RawMessage) error {
				kept = append(kept, string(g))
				return nil
			}, Kept: func(context.Context) (json.RawMessage, error) { return nil, errors.New("not asked") }},
		}, fetch)

		expiry, marshaled := time.Now().Add(time.Hour).MarshalJSON()
		want := `{"client_id":"https://duq.example/oauth/client.json","client_secret":"",` +
			`"token_url":"https://auth.test/token","auth_style":0,"token":{"access_token":"t1",` +
			`"token_type":"Bearer","refresh_token":"r","expiry":` + string(expiry) + `,"expires_in":3600}}`
		if err := errors.Join(err, marshaled); err != nil || len(kept) != 1 || kept[0] != want {
			t.Fatalf("SignIn kept %q, %v; want %s", kept, err, want)
		}
	})
}

func TestSignInIsNotBoundedByTheCallTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := New(handlerTransport{t: t, handler: protected(t)}, timeout, resultLimit, bodyLimit)
		fetch := func(ctx context.Context, l string) (connectors.Authorization, error) {
			wait, cancel := context.WithTimeout(ctx, 2*timeout)
			defer cancel()
			<-wait.Done()
			u, err := url.Parse(l)
			if err != nil {
				return connectors.Authorization{}, err
			}
			return connectors.Authorization{Code: "code", State: u.Query().Get("state")}, nil
		}

		got, err := c.SignIn(t.Context(), connectors.Server{
			URL: "https://server.test/mcp", Transport: "streamable-http",
			OAuth: unsigned(),
		}, fetch)

		if err != nil || !reflect.DeepEqual(got, []connectors.Definition(nil)) {
			t.Fatalf("SignIn returned %+v, %v; want no tools and no error", got, err)
		}
	})
}

func TestAFetchThatFailsEndsTheSignInWithItsError(t *testing.T) {
	t.Parallel()
	c := New(handlerTransport{t: t, handler: protected(t)}, timeout, resultLimit, bodyLimit)
	refused := errors.New("refused")

	_, err := c.SignIn(t.Context(), connectors.Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: unsigned(),
	}, func(context.Context, string) (connectors.Authorization, error) {
		return connectors.Authorization{}, refused
	})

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

// unsigned returns the OAuth of a server Duq has not signed in to, which keeps its grant in memory.
func unsigned() *connectors.OAuth {
	var kept json.RawMessage
	return &connectors.OAuth{
		Client: client, Renewals: &sync.Mutex{}, Kept: func(context.Context) (json.RawMessage, error) { return kept, nil },
		Keep: func(_ context.Context, g json.RawMessage) error {
			kept = g
			return nil
		},
	}
}

// expired returns the OAuth of a server with a kept expired token that has a refresh token, renewed at tokenURL.
func expired(tokenURL string) *connectors.OAuth {
	g := json.RawMessage(`{"client_id":"` + client.ClientID + `","token_url":"` + tokenURL +
		`","token":{"access_token":"t0","refresh_token":"r","expiry":"1999-01-01T00:00:00Z"}}`)
	return &connectors.OAuth{
		Client: client, Grant: g, Keep: func(context.Context, json.RawMessage) error { return nil },
		Kept: func(context.Context) (json.RawMessage, error) { return g, nil }, Renewals: &sync.Mutex{},
	}
}

func TestARefusedRenewalIsUnauthorized(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.Handle("server.test/", protected(t))
	mux.HandleFunc("refusing.test/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		if _, err := w.Write([]byte(`{"error":"invalid_grant"}`)); err != nil {
			t.Error(err)
		}
	})
	c := New(handlerTransport{t: t, handler: mux}, timeout, resultLimit, bodyLimit)

	_, err := c.Tools(t.Context(), connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: expired("https://refusing.test/token")})

	if !errors.Is(err, connectors.ErrUnauthorized) {
		t.Fatalf("Tools returned %v, want ErrUnauthorized", err)
	}
}

func TestAnUnreachableTokenEndpointIsNotUnauthorized(t *testing.T) {
	t.Parallel()
	c := New(downTransport{handlerTransport{t: t, handler: protected(t)}}, timeout, resultLimit, bodyLimit)

	_, err := c.Tools(t.Context(), connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: expired("https://down.test/token")})

	if err == nil || errors.Is(err, connectors.ErrUnauthorized) || !strings.Contains(err.Error(), "unreachable") {
		t.Fatalf("Tools returned %v, want the error of the token endpoint", err)
	}
}
