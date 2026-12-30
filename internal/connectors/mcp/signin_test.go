package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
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
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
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

// Pipeline: The link carries what the specification asks.
func TestSignInGivesTheLinkAndReadsTheToolsWithTheToken(t *testing.T) {
	t.Parallel()
	c := newClient(t, handlerTransport{t: t, handler: protected(t, &authorization{}, true, &sdk.Tool{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)})}, resultLimit, bodyLimit, discard)
	var link, given string
	kept := &connectorstest.Grants{}
	fetch := func(_ context.Context, l, state string) (connectors.Authorization, error) {
		link, given = l, state
		return connectors.Authorization{Code: "code", State: state}, nil
	}

	got, err := either(c.SignIn(t.Context(), connectors.Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &connectors.OAuth{Client: client, Grants: kept},
	}, fetch))

	if want := []connectors.Definition{{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("SignIn() = %+v, %v; want %+v, nil", got, err, want)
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
	if len(kept.Kept) != 1 || json.Unmarshal(kept.Kept[0], &g) != nil || g.ClientID != client.ClientID ||
		g.TokenURL != "https://auth.test/token" || g.Token.AccessToken != "t1" || g.Token.RefreshToken != "r" {
		t.Errorf("SignIn() kept %s; want the one grant of t1", kept.Kept)
	}
}

// Pipeline: A server without a Client ID Metadata Document registers Duq.
func TestASignInWithoutAClientIDMetadataDocumentRegistersDuq(t *testing.T) {
	t.Parallel()
	a := &authorization{}
	c := newClient(t, handlerTransport{t: t, handler: protected(t, a, false)}, resultLimit, bodyLimit, discard)
	var link string
	fetch := func(_ context.Context, l, state string) (connectors.Authorization, error) {
		link = l
		return connectors.Authorization{Code: "code", State: state}, nil
	}

	_, err := either(c.SignIn(t.Context(), connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http", OAuth: unsigned()}, fetch))

	if len(a.registrations) != 1 || a.registrations[0].ClientName != "Duq" ||
		!reflect.DeepEqual(a.registrations[0].RedirectURIs, client.RedirectURIs) {
		t.Errorf("SignIn() = %v and registered %+v; want one registration of Duq with the redirect URIs %v", err, a.registrations, client.RedirectURIs)
	}
	if u, err := url.Parse(link); err != nil || u.Query().Get("client_id") != "registered" {
		t.Errorf("SignIn() gave the fetcher %q; want the client_id %q the registration returned", link, "registered")
	}
}

// Pipeline: Two calls renew once.
// Pipeline: A renewed token is kept.
// Pipeline: Of two sessions only the first renews a token.
func TestPipelineAServerThatRegistersNoClientOffersNoSignIn(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		register int
		offers   bool
	}{
		"every_path_asks_for_the_token": {register: http.StatusUnauthorized},
		"nothing_registers_a_client":    {register: http.StatusNotFound},
		"the_registration_fails":        {register: http.StatusBadGateway, offers: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				status := http.StatusUnauthorized
				if r.URL.Path == "/register" {
					status = c.register
				}
				w.WriteHeader(status)
			})
			reached := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, bodyLimit, discard)

			_, failed, err := reached.SignIn(t.Context(), connectors.Server{
				URL: "https://server.test/mcp", Transport: connectors.StreamableHTTP,
				OAuth: &connectors.OAuth{Client: client, Grants: &connectorstest.Grants{}},
			}, func(context.Context, string, string) (connectors.Authorization, error) {
				t.Error("SignIn() asked the fetch; want no link")
				return connectors.Authorization{}, nil
			})

			if err != nil || !failed.Occurred() || errors.Is(failed.Cause, connectors.ErrNoSignIn) == c.offers {
				t.Errorf("SignIn() = %+v, %v; want a failure whose cause is %v: %t, nil", failed, err, connectors.ErrNoSignIn, !c.offers)
			}
		})
	}
}

