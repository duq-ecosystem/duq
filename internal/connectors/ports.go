package connectors

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// Servers is what Duq asks of the MCP servers the owner connected.
type Servers interface {
	// Tools returns the tools the server lists, every page.
	Tools(ctx context.Context, s Server) ([]Definition, error)
	// Call calls the tool of the server with the arguments.
	Call(ctx context.Context, s Server, tool string, arguments json.RawMessage) (tools.Result, error)
	// SignIn signs in to the server, whose OAuth has no grant, by fetch, keeps the grant by its OAuth's Keep, and
	// returns the tools the server lists. The session is bounded by ctx alone.
	SignIn(ctx context.Context, s Server, fetch Fetch) ([]Definition, error)
}

// Registry is where a server is found by its name.
type Registry interface {
	// Search returns the servers of the registry whose name has the words.
	Search(ctx context.Context, words string) ([]Entry, error)
	// Get returns the latest version of the server name.
	Get(ctx context.Context, name string) (Entry, error)
}

// ErrUnauthorized is the error of a server that answered with the status 401.
var ErrUnauthorized = errors.New("the server asks for a sign-in")

// ErrTooLarge is the error of a server that answered with a response longer than the client's bound; the error of the
// call names the bound after it.
var ErrTooLarge = errors.New("answered with more than")

// Server is where an MCP server is and what it is sent.
type Server struct {
	URL string
	// Transport is "streamable-http" or "sse".
	Transport string
	Headers   map[string]string
	// OAuth is how the sessions sign in to the server, or nil for a server Duq has not signed in to.
	OAuth *OAuth
}

// Definition is a tool as a server lists it.
type Definition struct {
	Name        string
	Description string
	InputSchema json.RawMessage
}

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

// OAuth is the sign-in of the sessions of a server: the client Duq is known as, the kept grant, a JSON object the
// client of the servers gives and takes back, or empty, and the grants of the server.
type OAuth struct {
	Client ClientMetadata
	Grant  json.RawMessage
	Grants Grants
}

// Grants keeps the grant of a server.
type Grants interface {
	// Keep keeps the grant the authorization server gave.
	Keep(ctx context.Context, grant json.RawMessage) error
	// Renew gives renew the grant kept last and keeps what it returns when it differs, one renewal of the server at a
	// time.
	Renew(ctx context.Context, renew func(kept json.RawMessage) (json.RawMessage, error)) error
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

// Header is a header a server declares.
type Header struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Value is the declared value: a constant sent as it is, a template with one {variable} placeholder for the
	// owner's key, or empty when the owner's key is the whole value.
	Value    string `json:"value"`
	Required bool   `json:"required"`
}

// Entry is a server of the registry that Duq can connect: active, with a remote address.
type Entry struct {
	// Name is the server's name in the registry, such as io.github.user/weather.
	Name        string
	Title       string
	Description string
	// URL and Transport are of the server's first remote of the type streamable-http or sse.
	URL       string
	Transport string
	Headers   []Header
}
