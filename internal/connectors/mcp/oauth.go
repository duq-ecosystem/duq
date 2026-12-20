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

// Grant is a kept sign-in: the address of the server it was given for, the client the authorization server knows
// Duq as, its token endpoint, and the token.
type Grant struct {
	Address      string           `json:"address"`
	ClientID     string           `json:"client_id"`
	ClientSecret string           `json:"client_secret"`
	TokenURL     string           `json:"token_url"`
	AuthStyle    oauth2.AuthStyle `json:"auth_style"`
	Token        *oauth2.Token    `json:"token"`
}

// Grants keeps the grant of the sign-in to one server.
type Grants interface {
	// Keep keeps the grant a sign-in was given.
	Keep(ctx context.Context, g Grant) error
	// Renew returns the kept grant, renewed by renew when its token is not valid, and keeps the grant renewed. One
	// renewal of the server's grant is made at a time: a call while one is in flight waits for it, within its ctx,
	// and takes its grant. renew makes a request, and Renew holds no lock across it.
	Renew(ctx context.Context, renew func(ctx context.Context, kept Grant) (Grant, error)) (Grant, error)
}

// OAuth is the sign-in of the sessions of a server: the client Duq is known as, the kept grant the sessions start
// from, or nil for a sign-in, and the grants, which keep a grant the authorization server gave or renewed.
type OAuth struct {
	Client ClientMetadata
	Grant  *Grant
	Grants Grants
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

// SignIn signs in to the server, whose OAuth has no grant, by fetch, keeps the grant by its OAuth's Grants, and
// returns the tools the server lists within the bound. The session is bounded by ctx alone.
func (c *Client) SignIn(ctx context.Context, s Server, fetch Fetch, b Bound) (Listing, error) {
	var out Listing
	if _, err := c.open(ctx, s, fetch, list(b, &out)); err != nil {
		return Listing{}, err
	}
	return out, nil
}

// refuse is the fetch of a session that does not sign in: it refuses at once.
func refuse(context.Context, string) (Authorization, error) {
	return Authorization{}, ErrUnauthorized
}

// handler returns the SDK's handler of the sign-in to the server s of a session in ctx: it starts from the kept
// grant, signs in by fetch, and keeps a grant it is given, for the server's address, or renews. Every request of the
// sign-in, a renewal included, goes through the client's transport in ctx, the session's context.
func (c *Client) handler(ctx context.Context, s Server, fetch Fetch) (*auth.AuthorizationCodeHandler, error) {
	o := s.OAuth
	authClient := &http.Client{Transport: c.transport}
	renewing := context.WithValue(ctx, oauth2.HTTPClient, authClient)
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
		// The SDK's own context of a renewal is not the session's: it is never cancelled. A renewal runs in the
		// session's.
		NewTokenSource: func(_ context.Context, cfg *oauth2.Config, token *oauth2.Token) (oauth2.TokenSource, error) {
			g := Grant{
				Address: s.URL, ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, TokenURL: cfg.Endpoint.TokenURL,
				AuthStyle: cfg.Endpoint.AuthStyle, Token: token,
			}
			if err := o.Grants.Keep(ctx, g); err != nil {
				return nil, err
			}
			return c.source(renewing, o.Grants, g), nil
		},
	}
	if o.Grant != nil {
		config.InitialTokenSource = c.source(renewing, o.Grants, *o.Grant)
	}
	return auth.NewAuthorizationCodeHandler(config)
}

// source returns the token source of the grant g, whose renewals grants makes in ctx, which carries the HTTP client
// of the sign-in. A grant without a refresh token gives its token as it is, as the SDK's own source does, so that the
// server's 401 asks for a sign-in.
func (c *Client) source(ctx context.Context, grants Grants, g Grant) oauth2.TokenSource {
	if g.Token.RefreshToken == "" {
		return oauth2.StaticTokenSource(g.Token)
	}
	return &keeping{grant: g, renew: func() (Grant, error) { return grants.Renew(ctx, c.renew) }}
}

// renew returns the grant g with its token renewed by its token endpoint, in ctx and within the client's timeout.
func (c *Client) renew(ctx context.Context, g Grant) (Grant, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	cfg := &oauth2.Config{
		ClientID: g.ClientID, ClientSecret: g.ClientSecret,
		Endpoint: oauth2.Endpoint{TokenURL: g.TokenURL, AuthStyle: g.AuthStyle},
	}
	token, err := cfg.TokenSource(ctx, g.Token).Token()
	if err != nil {
		return Grant{}, err
	}
	g.Token = token
	return g, nil
}

// keeping is a token source that gives the token of its grant while it is valid, and otherwise the grant renew
// returns: the kept grant, renewed when no other session renewed it. Its mutex guards its grant, and is never held
// across a renewal.
type keeping struct {
	renew func() (Grant, error)
	mu    sync.Mutex
	grant Grant
}

func (k *keeping) Token() (*oauth2.Token, error) {
	k.mu.Lock()
	g := k.grant
	k.mu.Unlock()
	if g.Token.Valid() {
		return g.Token, nil
	}
	renewed, err := k.renew()
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	k.grant = renewed
	k.mu.Unlock()
	return renewed.Token, nil
}
