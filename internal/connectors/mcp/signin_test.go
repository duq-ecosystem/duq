package mcp

import (
	"bytes"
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

// authorization is what the authorization server auth.test of protected was asked.
type authorization struct {
	mu            sync.Mutex
	registrations []oauthex.ClientRegistrationMetadata
	tokens        int
}

// protected returns the handler of the hosts server.test, an MCP server of the tools that lets in the bearer of the
// token t1, and auth.test, its authorization server, which knows clients by their Client ID Metadata Document, or
// registers them when cimd is false, gives the token for any code or refresh token, and keeps in a what it was asked.
func protected(t *testing.T, a *authorization, cimd bool, tools ...*sdk.Tool) http.Handler {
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
			TokenEndpoint: "https://auth.test/token", RegistrationEndpoint: "https://auth.test/register",
			ResponseTypesSupported: []string{"code"}, CodeChallengeMethodsSupported: []string{"S256"},
			ClientIDMetadataDocumentSupported: cimd,
		})
	})
	mux.HandleFunc("auth.test/register", func(w http.ResponseWriter, r *http.Request) {
		var m oauthex.ClientRegistrationMetadata
		if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
			t.Error(err)
		}
		a.mu.Lock()
		a.registrations = append(a.registrations, m)
		a.mu.Unlock()
		writeJSON(t, w, map[string]any{"client_id": "registered", "redirect_uris": m.RedirectURIs, "token_endpoint_auth_method": "none"})
	})
	mux.HandleFunc("auth.test/token", func(w http.ResponseWriter, _ *http.Request) {
		a.mu.Lock()
		a.tokens++
		a.mu.Unlock()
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
	c := newClient(t, handlerTransport{t: t, handler: protected(t, &authorization{}, true, &sdk.Tool{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)})}, resultLimit, bodyLimit, discard)
	var link, given string
	kept := &grants{}
	fetch := func(_ context.Context, l, state string) (connectors.Authorization, error) {
		link, given = l, state
		return connectors.Authorization{Code: "code", State: state}, nil
	}

	got, err := c.SignIn(t.Context(), connectors.Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &connectors.OAuth{Client: client, Grants: kept},
	}, fetch)

	if want := []connectors.Definition{{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("SignIn() = %s, %v; want %s, nil", got, err, want)
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatalf("url.Parse(%q) of the link given to the fetcher = %v; want nil", link, err)
	}
	q := u.Query()
	if u.Host != "auth.test" || q.Get("client_id") != client.ClientID || q.Get("redirect_uri") != client.RedirectURIs[0] ||
		q.Get("code_challenge_method") != "S256" || q.Get("resource") != "https://server.test/mcp" || q.Get("state") == "" || q.Get("state") != given {
		t.Errorf("SignIn() gave the fetcher %q with the state %q; want the authorization link of the specification and its state", link, given)
	}
	var g grant
	if len(kept.kept) != 1 || json.Unmarshal(kept.kept[0], &g) != nil || g.ClientID != client.ClientID ||
		g.TokenURL != "https://auth.test/token" || g.Token.AccessToken != "t1" || g.Token.RefreshToken != "r" {
		t.Errorf("SignIn() kept %s; want the one grant of t1", kept.kept)
	}
}

func TestASignInWithoutAClientIDMetadataDocumentRegistersDuq(t *testing.T) {
	t.Parallel()
	a := &authorization{}
	c := newClient(t, handlerTransport{t: t, handler: protected(t, a, false)}, resultLimit, bodyLimit, discard)
	var link string
	fetch := func(_ context.Context, l, state string) (connectors.Authorization, error) {
		link = l
		return connectors.Authorization{Code: "code", State: state}, nil
	}

	_, err := c.SignIn(t.Context(), connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http", OAuth: unsigned()}, fetch)

	if len(a.registrations) != 1 || a.registrations[0].ClientName != "Duq" ||
		!reflect.DeepEqual(a.registrations[0].RedirectURIs, client.RedirectURIs) {
		t.Errorf("SignIn() = %v and registered %+v; want one registration of Duq with the redirect URIs %v", err, a.registrations, client.RedirectURIs)
	}
	if u, err := url.Parse(link); err != nil || u.Query().Get("client_id") != "registered" {
		t.Errorf("SignIn() gave the fetcher %q; want the client_id %q the registration returned", link, "registered")
	}
}

func TestPipelineOfTwoSessionsWithAnExpiredTokenOnlyTheFirstRenewsIt(t *testing.T) {
	t.Parallel()
	a := &authorization{}
	c := newClient(t, handlerTransport{t: t, handler: protected(t, a, true)}, resultLimit, bodyLimit, discard)
	kept := &grants{}
	oauth := expired("https://auth.test/token")
	oauth.Grants, kept.kept = kept, []json.RawMessage{oauth.Grant}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = c.Tools(t.Context(), connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http", OAuth: oauth})
		})
	}
	wg.Wait()

	var g grant
	if err := errors.Join(errs...); err != nil || a.tokens != 1 || json.Unmarshal(kept.kept[len(kept.kept)-1], &g) != nil || g.Token.AccessToken != "t1" {
		t.Errorf("two Tools() sessions returned %v after %d renewals, and the grant kept last is %+v; want nil after one renewal kept as t1", err, a.tokens, g)
	}
}

