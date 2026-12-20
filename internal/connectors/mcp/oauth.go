package mcp

import (
	"context"
	"errors"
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

// Grants keeps the grant of the sign-in to one server.
type Grants interface {
	// Update calls change with the kept grant, or nil when none is kept, and keeps the grant change returns; a nil
	// grant keeps nothing new, and an error of change is Update's. The grant is read, changed and kept under one lock
	// of the server's grant, so that one change of it runs at a time.
	Update(ctx context.Context, change func(kept *Grant) (*Grant, error)) error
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
			if err := o.Grants.Update(ctx, func(*Grant) (*Grant, error) { return &g, nil }); err != nil {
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
// renewed by o.Grants in ctx. A grant without a refresh token gives its token as it is, as the SDK's own source does,
// so that the server's 401 asks for a sign-in.
func (o *OAuth) source(refresh, ctx context.Context, g Grant) oauth2.TokenSource {
	if g.Token.RefreshToken == "" {
		return oauth2.StaticTokenSource(g.Token)
	}
	return &keeping{refresh: refresh, ctx: ctx, grant: g, grants: o.Grants}
}

// errNotKept is the error of a renewal of a grant that is no longer kept.
var errNotKept = errors.New("the sign-in is no longer kept")

// keeping is a token source that renews the token of its grant by one update of the kept grant, and keeps the grant
// with every token it renewed. It reads the kept grant first, so that a token another session renewed is taken, not
// renewed again. Its own mutex guards its grant against two calls of Token at once.
type keeping struct {
	refresh context.Context
	ctx     context.Context
	mu      sync.Mutex
	grant   Grant
	grants  Grants
}

func (k *keeping) Token() (*oauth2.Token, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.grant.Token.Valid() {
		return k.grant.Token, nil
	}
	err := k.grants.Update(k.ctx, func(kept *Grant) (*Grant, error) {
		if kept == nil {
			return nil, errNotKept
		}
		k.grant = *kept
		if k.grant.Token.Valid() {
			return nil, nil
		}
		cfg := &oauth2.Config{
			ClientID: k.grant.ClientID, ClientSecret: k.grant.ClientSecret,
			Endpoint: oauth2.Endpoint{TokenURL: k.grant.TokenURL, AuthStyle: k.grant.AuthStyle},
		}
		token, err := cfg.TokenSource(k.refresh, k.grant.Token).Token()
		if err != nil {
			return nil, err
		}
		k.grant.Token = token
		renewed := k.grant
		return &renewed, nil
	})
	if err != nil {
		return nil, err
	}
	return k.grant.Token, nil
}
