// Package connectors holds the MCP servers the owner connected to Duq: the port of their store, the actions that
// manage them, the sign-ins to them, and the provider of their tools.
package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// ErrExists is the error of a connector whose name is taken.
var ErrExists = errors.New("the connector exists")

// ErrNotFound is the error of a connector, or a tool of it, the store does not hold.
var ErrNotFound = errors.New("no such connector")

// Header is a header a server declares.
type Header struct {
	Name        string
	Description string
	// Value is the declared value: a constant sent as it is, a template with one {variable} placeholder for the
	// owner's key, or empty when the owner's key is the whole value.
	Value    string
	Required bool
}

// Connector is a connected MCP server.
type Connector struct {
	Name  string
	Title string
	URL   string
	// Transport is mcp.StreamableHTTP or mcp.SSE.
	Transport string
	Headers   []Header
	// Connected reports whether the server's tools were read.
	Connected bool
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
	// SetTools replaces the tools of the connector name and marks it connected, in one transaction: a tool whose name,
	// description and schema a present tool has keeps that tool's state, a changed tool that is off stays off, a
	// new or other changed one takes its given state, and a present tool that is off and not among tools stays, after
	// them; ErrNotFound when there is no connector.
	SetTools(ctx context.Context, name string, tools []Tool) error
	// Tools returns the tools of the connector name, by position; ErrNotFound when there is none.
	Tools(ctx context.Context, name string) ([]Tool, error)
	// SetState sets the state of the tools of the connector named, by their names, in one statement; ErrNotFound when
	// it sets none.
	SetState(ctx context.Context, connector string, tools []string, s State) error
}

// Keepable reports whether a Store can keep every one of the texts: each is valid UTF-8 without a NUL character.
func Keepable(texts ...string) bool {
	return !slices.ContainsFunc(texts, func(s string) bool { return !utf8.ValidString(s) || strings.ContainsRune(s, 0) })
}
