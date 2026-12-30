package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// Servers is what Duq asks of the MCP servers the owner connected. Each method returns one of three: its result; a
// Failure, what the server did instead of what it was asked; or an error, which is Duq's own failure and nothing else,
// and holds in its chain the error the server's Grants returned. Which of the three it is the client of the servers
// decides where it sees it. So does each method of a Session.
type Servers interface {
	// Open opens a session with the server, which the caller keeps and ends by the session's Close.
	Open(ctx context.Context, s Server) (Session, Failure, error)
	// SignIn signs in to the server, whose OAuth has no grant, by fetch, keeps the grant by its OAuth's Keep, and
	// returns the tools the server lists. The session is bounded by ctx alone. A RefusalError, of fetch or of the token
	// endpoint, is the cause of its failure, and so is ErrNoSignIn of a server that offers no sign-in; another error of
	// fetch is the error.
	SignIn(ctx context.Context, s Server, fetch Fetch) ([]Definition, Failure, error)
}

// Session is an open session with a server: every request to the server after its opening is made in it, and what
// the server keeps between two requests it keeps for it. Its methods are called from any goroutine.
type Session interface {
	// Tools returns the tools the server lists, every page.
	Tools(ctx context.Context) ([]Definition, Failure, error)
	// Call calls the tool of the server with the arguments.
	Call(ctx context.Context, tool string, arguments json.RawMessage) (tools.Result, Failure, error)
	// Changed returns a channel closed once the server next says that its list of tools changed: a list read after
	// the channel was taken is the server's list until then. It returns nil for a server whose changes cannot be heard.
	Changed() <-chan struct{}
	// Ended returns a channel closed once the session ended otherwise than by its Close: the server ended it or
	// refused Duq in it. No request is answered in an ended session; its holder closes it and opens another.
	Ended() <-chan struct{}
	// Close ends the session.
	Close()
}

// Resources is an optional capability of a Session whose server exposes MCP resources and subscriptions.
type Resources interface {
	// Resources returns the resources the server lists, every page.
	Resources(ctx context.Context) ([]Resource, Failure, error)
	// ReadResource reads the text content of a resource by URI.
	ReadResource(ctx context.Context, uri string) (ResourceContent, Failure, error)
	// Subscribe subscribes to updates of uri; returns whether the server supports resource subscriptions.
	Subscribe(ctx context.Context, uri string) (Failure, error)
	// Unsubscribe cancels a subscription to uri.
	Unsubscribe(ctx context.Context, uri string) (Failure, error)
	// Updated returns a channel receiving resource URIs on notifications/resources/updated, or nil if unsupported.
	Updated() <-chan string
}

// ResourcesChanged is an optional capability of a Session whose server tells when its list of resources changed.
type ResourcesChanged interface {
	// ResourcesChanged returns a channel closed once the server next says that its list of resources changed: a list
	// read after the channel was taken is the server's list until then. It returns nil for a server whose changes
	// cannot be heard.
	ResourcesChanged() <-chan struct{}
}

// Introduced is an optional capability of a Session whose server says who it is.
type Introduced interface {
	// Introduction returns the name the server gives itself, and its title, which is the name when it gives none.
	Introduction() (name, title string)
}

// Transported is an optional capability of a Session that reports the transport protocol it connected over.
type Transported interface {
	// Transport returns the transport the session speaks, such as A2A.
	Transport() string
}

// Instructed is an optional capability of a Session whose server gives usage or workflow instructions.
type Instructed interface {
	// Instructions returns the usage or workflow instructions the server gave, or empty.
	Instructions() string
}

// Resource is a resource as an MCP server lists it.
type Resource struct {
	URI         string
	Name        string
	Description string
	MIMEType    string
}

// ResourceContent is the text content read from a resource.
type ResourceContent struct {
	URI      string
	MIMEType string
	Text     string
}

// Packages runs the servers published as packages, apart from Duq.
type Packages interface {
	// Run starts the program of the package with the variables and returns its standard input and output. ctx bounds
	// the start alone: the program runs until Close. A read past the end of a program that ended by itself is a
	// PackageEndedError.
	Run(ctx context.Context, p Package, variables map[string]string) (io.ReadWriteCloser, error)
}

// PackageEndedError is the error of a package whose program ended by itself, with its last words on its standard
// error: the cause of the failure of its server.
type PackageEndedError struct{ Output string }

func (e PackageEndedError) Error() string { return "the package ended: " + e.Output }

// Failure is what a server did instead of what it was asked, by its cause in words; the zero Failure is none.
type Failure struct {
	// Refused reports that the server refused Duq's key or sign-in: it answered with the status 401. It is the one
	// failure a connector is signed in to again or removed for; any other is an answer Duq cannot go on with, or none.
	Refused bool
	Cause   error
}

