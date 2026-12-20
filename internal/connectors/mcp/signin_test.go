package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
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

// writeJSON writes body as JSON.
func writeJSON(t *testing.T, w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Error(err)
	}
}

func TestSignInGivesTheLinkAndReadsTheToolsWithTheToken(t *testing.T) {
	t.Parallel()
	c := New(handlerTransport{t: t, handler: protected(t, "t1", &sdk.Tool{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)})}, timeout)
	var link string
	var kept []Grant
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
		OAuth: &OAuth{Client: client, Keep: func(_ context.Context, g Grant) error {
			kept = append(kept, g)
			return nil
		}},
	}, fetch)

	if err != nil || len(got) != 1 || got[0].Name != "c" {
		t.Fatalf("SignIn returned %+v, %v; want the tool c", got, err)
	}
	u, err := url.Parse(link)
	if err != nil || u.Host != "auth.test" || u.Query().Get("client_id") != client.ClientID {
		t.Fatalf("the fetcher was given %q, want the authorization link of auth.test for the client", link)
	}
	if len(kept) != 1 || kept[0].ClientID != client.ClientID || kept[0].TokenURL != "https://auth.test/token" ||
		kept[0].Token.AccessToken != "t1" || kept[0].Token.RefreshToken != "r" {
		t.Fatalf("SignIn kept %+v, want the grant of t1", kept)
	}
}

func TestSignInIsNotBoundedByTheCallTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := New(handlerTransport{t: t, handler: protected(t, "t1")}, timeout)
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
			OAuth: &OAuth{Client: client, Keep: func(context.Context, Grant) error { return nil }},
		}, fetch)

		if err != nil || !reflect.DeepEqual(got, []Definition(nil)) {
			t.Fatalf("SignIn returned %+v, %v; want no tools and no error", got, err)
		}
	})
}

func TestAFetchThatFailsEndsTheSignInWithItsError(t *testing.T) {
	t.Parallel()
	c := New(handlerTransport{t: t, handler: protected(t, "t1")}, timeout)
	refused := errors.New("refused")

	_, err := c.SignIn(t.Context(), Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &OAuth{Client: client, Keep: func(context.Context, Grant) error { return nil }},
	}, func(context.Context, string) (Authorization, error) { return Authorization{}, refused })

	if !errors.Is(err, refused) {
		t.Fatalf("SignIn returned %v, want the error of the fetch", err)
	}
}