func TestPipelineAKeptSignInKeepsItsForm(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newClient(t, handlerTransport{t: t, handler: protected(t, &authorization{}, true)}, resultLimit, bodyLimit, discard)
		kept := &grants{}
		fetch := func(_ context.Context, _, state string) (connectors.Authorization, error) {
			return connectors.Authorization{Code: "code", State: state}, nil
		}

		_, err := c.SignIn(t.Context(), connectors.Server{
			URL: "https://server.test/mcp", Transport: "streamable-http",
			OAuth: &connectors.OAuth{Client: client, Grants: kept},
		}, fetch)

		expiry, marshaled := time.Now().Add(time.Hour).MarshalJSON()
		want := `{"client_id":"https://duq.example/oauth/client.json","client_secret":"",` +
			`"token_url":"https://auth.test/token","auth_style":0,"token":{"access_token":"t1",` +
			`"token_type":"Bearer","refresh_token":"r","expiry":` + string(expiry) + `,"expires_in":3600}}`
		if err := errors.Join(err, marshaled); err != nil || len(kept.kept) != 1 || string(kept.kept[0]) != want {
			t.Errorf("SignIn() kept %s, %v; want %s, nil", kept.kept, err, want)
		}
	})
}

func TestSignInIsNotBoundedByTheCallTimeout(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newClient(t, handlerTransport{t: t, handler: protected(t, &authorization{}, true)}, resultLimit, bodyLimit, discard)
		fetch := func(ctx context.Context, _, state string) (connectors.Authorization, error) {
			wait, cancel := context.WithTimeout(ctx, 2*timeout)
			defer cancel()
			<-wait.Done()
			return connectors.Authorization{Code: "code", State: state}, nil
		}

		got, err := c.SignIn(t.Context(), connectors.Server{
			URL: "https://server.test/mcp", Transport: "streamable-http",
			OAuth: unsigned(),
		}, fetch)

		if err != nil || !reflect.DeepEqual(got, []connectors.Definition(nil)) {
			t.Errorf("SignIn() = %+v, %v; want no tools, nil", got, err)
		}
	})
}

func TestAFetchThatFailsEndsTheSignInWithItsErrorAndIsAskedOnce(t *testing.T) {
	t.Parallel()
	c := newClient(t, handlerTransport{t: t, handler: protected(t, &authorization{}, true)}, resultLimit, bodyLimit, discard)
	refused := errors.New("refused")
	fetches := 0
	kept := &grants{}

	_, err := c.SignIn(t.Context(), connectors.Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &connectors.OAuth{Client: client, Grants: kept},
	}, func(context.Context, string, string) (connectors.Authorization, error) {
		fetches++
		return connectors.Authorization{}, refused
	})

	if !errors.Is(err, refused) || fetches != 1 {
		t.Errorf("SignIn() = %v after %d fetches; want %v after one", err, fetches, refused)
	}
	if len(kept.kept) != 0 {
		t.Errorf("SignIn() kept %s; want no grant", kept.kept)
	}
}

func TestPipelineATokenEndpointThatNamesAnErrorEndsTheSignInAsARefusal(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.Handle("/", protected(t, &authorization{}, true))
	mux.HandleFunc("auth.test/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		if _, err := w.Write([]byte(`{"error":"invalid_grant","error_description":"used"}`)); err != nil {
			t.Error(err)
		}
	})
	c := newClient(t, handlerTransport{t: t, handler: mux}, resultLimit, bodyLimit, discard)
	kept := &grants{}

	_, err := c.SignIn(t.Context(), connectors.Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &connectors.OAuth{Client: client, Grants: kept},
	}, func(_ context.Context, _, state string) (connectors.Authorization, error) {
		return connectors.Authorization{Code: "code", State: state}, nil
	})

	var refused connectors.RefusalError
	if want := (connectors.RefusalError{Code: "invalid_grant", Description: "used"}); !errors.As(err, &refused) || refused != want || len(kept.kept) != 0 {
		t.Errorf("SignIn() = %v and kept %s; want an error that holds %+v and no grant", err, kept.kept, want)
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

// grants are the grants of a server kept in memory, the last the grant kept last.
type grants struct {
	mu   sync.Mutex
	kept []json.RawMessage
}

func (g *grants) Keep(_ context.Context, grant json.RawMessage) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.kept = append(g.kept, grant)
	return nil
}

