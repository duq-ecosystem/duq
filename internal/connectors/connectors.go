// Package connectors holds the ports of the MCP servers the owner connected to Duq: their store, the servers and the
// registry, the values they carry and their errors.
package connectors

import (
	"context"
	"encoding/json"
	"errors"
)

// ErrNotFound is the error of a connector the store does not hold.
var ErrNotFound = errors.New("no such connector")

// The transports of an MCP server.
const (
	// StreamableHTTP is the streamable HTTP transport of MCP.
	StreamableHTTP = "streamable-http"
	// SSE is the SSE transport of the 2024-11-05 version of MCP.
	SSE = "sse"
)

// Connector is a connected MCP server.
type Connector struct {
	// ID is the identity the store gave the connector when it kept it, and gives to no other, one kept later under
	// the same name included; empty for a connector that is not kept. A fact of the store alone, never read from JSON.
	ID    string `json:"-"`
	Name  string `json:"name"`
	Title string `json:"title"`
	URL   string `json:"url"`
	// Transport is StreamableHTTP or SSE.
	Transport string   `json:"transport"`
	Headers   []Header `json:"headers"`
	// Connected reports whether the server's tools were read, and SignIn is the link of the sign-in to the server whose
	// outcome is not kept yet, or empty: facts of the store alone, never read from JSON.
	Connected bool   `json:"-"`
	SignIn    string `json:"-"`
}

// State is how a tool of a server runs.
type State string

const (
	// Asks is the state of a tool whose call waits for the owner's confirmation.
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

// Tool is the kept definition of a tool of a server and its state.
type Tool struct {
	// Position is the tool's place in the server's order.
	Position    int
	Name        string
	Description string
	InputSchema json.RawMessage
	State       State
}

// Listed is a connector with its tools, by position, as the store holds them at one moment.
type Listed struct {
	Connector Connector
	Tools     []Tool
}

// Store keeps the connectors. A method that takes a connector acts on the one of that identity: a connector kept
// under its name since is another, which the method leaves as it is.
type Store interface {
	// Add keeps the connector, not connected and with no sign-in under way, and gives it its identity, unless one of
	// its name is kept, which stays as it is. It returns the connector that is then kept under the name.
	Add(ctx context.Context, c Connector) (Connector, error)
	// Get returns the connector name, or ErrNotFound.
	Get(ctx context.Context, name string) (Connector, error)
	// List returns every connector, by name, each with its tools, as one read.
	List(ctx context.Context) ([]Listed, error)
	// Remove deletes the connector c with its tools; it is no error when c is not kept.
	Remove(ctx context.Context, c Connector) error
	// SetSignIn keeps link as the link of the sign-in under way to the connector c, unless the connector holds
	// one, which stays; or, link empty, that there is none. It returns the link the connector then holds; ErrNotFound
	// when c is not kept.
	SetSignIn(ctx context.Context, c Connector, link string) (held string, err error)
}

// ToolStore keeps the tools of the connectors. Each method acts on the connector of the identity of c, and returns
// ErrNotFound when it is not kept, whatever is kept under its name.
type ToolStore interface {
	// ReplaceTools gives replace the kept tools of the connector c, keeps the tools it returns in their place as
	// they are, marks the connector connected and ends its sign-in, at once: no other change of the connector's tools
	// lands between the read and the write.
	ReplaceTools(ctx context.Context, c Connector, replace func(present []Tool) []Tool) error
	// Tools returns the tools of the connector c, by position.
	Tools(ctx context.Context, c Connector) ([]Tool, error)
	// SetState sets the state of the kept tools of the connector c that tools names; a name that is not kept
	// changes nothing.
	SetState(ctx context.Context, c Connector, tools []string, s State) error
}