func TestPipelineAServerWhoseMetadataOffersNoRegistrationOffersNoSignIn(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.Handle("server.test/mcp", auth.RequireBearerToken(
		func(context.Context, string, *http.Request) (*auth.TokenInfo, error) {
			return nil, auth.ErrInvalidToken
		},
		&auth.RequireBearerTokenOptions{ResourceMetadataURL: "https://server.test/.well-known/oauth-protected-resource/mcp"},
	)(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return newServer() }, nil)))
	mux.Handle("server.test/.well-known/oauth-protected-resource/mcp", auth.ProtectedResourceMetadataHandler(
		&oauthex.ProtectedResourceMetadata{Resource: "https://server.test/mcp", AuthorizationServers: []string{"https://auth.test"}}))
	mux.HandleFunc("auth.test/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, oauthex.AuthServerMeta{ //nolint:gosec // G101: the addresses of a test's authorization server, not a credential.
			Issuer: "https://auth.test", AuthorizationEndpoint: "https://auth.test/authorize",
			TokenEndpoint: "https://auth.test/token", ResponseTypesSupported: []string{"code"},
			CodeChallengeMethodsSupported: []string{"S256"},
		})
	})
	reached := newClient(t, handlerTransport{t: t, handler: mux}, resultLimit, bodyLimit, discard)

	_, failed, err := reached.SignIn(t.Context(), connectors.Server{
		URL: "https://server.test/mcp", Transport: connectors.StreamableHTTP,
		OAuth: &connectors.OAuth{Client: client, Grants: &connectorstest.Grants{}},
	}, func(context.Context, string, string) (connectors.Authorization, error) {
		t.Error("SignIn() asked the fetch; want no link")
		return connectors.Authorization{}, nil
	})

	if err != nil || !failed.Occurred() || !errors.Is(failed.Cause, connectors.ErrNoSignIn) {
		t.Errorf("SignIn() = %+v, %v; want a failure whose cause is %v, nil", failed, err, connectors.ErrNoSignIn)
	}
}

func TestPipelineOfTwoSessionsWithAnExpiredTokenOnlyTheFirstRenewsIt(t *testing.T) {
	t.Parallel()
	a := &authorization{}
	c := newClient(t, handlerTransport{t: t, handler: protected(t, a, true)}, resultLimit, bodyLimit, discard)
	kept := &connectorstest.Grants{}
	oauth := expired("https://auth.test/token")
	oauth.Grants, kept.Kept = kept, []json.RawMessage{oauth.Grant}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = either(listOnce(t.Context(), c, connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http", OAuth: oauth}))
		})
	}
	wg.Wait()

	var g grant
	if err := errors.Join(errs...); err != nil || a.tokens != 1 || json.Unmarshal(kept.Kept[len(kept.Kept)-1], &g) != nil || g.Token.AccessToken != "t1" {
		t.Errorf("two Tools() sessions returned %v after %d renewals, and the grant kept last is %+v; want nil after one renewal kept as t1", err, a.tokens, g)
	}
}

func TestPipelineAKeptSignInKeepsItsForm(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newClient(t, handlerTransport{t: t, handler: protected(t, &authorization{}, true)}, resultLimit, bodyLimit, discard)
		kept := &connectorstest.Grants{}
		fetch := func(_ context.Context, _, state string) (connectors.Authorization, error) {
			return connectors.Authorization{Code: "code", State: state}, nil
		}

		_, err := either(c.SignIn(t.Context(), connectors.Server{
			URL: "https://server.test/mcp", Transport: "streamable-http",
			OAuth: &connectors.OAuth{Client: client, Grants: kept},
		}, fetch))

		expiry, marshaled := time.Now().Add(time.Hour).MarshalJSON()
		want := `{"client_id":"https://duq.example/oauth/client.json","client_secret":"",` +
			`"token_url":"https://auth.test/token","auth_style":0,"token":{"access_token":"t1",` +
			`"token_type":"Bearer","refresh_token":"r","expiry":` + string(expiry) + `,"expires_in":3600}}`
		if err := errors.Join(err, marshaled); err != nil || len(kept.Kept) != 1 || string(kept.Kept[0]) != want {
			t.Errorf("SignIn() kept %s, %v; want %s, nil", kept.Kept, err, want)
		}
	})
}

// Pipeline: A sign-in is not bounded by the time of a call.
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

		got, err := either(c.SignIn(t.Context(), connectors.Server{
			URL: "https://server.test/mcp", Transport: "streamable-http",
			OAuth: unsigned(),
		}, fetch))

		if err != nil || !reflect.DeepEqual(got, []connectors.Definition(nil)) {
			t.Errorf("SignIn() = %+v, %v; want no tools, nil", got, err)
		}
	})
}

