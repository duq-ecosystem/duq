package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// Servers is what Duq asks of the MCP servers the owner connected. Each method returns ErrUnauthorized for a server
// that answered 401, an error that wraps ErrTooLarge for a response past the client's bound, and an error whose chain
// holds the error the server's Grants returned.
type Servers interface {
	// Tools returns the tools the server lists, every page.
	Tools(ctx context.Context, s Server) ([]Definition, error)
	// Call calls the tool of the server with the arguments.
	Call(ctx context.Context, s Server, tool string, arguments json.RawMessage) (tools.Result, error)
	// SignIn signs in to the server, whose OAuth has no grant, by fetch, keeps the grant by its OAuth's Keep, and
	// returns the tools the server lists. The session is bounded by ctx alone. Over a transport Duq does not sign in
	// over, it returns ErrNoSignIn before any request.
	SignIn(ctx context.Context, s Server, fetch Fetch) ([]Definition, error)
}

// Registry is where a server is found by its name.
type Registry interface {
	// Search returns the active servers of the registry whose name has the words.
	Search(ctx context.Context, words string) ([]Entry, error)
	// Get returns the latest version of the server name, or an error when it is not active.
	Get(ctx context.Context, name string) (Entry, error)
}

// Return is where the owner's browser returns after a sign-in, and where Duq takes what the authorization server sent.
type Return interface {
	// Await holds a wait for the sign-in of the state where the browser returns, calls ready once the wait is held,
	// and returns what the authorization server sent: the Authorization, or a RefusalError. An error of ready ends
	// the wait and is returned as it is. Its own failures carry ErrReturn; the end of ctx returns ctx's error.
	Await(ctx context.Context, state string, ready func() error) (Authorization, error)
}

// ErrReturn is the error of the return of a sign-in that failed: Duq's own part, not the server's.
var ErrReturn = errors.New("the return of the sign-in failed")

// ErrUnauthorized is the error of a server that answered with the status 401.
var ErrUnauthorized = errors.New("the server asks for a sign-in")

// ErrNoSignIn is the error of a server sent a sign-in over a transport Duq does not sign in over.
var ErrNoSignIn = errors.New("the transport of the server is not one Duq signs in over")

// ErrTooLarge is the error of a server that answered with a response longer than the client's bound.
var ErrTooLarge = errors.New("the answer is longer than Duq reads")

// RefusalError is the error an authorization server ended a sign-in with: its code and its description, as it sent
// them.
type RefusalError struct {
	Code, Description string
}

// Error quotes the code and the description, so that a line break or a bracket of the service's text stays inside
// the quotes.
func (r RefusalError) Error() string {
	text := fmt.Sprintf("the authorization server refused with the error %q", r.Code)
	if r.Description != "" {
		text += fmt.Sprintf(" and the description %q", r.Description)
	}
	return text
}

// Server is where an MCP server is and what it is sent.
type Server struct {
	URL string
	// Transport is StreamableHTTP or SSE.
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
	// Renew gives renew the grant kept last and keeps what it returns, one renewal at a time; it returns the error of
	// renew and keeps nothing then. An error of the store stays in the chain of the error either method returns.
	Renew(ctx context.Context, renew func(kept json.RawMessage) (json.RawMessage, error)) error
}

// Authorization is what the authorization server sent to the redirect address.
type Authorization struct {
	Code  string
	State string
	Iss   string
}

// Fetch gives the owner the authorization link, whose state is state, and returns what the authorization server then
// sent to the redirect address.
type Fetch func(ctx context.Context, link, state string) (Authorization, error)

// Header is a header a server declares.
type Header struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Value is the declared value: a constant sent as it is, a template with one {variable} placeholder for the
	// owner's key, or empty when the owner's key is the whole value.
	Value    string `json:"value"`
	Required bool   `json:"required"`
}

// Entry is an active server of the registry.
type Entry struct {
	// Name is the server's name in the registry, such as io.github.user/weather.
	Name        string
	Title       string
	Description string
	Remotes     []Remote
}

// Remote is an address a server of the registry is reached at, as the registry gives it.
type Remote struct {
	// Transport is the remote's type, such as StreamableHTTP or SSE.
	Transport string
	URL       string
	Headers   []Header
}
