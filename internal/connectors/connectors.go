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

// Store keeps the connectors.
type Store interface {
	// Add keeps the connector, not connected and with no sign-in under way, unless one of its name is kept, which
	// stays as it is.
	Add(ctx context.Context, c Connector) error
	// Get returns the connector name, or ErrNotFound.
	Get(ctx context.Context, name string) (Connector, error)
	// List returns every connector, by name.
	List(ctx context.Context) ([]Connector, error)
	// Remove deletes the connector name with its tools; ErrNotFound when there is none.
	Remove(ctx context.Context, name string) error
	// SetSignIn keeps link as the link of the sign-in under way to the connector name, unless the connector holds
	// one, which stays; or, link empty, that there is none. It returns the link the connector then holds; ErrNotFound
	// when the connector is not kept.
	SetSignIn(ctx context.Context, name, link string) (held string, err error)
}

// ToolStore keeps the tools of the connectors.
type ToolStore interface {
	// ReplaceTools gives replace the kept tools of the connector name, keeps the tools it returns in their place as
	// they are, marks the connector connected and ends its sign-in, at once: no other change of the connector's tools
	// lands between the read and the write; ErrNotFound when there is none.
	ReplaceTools(ctx context.Context, name string, replace func(present []Tool) []Tool) error
	// Tools returns the tools of the connector name, by position; ErrNotFound when there is none.
	Tools(ctx context.Context, name string) ([]Tool, error)
	// SetState sets the state of the kept tools of the connector name that tools names; a name that is not kept
	// changes nothing. ErrNotFound when the connector is not kept.
	SetState(ctx context.Context, name string, tools []string, s State) error
}