// Occurred reports whether f is a failure, which has a cause, and not none.
func (f Failure) Occurred() bool {
	return f.Cause != nil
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
	// and returns what the authorization server sent: the Authorization, or a RefusalError. Its own failures carry
	// ErrReturn; the end of ctx returns ctx's error.
	Await(ctx context.Context, state string, ready func()) (Authorization, error)
}

// ErrReturn is the error of the return of a sign-in that failed: Duq's own part, not the server's.
var ErrReturn = errors.New("the return of the sign-in failed")

// ErrNoSignIn is the cause of the failure of a sign-in to a server that offers none: its authorization server does not
// register Duq, or its transport, SSE, is one Duq does not sign in over. What such a server asks for is a key.
var ErrNoSignIn = errors.New("the server offers no sign-in")

// TooLargeError is the error of an answer from outside longer than the Limit bytes Duq reads of it: the cause of the
// failure of a server that answered so, and in the error of a registry and of a return that did.
type TooLargeError struct{ Limit int64 }

func (e TooLargeError) Error() string {
	return fmt.Sprintf("the answer is longer than the %d bytes Duq reads", e.Limit)
}

// Bounded returns the body of an answer from outside, read up to limit bytes: a read past them, and every read after
// it, is a TooLargeError of the limit. Every client of the connectors reads a body through it.
func Bounded(body io.ReadCloser, limit int64) io.ReadCloser {
	return &bounded{Closer: body, read: io.LimitedReader{R: body, N: limit + 1}, limit: limit}
}

// bounded reads a body through an io.LimitedReader of one byte more than its limit: the body is past the limit once
// that byte was read.
type bounded struct {
	io.Closer
	read  io.LimitedReader
	limit int64
}

func (b *bounded) Read(p []byte) (int, error) {
	n, err := b.read.Read(p)
	if b.read.N <= 0 {
		return n, TooLargeError{Limit: b.limit}
	}
	return n, err
}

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
	// Transport is StreamableHTTP or SSE, or Stdio for a server of a package.
	Transport string
	// Headers are the values of the headers, or of the variables of the package, by their names.
	Headers map[string]string
	// Package is what is run to reach the server, or nil for a server with an address.
	Package *Package
	// OAuth is how the sessions sign in to the server, or nil for a server Duq has not signed in to.
	OAuth *OAuth
}

// Definition is a tool as a server lists it.
type Definition struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	ReadOnly    bool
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

// OAuth is the sign-in of the sessions of a server: the client Duq is known as, any pre-registered OAuth provider
// declared by the connector, the kept grant, a JSON object the client of the servers gives and takes back, or empty,
// and the grants of the server.
type OAuth struct {
	Client   ClientMetadata
	Provider *OAuthProvider
	Grant    json.RawMessage
	Grants   Grants
}

// Grants keeps the grant of a server.
type Grants interface {
	// Keep keeps the grant the authorization server gave.
	Keep(ctx context.Context, grant json.RawMessage) error
	// Renew gives renew the grant kept last and keeps what it returns, one renewal at a time; it returns the error of
	// renew and keeps nothing then, and ErrSignedOut, without calling renew, when no grant is kept. An error of the
	// store stays in the chain of the error either method returns.
	Renew(ctx context.Context, renew func(kept json.RawMessage) (json.RawMessage, error)) error
}

// ErrSignedOut is the error of a renewal that found no grant: the sign-in was removed since the session was given it.
var ErrSignedOut = errors.New("its sign-in was removed")

// Authorization is what the authorization server sent to the redirect address.
type Authorization struct {
	Code  string
	State string
	Iss   string
}

// Fetch gives the owner the authorization link, whose state is state, and returns what the authorization server then
// sent to the redirect address.
type Fetch func(ctx context.Context, link, state string) (Authorization, error)

// Header is a header a server declares, or a variable its package declares.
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
	Packages    []Published
}

// Published is a package a server of the registry is published as, as the registry gives it.
type Published struct {
	// Type is the registry of the package, such as NPM or PyPI, and Transport how its program speaks MCP, such as Stdio.
	Type       string
	Identifier string
	Version    string
	Transport  string
	Arguments  []Argument
	Variables  []Header
}

// Argument is an argument the program of a package is given: Name and then Value, for a named one, or Value alone.
type Argument struct {
	Name string
	// Value is the declared value, or empty when none is declared.
	Value    string
	Required bool
	// Boolean reports that the argument is declared as one that is true or false.
	Boolean bool
}

// Remote is an address a server of the registry is reached at, as the registry gives it.
type Remote struct {
	// Transport is the remote's type, such as StreamableHTTP or SSE.
	Transport string
	URL       string
	Headers   []Header
}