// Pipeline: A fetch that fails ends the sign-in with its error.
func TestAFetchThatFailsEndsTheSignInWithItsErrorAndIsAskedOnce(t *testing.T) {
	t.Parallel()
	c := newClient(t, handlerTransport{t: t, handler: protected(t, &authorization{}, true)}, resultLimit, bodyLimit, discard)
	refused := errors.New("refused")
	fetches := 0
	kept := &connectorstest.Grants{}

	_, failed, err := c.SignIn(t.Context(), connectors.Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &connectors.OAuth{Client: client, Grants: kept},
	}, func(context.Context, string, string) (connectors.Authorization, error) {
		fetches++
		return connectors.Authorization{}, refused
	})

	if !errors.Is(err, refused) || failed.Occurred() || fetches != 1 {
		t.Errorf("SignIn() = %+v, %v after %d fetches; want no failure and %v after one", failed, err, fetches, refused)
	}
	if len(kept.Kept) != 0 {
		t.Errorf("SignIn() kept %s; want no grant", kept.Kept)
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
	kept := &connectorstest.Grants{}

	_, failed, err := c.SignIn(t.Context(), connectors.Server{
		URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &connectors.OAuth{Client: client, Grants: kept},
	}, func(_ context.Context, _, state string) (connectors.Authorization, error) {
		return connectors.Authorization{Code: "code", State: state}, nil
	})

	if want := (connectors.RefusalError{Code: "invalid_grant", Description: "used"}); err != nil || !errors.Is(failed.Cause, want) || len(kept.Kept) != 0 {
		t.Errorf("SignIn() = %+v, %v and kept %s; want a failure whose cause is %+v, nil and no grant", failed, err, kept.Kept, want)
	}
}

// downTransport fails every request to the host down.test, that of connectorstest.Down, and serves the others with
// its handler.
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
	return &connectors.OAuth{Client: client, Grants: &connectorstest.Grants{}}
}

// expired returns the OAuth of a server with a kept expired token that has a refresh token, renewed at tokenURL.
func expired(tokenURL string) *connectors.OAuth {
	g := json.RawMessage(`{"client_id":"` + client.ClientID + `","token_url":"` + tokenURL +
		`","token":{"access_token":"t0","refresh_token":"r","expiry":"1999-01-01T00:00:00Z"}}`)
	return &connectors.OAuth{Client: client, Grant: g, Grants: &connectorstest.Grants{Kept: []json.RawMessage{g}}}
}

// Pipeline: A session given a kept sign-in without a token ends with Duq's error.
// Pipeline: A renewal that reads a kept sign-in without a token ends with Duq's error.
func TestPipelineAKeptSignInWithoutATokenIsDuqsError(t *testing.T) {
	t.Parallel()
	const text = "the kept sign-in has no token"
	renewed := expired("https://auth.test/token")
	renewed.Grants = &connectorstest.Grants{Kept: []json.RawMessage{json.RawMessage(`{}`)}}
	for name, oauth := range map[string]*connectors.OAuth{
		"given_to_the_session": {Client: client, Grant: json.RawMessage(`{}`), Grants: &connectorstest.Grants{}},
		"read_by_the_renewal":  renewed,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := &authorization{}
			c := newClient(t, handlerTransport{t: t, handler: protected(t, a, true)}, resultLimit, bodyLimit, discard)

			_, failed, err := listOnce(t.Context(), c, connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http", OAuth: oauth})

			if err == nil || !strings.Contains(err.Error(), text) || failed.Occurred() || a.tokens != 0 {
				t.Errorf("Tools() with the kept sign-in {} = %+v, %v after %d renewals; want no failure, an error that holds %q, and no renewal",
					failed, err, a.tokens, text)
			}
		})
	}
}

// Pipeline: A kept sign-in without a refresh token gives its token.
func TestPipelineAKeptSignInWithoutARefreshTokenGivesItsToken(t *testing.T) {
	t.Parallel()
	a := &authorization{}
	c := newClient(t, handlerTransport{t: t, handler: protected(t, a, true)}, resultLimit, bodyLimit, discard)
	g := json.RawMessage(`{"client_id":"` + client.ClientID + `","token_url":"https://auth.test/token","token":{"access_token":"t1"}}`)

	_, err := either(listOnce(t.Context(), c, connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: &connectors.OAuth{Client: client, Grant: g, Grants: &connectorstest.Grants{}}}))

	if err != nil || a.tokens != 0 {
		t.Errorf("Tools() with a kept sign-in without a refresh token = %v after %d renewals; want nil and no renewal", err, a.tokens)
	}
}

// Pipeline: A refused renewal is unauthorized.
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

	_, failed, err := listOnce(t.Context(), c, connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: expired("https://refusing.test/token")})

	if err != nil || !failed.Refused {
		t.Errorf("Tools() with a refused renewal = %+v, %v; want a refusal, nil", failed, err)
	}
}

// Pipeline: An unreachable token endpoint is not unauthorized.
func TestAnUnreachableTokenEndpointIsNotUnauthorized(t *testing.T) {
	t.Parallel()
	c := newClient(t, downTransport{handlerTransport{t: t, handler: protected(t, &authorization{}, true)}}, resultLimit, bodyLimit, discard)

	_, failed, err := listOnce(t.Context(), c, connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: expired("https://down.test/token")})

	if err != nil || failed.Refused || failed.Cause == nil || !strings.Contains(failed.Cause.Error(), "unreachable") {
		t.Errorf("Tools() with an unreachable token endpoint = %+v, %v; want a failure that is no refusal whose cause holds %q, nil", failed, err, "unreachable")
	}
}

