// Package connectors holds the MCP servers the owner connected to Duq: the port of their store, the actions that
// manage them, the sign-ins to them, and the provider of their tools.
package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
)

// ErrExists is the error of a connector whose name is taken.
var ErrExists = errors.New("the connector exists")

// ErrNotFound is the error of a connector, or a tool of it, the store does not hold.
var ErrNotFound = errors.New("no such connector")

// Header is a header a server declares.
type Header struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Value is the declared value: a constant sent as it is, a template with one {variable} placeholder for the
	// owner's key, or empty when the owner's key is the whole value.
	Value    string `json:"value"`
	Required bool   `json:"required"`
}

// Connector is a connected MCP server.
type Connector struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	URL   string `json:"url"`
	// Transport is "streamable-http" or "sse".
	Transport string   `json:"transport"`
	Headers   []Header `json:"headers"`
	// Connected reports whether the server's tools were read.
	Connected bool `json:"connected"`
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

// Tool is the kept definition of a tool of a server and its state.
type Tool struct {
	// Position is the tool's place in the server's order.
	Position    int
	Name        string
	Description string
	InputSchema json.RawMessage
	State       State
}

// Unchanged reports whether t has the name, description and schema of o.
func (t Tool) Unchanged(o Tool) bool {
	return t.Name == o.Name && t.Description == o.Description && bytes.Equal(t.InputSchema, o.InputSchema)
}

// Store keeps the connectors and their tools.
type Store interface { //nolint:interfacebloat // D-1 names the seven actions of the store of connectors.
	// Add keeps the connector, not connected; ErrExists when its name is taken.
	Add(ctx context.Context, c Connector) error
	// Get returns the connector name, or ErrNotFound.
	Get(ctx context.Context, name string) (Connector, error)
	// List returns every connector, by name.
	List(ctx context.Context) ([]Connector, error)
	// Remove deletes the connector name with its tools; ErrNotFound when there is none.
	Remove(ctx context.Context, name string) error
	// SetTools replaces the tools of the connector name and marks it connected, in one transaction that keeps the
	// present state of every tool unchanged; ErrNotFound when there is none.
	SetTools(ctx context.Context, name string, tools []Tool) error
	// Tools returns the tools of the connector name, by position; ErrNotFound when there is none.
	Tools(ctx context.Context, name string) ([]Tool, error)
	// SetState sets the state of the tools of the connector name that tools names, in one statement.
	SetState(ctx context.Context, name string, tools []string, s State) error
}
