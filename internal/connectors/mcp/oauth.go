package mcp

import (
	"context"
	"net/http"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

// ClientMetadata is the client Duq is known as to an authorization server: the Client ID Metadata Document served at
// ClientID, and the metadata of a dynamic registration.
type ClientMetadata struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// Grant is a kept sign-in: the client the authorization server knows Duq as, its token endpoint, and the token.
type Grant struct {
	ClientID     string           `json:"client_id"`
	ClientSecret string           `json:"client_secret"`
	TokenURL     string           `json:"token_url"`
	AuthStyle    oauth2.AuthStyle `json:"auth_style"`
	Token        *oauth2.Token    `json:"token"`
}

// OAuth is the sign-in of the sessions of a server: the client Duq is known as, the kept grant or nil, Keep, which
// keeps a grant the authorization server gave or renewed, Kept, which reads the kept grant again, and Renewals, held
// while a token of the server is renewed.
type OAuth struct {
	Client   ClientMetadata
	Grant    *Grant
	Keep     func(context.Context, Grant) error
	Kept     func(context.Context) (Grant, error)
	Renewals *sync.Mutex
}

// Authorization is what the authorization server sent to the redirect address.
type Authorization struct {
	Code  string
	State string
	Iss   string
}

// Fetch gives the owner the authorization link and returns what the authorization server then sent to the redirect
// address.
type Fetch func(ctx context.Context, link string) (Authorization, error)

// SignIn signs in to the server, whose OAuth has no grant, by fetch, keeps the grant by its OAuth's Keep, and returns
// the tools the server lists. The session is bounded by ctx alone.
func (c *Client) SignIn(ctx context.Context, s Server, fetch Fetch) ([]Definition, error) {
	var out []Definition
	if _, err := c.open(ctx, s, fetch, list(&out)); err != nil {
		return nil, err
	}
	return out, nil
}

// refuse is the fetch of a session that does not sign in: it refuses at once.
func refuse(context.Context, string) (Authorization, error) {
	return Authorization{}, ErrUnauthorized
}

// handler returns the SDK's handler of the sign-in o of a session in ctx: it starts from the kept grant, signs in
// by fetch, and keeps a grant it is given or renews.
func (c *Client) handler(ctx context.Context, o *OAuth, fetch Fetch) (*auth.AuthorizationCodeHandler, error) {
	authClient := &http.Client{Transport: c.transport}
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
			a, err := fetch(ctx, args.URL)
			if err != nil {
				return nil, err
			}
			return &auth.AuthorizationResult{Code: a.Code, State: a.State, Iss: a.Iss}, nil
		},
		NewTokenSource: func(refresh context.Context, cfg *oauth2.Config, token *oauth2.Token) (oauth2.TokenSource, error) {
			g := Grant{
				ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, TokenURL: cfg.Endpoint.TokenURL,
				AuthStyle: cfg.Endpoint.AuthStyle, Token: token,
			}
			if err := o.Keep(ctx, g); err != nil {
				return nil, err
			}
			return o.source(refresh, ctx, g), nil
		},
	}
	if o.Grant != nil {
		config.InitialTokenSource = o.source(context.WithValue(ctx, oauth2.HTTPClient, authClient), ctx, *o.Grant)
	}
	return auth.NewAuthorizationCodeHandler(config)
}

// source returns the token source of the grant g, renewed through the HTTP client of refresh, which keeps a token it
// renewed by o.Keep in ctx. A grant without a refresh token gives its token as it is, as the SDK's own source does,
// so that the server's 401 asks for a sign-in.
func (o *OAuth) source(refresh, ctx context.Context, g Grant) oauth2.TokenSource {
	if g.Token.RefreshToken == "" {
		return oauth2.StaticTokenSource(g.Token)
	}
	return &keeping{ctx: ctx, refresh: refresh, oauth: o, token: g.Token}
}

// keeping is a token source that gives its token while it is valid; then, under the server's Renewals, it takes the
// token of the grant kept last, or renews that one and keeps it, so that of two sessions only the first renews.
type keeping struct {
	ctx, refresh context.Context //nolint:containedctx // oauth2.TokenSource.Token takes no context: the grant is kept on the session's.
	oauth        *OAuth
	token        *oauth2.Token
}

func (k *keeping) Token() (*oauth2.Token, error) {
	k.oauth.Renewals.Lock()
	defer k.oauth.Renewals.Unlock()
	if k.token.Valid() {
		return k.token, nil
	}
	g, err := k.oauth.Kept(k.ctx)
	if err != nil {
		return nil, err
	}
	if k.token = g.Token; k.token.Valid() {
		return k.token, nil
	}
	cfg := &oauth2.Config{
		ClientID: g.ClientID, ClientSecret: g.ClientSecret,
		Endpoint: oauth2.Endpoint{TokenURL: g.TokenURL, AuthStyle: g.AuthStyle},
	}
	if g.Token, err = cfg.TokenSource(k.refresh, g.Token).Token(); err != nil {
		return nil, err
	}
	k.token = g.Token
	return k.token, k.oauth.Keep(k.ctx, g)
}