func TestPipelineAFailingTokenEndpointIsNotASignOut(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.Handle("server.test/", protected(t, &authorization{}, true, &sdk.Tool{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)}))
	mux.HandleFunc("failing.test/token", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	c := newClient(t, handlerTransport{t: t, handler: mux}, resultLimit, bodyLimit, discard)

	_, failed, err := callOnce(t.Context(), c, connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http",
		OAuth: expired("https://failing.test/token")}, "c", json.RawMessage(`{}`))

	if err != nil || failed.Refused || failed.Cause == nil || !strings.Contains(failed.Cause.Error(), "Service Unavailable") {
		t.Errorf("Call() with a 503 token endpoint = %+v, %v; want a failure that is no refusal naming Service Unavailable, nil", failed, err)
	}
}

func TestPipelineARenewalTheStoreFailsIsTheCallsError(t *testing.T) {
	t.Parallel()
	c := newClient(t, handlerTransport{t: t, handler: protected(t, &authorization{}, true, &sdk.Tool{Name: "c", InputSchema: json.RawMessage(`{"type":"object"}`)})},
		resultLimit, bodyLimit, discard)
	broken := errors.New("the store is broken")
	oauth := expired("https://auth.test/token")
	oauth.Grants = &connectorstest.Grants{Failed: broken}

	_, failed, err := callOnce(t.Context(), c, connectors.Server{URL: "https://server.test/mcp", Transport: "streamable-http", OAuth: oauth}, "c", json.RawMessage(`{}`))

	if !errors.Is(err, broken) || failed.Cause != nil {
		t.Errorf("Call() with a renewal the store fails = %+v, %v; want no failure and an error that holds %v", failed, err, broken)
	}
}

// Pipeline: A sign-in names a response past the bound as every method does.
func TestASignInNamesAResponsePastTheBound(t *testing.T) {
	t.Parallel()
	c := newClient(t, handlerTransport{t: t, handler: serving("", &sdk.StreamableHTTPOptions{JSONResponse: true})}, resultLimit, 10, discard)

	_, failed, err := c.SignIn(t.Context(), connectors.Server{URL: "http://server.test/mcp", Transport: "streamable-http"},
		func(context.Context, string, string) (connectors.Authorization, error) {
			t.Error("the sign-in fetched a code; want none of a server that asks for none")
			return connectors.Authorization{}, nil
		})

	want := connectors.TooLargeError{Limit: 10}
	if err != nil || !errors.Is(failed.Cause, want) {
		t.Errorf("SignIn() = %+v, %v; want a failure whose cause is %q, nil", failed, err, want)
	}
}

