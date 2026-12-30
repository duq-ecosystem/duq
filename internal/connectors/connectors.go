// Package connectors holds the ports of the MCP servers the owner connected to Duq: their store, the servers and the
// registry, the values they carry and their errors.
package connectors

import (
	"context"
	"errors"
	"maps"
	"slices"
)

// ErrNotFound is the error of a connector the store does not hold.
var ErrNotFound = errors.New("no such connector")

// The transports of a connected server.
const (
	// StreamableHTTP is the streamable HTTP transport of MCP.
	StreamableHTTP = "streamable-http"
	// SSE is the SSE transport of the 2024-11-05 version of MCP.
	SSE = "sse"
	// Stdio is the transport of a server published as a package: the standard input and output of its program.
	Stdio = "stdio"
	// A2A is the Agent2Agent protocol transport for a system with its own agents.
	A2A = "a2a"
)

// The types of a package Duq runs.
const (
	// PyPI is the type of a package of the Python Package Index.
	PyPI = "pypi"
	// NPM is the type of a package of the npm registry.
	NPM = "npm"
)

// Package is what a server without an address is published as, which Duq runs to reach it.
type Package struct {
	// Type is PyPI or NPM.
	Type       string   `json:"type"`
	Identifier string   `json:"identifier"`
	Version    string   `json:"version"`
	Arguments  []string `json:"arguments"`
}

// OAuthProvider is the pre-registered OAuth 2.0 client and token relay declared by a curated connector.
type OAuthProvider struct {
	Issuer   string            `json:"issuer"`
	ClientID string            `json:"client_id"`
	TokenURL string            `json:"token_url,omitempty"`
	Scopes   []string          `json:"scopes,omitempty"`
	Params   map[string]string `json:"params,omitempty"`
}

// Clone returns a copy of p that shares no slice or map with p, or nil when p is nil.
func (p *OAuthProvider) Clone() *OAuthProvider {
	if p == nil {
		return nil
	}
	out := *p
	out.Scopes = slices.Clone(p.Scopes)
	out.Params = maps.Clone(p.Params)
	return &out
}

// Connector is a connected MCP server.
type Connector struct {
	// ID is the identity the store gave the connector when it kept it, and gives to no other, one kept later under
	// the same name included; empty for a connector that is not kept. A fact of the store alone, never read from JSON.
	ID          string `json:"-"`
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	// URL is the server's address, or empty for a server published as a package and for one of the catalogue whose
	// address the owner has not given yet.
	URL string `json:"url"`
	// Transport is StreamableHTTP or SSE, Stdio for a server published as a package, or empty without an address.
	Transport string `json:"transport"`
	// Headers are what the server is sent: its headers, or the variables of its package.
	Headers []Header `json:"headers"`
	// Package is what the server is published as, or nil for a server with an address.
	Package *Package `json:"package,omitempty"`
	// OAuth is the pre-registered OAuth provider declared by a curated connector, or nil.
	OAuth *OAuthProvider `json:"oauth,omitempty"`
	// Connected reports whether the connection was finished, and SignIn is the link of the sign-in to the server whose
	// outcome is not kept yet, or empty: facts of the store alone, never read from JSON.
	Connected bool   `json:"-"`
	SignIn    string `json:"-"`
}

// State is how a tool of a server runs.
type State string

const (
	// Asks is the state of a tool whose call waits for the owner's confirmation, and of one the owner decided nothing
	// about.
	Asks State = "asks"
	// Free is the state of a tool that runs at once.
	Free State = "free"
	// Off is the state of a tool that is not given to the model.
	Off State = "off"
)

// States returns the states of a tool, in their order.
func States() []State {
	return []State{Asks, Free, Off}
}

// Listed is a connector with the owner's decisions about its tools, the state by the tool's name, as the store holds
// them at one moment. A tool the owner decided nothing about is in none.
type Listed struct {
	Connector Connector
	States    map[string]State
}

// Store keeps the connectors and the owner's decisions about their tools, and nothing a server says of a tool. A
// method that takes a connector acts on the one of that identity: a connector kept under its name since is another,
// which the method leaves as it is.
type Store interface {
	// Add keeps the connector, not connected and with no sign-in under way, and gives it its identity, unless one of
	// its name is kept, which stays as it is. It returns the connector that is then kept under the name.
	Add(ctx context.Context, c Connector) (Connector, error)
	// Get returns the connector name, or ErrNotFound.
	Get(ctx context.Context, name string) (Connector, error)
	// List returns every connector, by name, each with its decisions, as one read.
	List(ctx context.Context) ([]Listed, error)
	// Remove deletes the connector c with its decisions and with the secrets the store of secrets keeps for its
	// identity, as one change; it is no error when c is not kept.
	Remove(ctx context.Context, c Connector) error
	// SetSignIn keeps link as the link of the sign-in under way to the connector c, unless the connector holds
	// one, which stays; or, link empty, that there is none. It returns the link the connector then holds; ErrNotFound
	// when c is not kept.
	SetSignIn(ctx context.Context, c Connector, link string) (held string, err error)
}

// Decisions keeps what was decided of a kept connector: its address, when the owner gives it, that its connection is
// finished, and how its tools run. Its
// methods act on the connector of the identity given, as the methods of Store do.
type Decisions interface {
	// SetAddress keeps address, reached over transport, as the address of the connector c, which has none until the
	// owner gives its connection link; ErrNotFound when c is not kept.
	SetAddress(ctx context.Context, c Connector, address, transport string) error
	// SetName keeps name and title as those of the connector c, whose server was asked who it is; ErrNotFound when c is
	// not kept, and another error when another connector has the name.
	SetName(ctx context.Context, c Connector, name, title string) error
	// SetConnected marks the connector c connected and ends its sign-in; ErrNotFound when c is not kept.
	SetConnected(ctx context.Context, c Connector) error
	// SetState keeps s as the owner's decision about every tool of the connector c that tools names, whatever was
	// kept for it; ErrNotFound when c is not kept.
	SetState(ctx context.Context, c Connector, tools []string, s State) error
}

// Offer is a server returned by a search of the shipped list and the registry.
type Offer struct {
	Name        string
	Title       string
	Description string
	Package     string
	NeedsKey    bool
	Checked     bool
}

// LeftTool is a tool a server listed that Duq does not offer, and why.
type LeftTool struct {
	Name string
	Why  string
}

// Outcome is the result of connecting, giving a key, or refreshing a connector.
type Outcome struct {
	Connector Connector
	State     string
	Asks      string
	Text      string
	Tools     []string
	Left      []LeftTool
}

// ToolStatus is a tool of a connector with the owner's decision for it.
type ToolStatus struct {
	Name  string
	State State
}

// ConnectorStatus is a kept connector with its current state, tools, and any listing error.
type ConnectorStatus struct {
	Connector        Connector
	State            string
	Asks             string
	Taken            string
	Error            string
	Tools            []ToolStatus
	Left             []LeftTool
	Accounts         []string
	DefaultAccount   string
	SupportsAccounts bool
}

// ActionRefusalError is an owner-facing refusal of an action.
type ActionRefusalError struct {
	Text string
}

func (r ActionRefusalError) Error() string { return r.Text }
