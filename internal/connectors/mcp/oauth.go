package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// grant is a kept sign-in: the client the authorization server knows Duq as, its token endpoint, and the token.
type grant struct {
	ClientID     string           `json:"client_id"`
	ClientSecret string           `json:"client_secret"`
	TokenURL     string           `json:"token_url"`
	AuthStyle    oauth2.AuthStyle `json:"auth_style"`
	Token        *oauth2.Token    `json:"token"`
}

// SignIn signs in to the server, whose OAuth has no grant, by fetch, keeps the grant by its OAuth's Keep, and returns
// the tools the server lists. The session is bounded by ctx alone. An answer of the token endpoint that names an error
// is the cause of the failure as connectors.RefusalError of its code and description, as a refusal of fetch is.
func (c *Client) SignIn(ctx context.Context, s connectors.Server, fetch connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	var out []connectors.Definition
	failed, err := c.open(ctx, s, fetch, func(ctx context.Context, session *sdk.ClientSession) error {
		return list(ctx, session, &out)
	})
	if failed.Occurred() && failed.Cause != nil && strings.Contains(failed.Cause.Error(), "no configured client registration methods are supported by the authorization server") {
		failed.Cause = connectors.ErrNoSignIn
	}
	if refused, ok := errors.AsType[*oauth2.RetrieveError](failed.Cause); ok && refused.ErrorCode != "" {
		failed.Cause = connectors.RefusalError{Code: refused.ErrorCode, Description: refused.ErrorDescription}
	}
	return out, failed, err
}

// registering is the http.RoundTripper of the authorization server's HTTP client. It notes connectors.ErrNoSignIn when
// the registration of Duq, the one JSON that server is sent, finds no registration there.
type registering struct{ outside }

func (r registering) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := r.outside.RoundTrip(req)
	if err != nil || req.Method != http.MethodPost || req.Header.Get("Content-Type") != "application/json" {
		return resp, err
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed:
		noted(req.Context()).note(true, connectors.ErrNoSignIn)
	}
	return resp, nil
}

// errSignIn is the cause of the failure of a server that answered 401 to a session that does not sign in, and the
// error of the fetch of such a session.
var errSignIn = errors.New("the server asks for a sign-in")

// handler returns the SDK's handler of the sign-in o of a session that lasts as long as ctx, which asks the
// authorization server through authClient: it starts from the kept grant, signs in by fetch, and keeps a grant it is given or renews. A session without a fetch does not
// sign in: asked for a code, it fails. The SDK asks for a code again within the session after a fetch that failed, as
// it falls back from server/discover to initialize: fetch is asked once, and its error is the answer to every later
// ask. An error of fetch is Duq's own, but the authorization server's connectors.RefusalError.
func handler(ctx context.Context, authClient *http.Client, o *connectors.OAuth, fetch connectors.Fetch) (*auth.AuthorizationCodeHandler, error) {
	var failed error
	config := &auth.AuthorizationCodeHandlerConfig{
		ClientIDMetadataDocumentConfig: &auth.ClientIDMetadataDocumentConfig{URL: o.Client.ClientID},
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			RedirectURIs:            o.Client.RedirectURIs,
			TokenEndpointAuthMethod: o.Client.TokenEndpointAuthMethod,
			GrantTypes:              o.Client.GrantTypes,
			ResponseTypes:           o.Client.ResponseTypes,
			ClientName:              o.Client.ClientName,
		}},
		RedirectURL:         o.Client.RedirectURIs[0],
		RequestRefreshToken: true,
		Client:              authClient,
		AuthorizationCodeFetcher: func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			if fetch == nil {
				return nil, errSignIn
			}
			if failed != nil {
				return nil, failed
			}
			link, err := url.Parse(args.URL)
			if err != nil {
				return nil, err
			}
			a, err := fetch(ctx, args.URL, link.Query().Get("state"))
			if _, refused := errors.AsType[connectors.RefusalError](err); err != nil && !refused {
				err = own{err}
			}
			if err != nil {
				failed = err
				return nil, err
			}
			return &auth.AuthorizationResult{Code: a.Code, State: a.State, Iss: a.Iss}, nil
		},
		NewTokenSource: func(refresh context.Context, cfg *oauth2.Config, token *oauth2.Token) (oauth2.TokenSource, error) {
			g := grant{
				ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, TokenURL: cfg.Endpoint.TokenURL,
				AuthStyle: cfg.Endpoint.AuthStyle, Token: token,
			}
			raw, err := g.raw()
			if err == nil {
				err = o.Grants.Keep(ctx, raw)
			}
			if err != nil {
				return nil, own{err}
			}
			return source(ctx, refresh, o, g), nil
		},
	}
	if len(o.Grant) != 0 {
		g, err := keptGrant(o.Grant)
		if err != nil {
			return nil, err
		}
		config.InitialTokenSource = source(ctx, context.WithValue(ctx, oauth2.HTTPClient, authClient), o, g)
	}
	return auth.NewAuthorizationCodeHandler(config)
}

// keptGrant returns the grant of the kept JSON raw, the one reader of a kept grant. A grant without a token is an
// error of Duq's own: the store holds what no sign-in kept.
func keptGrant(raw json.RawMessage) (grant, error) {
	var g grant
	err := json.Unmarshal(raw, &g)
	if err == nil && g.Token == nil {
		err = errors.New("the kept sign-in has no token")
	}
	return g, err
}

// raw returns the grant g as its JSON.
func (g grant) raw() (json.RawMessage, error) {
	return json.Marshal(g) //nolint:gosec // G117: the grant is kept in the store of secrets.
}

// source returns the token source of the grant g of the sign-in o, which keeps a token it renewed by o's Grants in
// ctx, renewed through the HTTP client of refresh. A grant without a refresh token gives its token as it is, as the
// SDK's own source does, so that the server's 401 asks for a sign-in.
func source(ctx, refresh context.Context, o *connectors.OAuth, g grant) oauth2.TokenSource {
	if g.Token.RefreshToken == "" {
		return oauth2.StaticTokenSource(g.Token)
	}
	return &keeping{ctx: ctx, refresh: refresh, oauth: o, token: g.Token}
}

// keeping is a token source that gives its token while it is valid; then, by a renewal of the server's Grants, it
// takes the token of the grant kept last, or renews that one and keeps it, so that of two sessions only the first
// renews. A renewal that fails is Duq's own error, but when the token endpoint failed it. Its mu guards its token.
type keeping struct {
	ctx, refresh context.Context //nolint:containedctx // oauth2.TokenSource.Token takes no context: the grant is kept on the session's.
	oauth        *connectors.OAuth
	mu           sync.Mutex
	token        *oauth2.Token
}

func (k *keeping) Token() (*oauth2.Token, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.token.Valid() {
		return k.token, nil
	}
	var theirs error
	err := k.oauth.Grants.Renew(k.ctx, func(kept json.RawMessage) (json.RawMessage, error) {
		g, err := keptGrant(kept)
		if err != nil {
			return nil, err
		}
		if k.token = g.Token; k.token.Valid() {
			return kept, nil
		}
		cfg := &oauth2.Config{
			ClientID: g.ClientID, ClientSecret: g.ClientSecret,
			Endpoint: oauth2.Endpoint{TokenURL: g.TokenURL, AuthStyle: g.AuthStyle},
		}
		token, err := cfg.TokenSource(k.refresh, g.Token).Token()
		if err != nil {
			theirs = err
			return nil, err
		}
		g.Token, k.token = token, token
		return g.raw()
	})
	switch {
	case err == nil:
		return k.token, nil
	case theirs == nil:
		return nil, own{err}
	}
	return nil, asked{err}
}