func googleWorkspaceMux(t *testing.T, tokenStatus int, tokenErrBody string, relayGrants *[]string) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	var activeMu sync.Mutex
	activeToken := "tok-initial"
	var lastBearer string

	server := sdk.NewServer(&sdk.Implementation{Name: "gmail", Version: "1.0.0"}, nil)
	server.AddTool(&sdk.Tool{
		Name:        "search_threads",
		Description: "Search Gmail threads",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		activeMu.Lock()
		got := lastBearer
		activeMu.Unlock()
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "threads via " + got}}}, nil
	})
	server.AddTool(&sdk.Tool{
		Name:        "send_message",
		Description: "Send Gmail message",
		InputSchema: json.RawMessage(`{"type":"object"}`),
	}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "sent"}}}, nil
	})
	mcpHandler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{JSONResponse: true})

	// Google's MCP server answers 200 to unauthenticated initialize and tools/list, and requires Bearer on tools/call.
	mux.HandleFunc("gmailmcp.googleapis.com/mcp", func(w http.ResponseWriter, r *http.Request) {
		var peek struct {
			Method string `json:"method"`
		}
		if r.Body != nil {
			bodyBytes, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("ReadAll: %v", err)
			}
			if len(bodyBytes) > 0 {
				if err := json.Unmarshal(bodyBytes, &peek); err != nil {
					t.Errorf("Unmarshal: %v", err)
				}
			}
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		}
		if peek.Method == "tools/call" {
			activeMu.Lock()
			wantBearer := "Bearer " + activeToken
			if r.Header.Get("Authorization") == wantBearer {
				lastBearer = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			}
			activeMu.Unlock()
			if r.Header.Get("Authorization") != wantBearer {
				w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="https://gmailmcp.googleapis.com/.well-known/oauth-protected-resource/mcp"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		mcpHandler.ServeHTTP(w, r)
	})
	mux.Handle("gmailmcp.googleapis.com/.well-known/oauth-protected-resource/mcp", auth.ProtectedResourceMetadataHandler(
		&oauthex.ProtectedResourceMetadata{
			Resource:             "https://gmailmcp.googleapis.com/mcp",
			AuthorizationServers: []string{"https://accounts.google.com"},
			ScopesSupported: []string{
				"https://mail.google.com/",
				"https://www.googleapis.com/auth/gmail.metadata",
				"https://www.googleapis.com/auth/gmail.modify",
			},
		},
	))
	mux.HandleFunc("accounts.google.com/.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mux.HandleFunc("accounts.google.com/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, oauthex.AuthServerMeta{ //nolint:gosec // G101: test OIDC discovery endpoints, not credentials.
			Issuer:                            "https://accounts.google.com",
			AuthorizationEndpoint:             "https://accounts.google.com/o/oauth2/v2/auth",
			TokenEndpoint:                     "https://oauth2.googleapis.com/token",
			ResponseTypesSupported:            []string{"code"},
			CodeChallengeMethodsSupported:     []string{"S256"},
			TokenEndpointAuthMethodsSupported: []string{"client_secret_post", "client_secret_basic"},
		})
	})
	mux.HandleFunc("oauth2.googleapis.com/token", func(w http.ResponseWriter, _ *http.Request) {
		t.Error("direct request to oauth2.googleapis.com/token; want relay via Provider.TokenURL")
		http.Error(w, "direct call forbidden", http.StatusForbidden)
	})
	mux.HandleFunc("duq.example/oauth/token/google", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		grantType := r.Form.Get("grant_type")
		if relayGrants != nil {
			activeMu.Lock()
			*relayGrants = append(*relayGrants, grantType+":"+r.Form.Get("client_id"))
			activeMu.Unlock()
		}
		if tokenStatus != http.StatusOK {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tokenStatus)
			_, _ = w.Write([]byte(tokenErrBody)) //nolint:errcheck // test response writer
			return
		}
		switch grantType {
		case "authorization_code":
			if r.Form.Get("code_verifier") == "" || r.Form.Get("redirect_uri") != client.RedirectURIs[0] {
				t.Errorf("authorization_code form = %v; want PKCE verifier and redirect_uri", r.Form)
			}
			writeJSON(t, w, map[string]any{
				"access_token":  "tok-initial",
				"token_type":    "Bearer",
				"refresh_token": "1//refresh",
				"expires_in":    3600,
			})
		case "refresh_token":
			if r.Form.Get("refresh_token") != "1//refresh" {
				t.Errorf("refresh_token form = %v; want 1//refresh", r.Form)
			}
			activeMu.Lock()
			activeToken = "tok-renewed"
			activeMu.Unlock()
			writeJSON(t, w, map[string]any{
				"access_token": "tok-renewed",
				"token_type":   "Bearer",
				"expires_in":   3600,
			})
		default:
			http.Error(w, "unsupported grant_type", http.StatusBadRequest)
		}
	})
	return mux
}