func (g *grants) Renew(_ context.Context, renew func(kept json.RawMessage) (json.RawMessage, error)) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	last := g.kept[len(g.kept)-1]
	renewed, err := renew(last)
	if err == nil && !bytes.Equal(renewed, last) {
		g.kept = append(g.kept, renewed)
	}
	return err
}

// unsigned returns the OAuth of a server Duq has not signed in to, which keeps its grant in memory.
func unsigned() *connectors.OAuth {
	return &connectors.OAuth{Client: client, Grants: &grants{}}
}

// expired returns the OAuth of a server with a kept expired token that has a refresh token, renewed at tokenURL.
func expired(tokenURL string) *connectors.OAuth {
	g := json.RawMessage(`{"client_id":"` + client.ClientID + `","token_url":"` + tokenURL +
		`","token":{"access_token":"t0","refresh_token":"r","expiry":"1999-01-01T00:00:00Z"}}`)
	return &connectors.OAuth{Client: client, Grant: g, Grants: &grants{kept: []json.RawMessage{g}}}
}

func TestARefusedRenewalIsUnauthorized(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.Handle("server.test/", protected(t, &authorization{}, true))
	mux.HandleFunc("refusing.test/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		if _, err := w.Write([]byte(`{"error":"invalid_grant"}`)); err != nil {
			t.Error(err)
		}
	})
	c := newClient(t, handlerTransport{t: t, handler: mux}, resultLimit, bodyLimit, discard)

	_, err := c.Tools(t.Context(), connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: expired("https://refusing.test/token")})

	if !errors.Is(err, connectors.ErrUnauthorized) {
		t.Errorf("Tools() with a refused renewal = %v; want %v", err, connectors.ErrUnauthorized)
	}
}

func TestAnUnreachableTokenEndpointIsNotUnauthorized(t *testing.T) {
	t.Parallel()
	c := newClient(t, downTransport{handlerTransport{t: t, handler: protected(t, &authorization{}, true)}}, resultLimit, bodyLimit, discard)

	_, err := c.Tools(t.Context(), connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: expired("https://down.test/token")})

	if err == nil || errors.Is(err, connectors.ErrUnauthorized) || !strings.Contains(err.Error(), "unreachable") {
		t.Errorf("Tools() with an unreachable token endpoint = %v; want the error %q of the token endpoint, not %v", err, "unreachable", connectors.ErrUnauthorized)
	}
}

// failingGrants are grants whose renewal fails with err, as a store that fails does.
type failingGrants struct{ err error }

func (failingGrants) Keep(context.Context, json.RawMessage) error { return nil }

func (g failingGrants) Renew(context.Context, func(json.RawMessage) (json.RawMessage, error)) error {
	return g.err
}

func TestPipelineARenewalTheStoreFailsIsTheCallsError(t *testing.T) {
	t.Parallel()
	c := newClient(t, handlerTransport{t: t, handler: protected(t, &authorization{}, true, &sdk.Tool{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)})},
		resultLimit, bodyLimit, discard)
	broken := errors.New("the store is broken")
	oauth := expired("https://auth.test/token")
	oauth.Grants = failingGrants{err: broken}

	_, err := c.Call(t.Context(), connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http", OAuth: oauth}, "c", json.RawMessage(`{}`))

	if !errors.Is(err, broken) || errors.Is(err, connectors.ErrUnauthorized) {
		t.Errorf("Call() with a renewal the store fails = %v; want an error that holds %v and is not %v", err, broken, connectors.ErrUnauthorized)
	}
}

// Pipeline: A sign-in names a response past the bound as every method does.
func TestASignInNamesAResponsePastTheBound(t *testing.T) {
	t.Parallel()
	c := newClient(t, handlerTransport{t: t, handler: serving("", &sdk.StreamableHTTPOptions{JSONResponse: true})}, resultLimit, 10, discard)

	_, err := c.SignIn(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
		func(context.Context, string, string) (connectors.Authorization, error) {
			t.Error("the sign-in fetched a code; want none of a server that asks for none")
			return connectors.Authorization{}, nil
		})

	want := "answered with more than 10 bytes: the answer is longer than Duq reads"
	if !errors.Is(err, connectors.ErrTooLarge) || err.Error() != want {
		t.Errorf("SignIn() = %v; want %v as %q", err, connectors.ErrTooLarge, want)
	}
}