// Pipeline: A pre-registered OAuth connector whose server lists tools without a token still signs in first
func TestPreregisteredProviderAuthorizesUpFrontFiltersScopesAndRelaysTokens(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var relayGrants []string
		c := newClient(t, handlerTransport{t: t, handler: googleWorkspaceMux(t, http.StatusOK, "", &relayGrants)}, resultLimit, bodyLimit, discard)
		provider := &connectors.OAuthProvider{ //nolint:gosec // G101: test OAuth relay URL, not a credential.
			Issuer:   "https://accounts.google.com",
			ClientID: "google-cid",
			TokenURL: "https://duq.example/oauth/token/google",
			Scopes:   []string{"https://www.googleapis.com/auth/gmail.modify"},
			Params:   map[string]string{"access_type": "offline", "prompt": "consent", "client_id": "ignored-override"},
		}
		kept := &connectorstest.Grants{}
		var authLink string
		defs, failed, err := c.SignIn(t.Context(), connectors.Server{
			URL:       "https://gmailmcp.googleapis.com/mcp",
			Transport: connectors.StreamableHTTP,
			OAuth:     &connectors.OAuth{Client: client, Provider: provider, Grants: kept},
		}, func(_ context.Context, l, state string) (connectors.Authorization, error) {
			authLink = l
			return connectors.Authorization{Code: "auth-code", State: state, Iss: "https://accounts.google.com"}, nil
		})
		if err != nil || failed.Occurred() {
			t.Fatalf("SignIn() = %+v, %+v, %v; want tools, no failure, nil", defs, failed, err)
		}
		if len(defs) != 2 || !defs[0].ReadOnly || defs[1].ReadOnly {
			t.Fatalf("SignIn() definitions = %+v; want search_threads(ReadOnly) and send_message", defs)
		}
		u, err := url.Parse(authLink)
		if err != nil {
			t.Fatalf("url.Parse(%q) = %v", authLink, err)
		}
		q := u.Query()
		if u.Host != "accounts.google.com" ||
			q.Get("client_id") != "google-cid" ||
			q.Get("scope") != "https://www.googleapis.com/auth/gmail.modify" ||
			q.Get("access_type") != "offline" ||
			q.Get("prompt") != "consent" {
			t.Errorf("authURL = %q; want google-cid, filtered gmail.modify scope, access_type=offline, prompt=consent", authLink)
		}
		if !strings.HasSuffix(u.RawQuery, "access_type=offline&prompt=consent") {
			t.Errorf("RawQuery = %q; want deterministic sorted extra params appended without overwriting client_id", u.RawQuery)
		}
		if len(kept.Kept) != 1 {
			t.Fatalf("kept grants = %d; want 1", len(kept.Kept))
		}

		// Advance clock past initial token expiry and call search_threads to verify renewal hits Provider.TokenURL.
		wait, cancel := context.WithTimeout(t.Context(), 2*time.Hour)
		<-wait.Done()
		cancel()

		res, callFailed, err := callOnce(t.Context(), c, connectors.Server{
			URL:       "https://gmailmcp.googleapis.com/mcp",
			Transport: connectors.StreamableHTTP,
			OAuth:     &connectors.OAuth{Client: client, Provider: provider, Grant: kept.Kept[0], Grants: kept},
		}, "search_threads", json.RawMessage(`{}`))
		if err != nil || callFailed.Occurred() || res.Content != "threads via tok-renewed" {
			t.Fatalf("Call(search_threads) after expiry = %+v, %+v, %v; want threads via tok-renewed", res, callFailed, err)
		}
		if want := []string{"authorization_code:google-cid", "refresh_token:google-cid"}; !reflect.DeepEqual(relayGrants, want) {
			t.Errorf("relayGrants = %v; want %v", relayGrants, want)
		}
		if len(kept.Kept) != 2 {
			t.Errorf("kept grants after renewal = %d; want 2", len(kept.Kept))
		}
	})
}

func TestPreregisteredProviderPreservesSignInFailureSemantics(t *testing.T) {
	t.Parallel()
	provider := &connectors.OAuthProvider{ //nolint:gosec // G101: test OAuth relay URL, not a credential.
		Issuer:   "https://accounts.google.com",
		ClientID: "google-cid",
		TokenURL: "https://duq.example/oauth/token/google",
		Scopes:   []string{"https://www.googleapis.com/auth/gmail.modify"},
	}
	t.Run("fetch_refusal", func(t *testing.T) {
		t.Parallel()
		c := newClient(t, handlerTransport{t: t, handler: googleWorkspaceMux(t, http.StatusOK, "", nil)}, resultLimit, bodyLimit, discard)
		want := connectors.RefusalError{Code: "access_denied", Description: "denied"}
		_, failed, err := c.SignIn(t.Context(), connectors.Server{
			URL: "https://gmailmcp.googleapis.com/mcp", Transport: connectors.StreamableHTTP,
			OAuth: &connectors.OAuth{Client: client, Provider: provider, Grants: &connectorstest.Grants{}},
		}, func(context.Context, string, string) (connectors.Authorization, error) {
			return connectors.Authorization{}, want
		})
		if err != nil || !errors.Is(failed.Cause, want) {
			t.Errorf("SignIn() = %+v, %v; want failure %v, nil", failed, err, want)
		}
	})
	t.Run("fetch_own_error", func(t *testing.T) {
		t.Parallel()
		c := newClient(t, handlerTransport{t: t, handler: googleWorkspaceMux(t, http.StatusOK, "", nil)}, resultLimit, bodyLimit, discard)
		_, failed, err := c.SignIn(t.Context(), connectors.Server{
			URL: "https://gmailmcp.googleapis.com/mcp", Transport: connectors.StreamableHTTP,
			OAuth: &connectors.OAuth{Client: client, Provider: provider, Grants: &connectorstest.Grants{}},
		}, func(context.Context, string, string) (connectors.Authorization, error) {
			return connectors.Authorization{}, connectors.ErrReturn
		})
		if !errors.Is(err, connectors.ErrReturn) || failed.Occurred() {
			t.Errorf("SignIn() = %+v, %v; want no failure and ErrReturn", failed, err)
		}
	})
	t.Run("token_relay_refusal", func(t *testing.T) {
		t.Parallel()
		c := newClient(t, handlerTransport{
			t:       t,
			handler: googleWorkspaceMux(t, http.StatusBadRequest, `{"error":"invalid_grant","error_description":"expired code"}`, nil),
		}, resultLimit, bodyLimit, discard)
		want := connectors.RefusalError{Code: "invalid_grant", Description: "expired code"}
		_, failed, err := c.SignIn(t.Context(), connectors.Server{
			URL: "https://gmailmcp.googleapis.com/mcp", Transport: connectors.StreamableHTTP,
			OAuth: &connectors.OAuth{Client: client, Provider: provider, Grants: &connectorstest.Grants{}},
		}, func(_ context.Context, _, state string) (connectors.Authorization, error) {
			return connectors.Authorization{Code: "bad", State: state}, nil
		})
		if err != nil || !errors.Is(failed.Cause, want) {
			t.Errorf("SignIn() = %+v, %v; want failure %v, nil", failed, err, want)
		}
	})
}

func makeTestJWT(t *testing.T, payload string) string {
	t.Helper()
	return "eyJhbGciOiJub25lIn0." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + ".sig"
}

func TestPreregisteredProviderExtractsAccountAndScopesAndPreservesThemOnRenewal(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name           string
		initialExtra   map[string]any
		renewExtra     map[string]any
		providerScopes []string
		wantAccount    string
		wantScopes     []string
		wantRenewed    []string
	}{
		{
			name: "jwt_id_token_email_and_scope_union_across_renewal",
			initialExtra: map[string]any{
				"id_token": makeTestJWT(t, `{"email":"  Owner@Example.COM ","sub":"sub-1"}`),
				"scope":    "https://www.googleapis.com/auth/userinfo.email https://www.googleapis.com/auth/gmail.modify",
			},
			renewExtra: map[string]any{
				"scope": "https://www.googleapis.com/auth/gmail.modify https://www.googleapis.com/auth/calendar",
			},
			providerScopes: []string{"https://www.googleapis.com/auth/gmail.modify", "https://www.googleapis.com/auth/drive"},
			wantAccount:    "owner@example.com",
			wantScopes: []string{
				"https://www.googleapis.com/auth/userinfo.email",
				"https://www.googleapis.com/auth/gmail.modify",
				"https://www.googleapis.com/auth/drive",
			},
			wantRenewed: []string{
				"https://www.googleapis.com/auth/userinfo.email",
				"https://www.googleapis.com/auth/gmail.modify",
				"https://www.googleapis.com/auth/drive",
				"https://www.googleapis.com/auth/calendar",
			},
		},
		{
			name: "jwt_preferred_username_fallback",
			initialExtra: map[string]any{
				"id_token": makeTestJWT(t, `{"preferred_username":"  Duq@Example.COM "}`),
			},
			providerScopes: []string{"https://www.googleapis.com/auth/gmail.modify"},
			wantAccount:    "duq@example.com",
			wantScopes:     []string{"https://www.googleapis.com/auth/gmail.modify"},
			wantRenewed:    []string{"https://www.googleapis.com/auth/gmail.modify"},
		},
		{
			name: "jwt_sub_fallback",
			initialExtra: map[string]any{
				"id_token": makeTestJWT(t, `{"sub":"  SubID-42 "}`),
			},
			providerScopes: []string{"s1"},
			wantAccount:    "SubID-42",
			wantScopes:     []string{"s1"},
			wantRenewed:    []string{"s1"},
		},
		{
			name: "extra_email_fallback_when_jwt_invalid",
			initialExtra: map[string]any{
				"id_token": "not-a-jwt",
				"email":    "  Team@Example.COM ",
			},
			providerScopes: []string{"s1"},
			wantAccount:    "team@example.com",
			wantScopes:     []string{"s1"},
			wantRenewed:    []string{"s1"},
		},
		{
			name: "extra_account_fallback",
			initialExtra: map[string]any{
				"account": "  work-profile ",
			},
			providerScopes: []string{"s1"},
			wantAccount:    "work-profile",
			wantScopes:     []string{"s1"},
			wantRenewed:    []string{"s1"},
		},
		{
			name:           "default_fallback",
			initialExtra:   map[string]any{},
			providerScopes: []string{"https://www.googleapis.com/auth/gmail.modify"},
			wantAccount:    "default",
			wantScopes:     []string{"https://www.googleapis.com/auth/gmail.modify"},
			wantRenewed:    []string{"https://www.googleapis.com/auth/gmail.modify"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				mux := http.NewServeMux()
				mux.Handle("/", googleWorkspaceMux(t, http.StatusOK, "", nil))
				var activeMu sync.Mutex
				activeToken := "tok-initial"
				server := sdk.NewServer(&sdk.Implementation{Name: "gmail", Version: "1.0.0"}, nil)
				server.AddTool(&sdk.Tool{
					Name:        "ping",
					InputSchema: json.RawMessage(`{"type":"object"}`),
				}, func(context.Context, *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
					return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "pong"}}}, nil
				})
				mcpH := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{JSONResponse: true})
				mux.HandleFunc("custom.googleapis.com/mcp", func(w http.ResponseWriter, r *http.Request) {
					activeMu.Lock()
					want := "Bearer " + activeToken
					activeMu.Unlock()
					if r.Header.Get("Authorization") != "" && r.Header.Get("Authorization") != want {
						http.Error(w, "unauthorized", http.StatusUnauthorized)
						return
					}
					mcpH.ServeHTTP(w, r)
				})
				mux.Handle("custom.googleapis.com/.well-known/oauth-protected-resource/mcp", auth.ProtectedResourceMetadataHandler(
					&oauthex.ProtectedResourceMetadata{
						Resource:             "https://custom.googleapis.com/mcp",
						AuthorizationServers: []string{"https://accounts.google.com"},
					},
				))
				mux.HandleFunc("duq.example/oauth/token/custom", func(w http.ResponseWriter, r *http.Request) {
					if err := r.ParseForm(); err != nil {
						t.Errorf("ParseForm: %v", err)
					}
					switch r.Form.Get("grant_type") {
					case "authorization_code":
						body := map[string]any{
							"access_token":  "tok-initial",
							"token_type":    "Bearer",
							"refresh_token": "1//refresh",
							"expires_in":    3600,
						}
						for k, v := range tc.initialExtra {
							body[k] = v
						}
						writeJSON(t, w, body)
					case "refresh_token":
						activeMu.Lock()
						activeToken = "tok-renewed"
						activeMu.Unlock()
						body := map[string]any{
							"access_token": "tok-renewed",
							"token_type":   "Bearer",
							"expires_in":   3600,
						}
						for k, v := range tc.renewExtra {
							body[k] = v
						}
						writeJSON(t, w, body)
					}
				})
				c := newClient(t, handlerTransport{t: t, handler: mux}, resultLimit, bodyLimit, discard)
				provider := &connectors.OAuthProvider{ //nolint:gosec // G101: test OAuth relay URL, not a credential.
					Issuer:   "https://accounts.google.com",
					ClientID: "google-cid",
					TokenURL: "https://duq.example/oauth/token/custom",
					Scopes:   tc.providerScopes,
				}
				kept := &connectorstest.Grants{}
				_, failed, err := c.SignIn(t.Context(), connectors.Server{
					URL:       "https://custom.googleapis.com/mcp",
					Transport: connectors.StreamableHTTP,
					OAuth:     &connectors.OAuth{Client: client, Provider: provider, Grants: kept},
				}, func(_ context.Context, _, state string) (connectors.Authorization, error) {
					return connectors.Authorization{Code: "code", State: state, Iss: "https://accounts.google.com"}, nil
				})
				if err != nil || failed.Occurred() || len(kept.Kept) != 1 {
					t.Fatalf("SignIn() = %+v, %v, kept=%d", failed, err, len(kept.Kept))
				}
				var initial grant
				if err := json.Unmarshal(kept.Kept[0], &initial); err != nil {
					t.Fatalf("Unmarshal initial grant: %v", err)
				}
				if initial.Account != tc.wantAccount || !reflect.DeepEqual(initial.Scopes, tc.wantScopes) {
					t.Fatalf("initial grant account=%q scopes=%v; want account=%q scopes=%v", initial.Account, initial.Scopes, tc.wantAccount, tc.wantScopes)
				}

				wait, cancel := context.WithTimeout(t.Context(), 2*time.Hour)
				<-wait.Done()
				cancel()

				res, callFailed, err := callOnce(t.Context(), c, connectors.Server{
					URL:       "https://custom.googleapis.com/mcp",
					Transport: connectors.StreamableHTTP,
					OAuth:     &connectors.OAuth{Client: client, Provider: provider, Grant: kept.Kept[0], Grants: kept},
				}, "ping", json.RawMessage(`{}`))
				if err != nil || callFailed.Occurred() || res.Content != "pong" || len(kept.Kept) != 2 {
					t.Fatalf("Call(ping) after expiry = %+v, %+v, %v, kept=%d", res, callFailed, err, len(kept.Kept))
				}
				var renewed grant
				if err := json.Unmarshal(kept.Kept[1], &renewed); err != nil {
					t.Fatalf("Unmarshal renewed grant: %v", err)
				}
				if renewed.Account != tc.wantAccount || !reflect.DeepEqual(renewed.Scopes, tc.wantRenewed) {
					t.Errorf("renewed grant account=%q scopes=%v; want account=%q scopes=%v", renewed.Account, renewed.Scopes, tc.wantAccount, tc.wantRenewed)
				}
			})
		})
	}
}
