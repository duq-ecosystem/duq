// Package tools is the port of the tools the model may use (A-17).
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// EmptySchema is the input schema of a tool that names none: an object of any properties.
const EmptySchema = `{"type":"object"}`

// Tool describes one tool.
type Tool struct {
	Name        string
	Description string
	// InputSchema is a JSON Schema, as in MCP; empty, it is EmptySchema.
	InputSchema json.RawMessage
	// Consequences reports whether calling the tool requires the owner's explicit confirmation before execution.
	Consequences bool
	// Card, nil for a tool without one, returns what the owner approves for a call with the arguments: the card's
	// text and the frozen arguments the approved call runs with; or, refused not empty, why the call is refused.
	Card func(ctx context.Context, arguments json.RawMessage) (card string, frozen json.RawMessage, refused string, err error)
	// Deferred reports whether the tool is found by a search instead of being listed to the model.
	Deferred bool
	// Group is the name of what the tool belongs to, such as its connector.
	Group string
}

// Schema returns the input schema of the tool, EmptySchema when it names none.
func (t Tool) Schema() json.RawMessage {
	if len(bytes.TrimSpace(t.InputSchema)) == 0 {
		return json.RawMessage(EmptySchema)
	}
	return t.InputSchema
}

// Arguments returns the arguments of a call whose text is raw: an empty object when raw is blank, raw otherwise.
func Arguments(raw string) json.RawMessage {
	if strings.TrimSpace(raw) == "" {
		return json.RawMessage("{}")
	}
	return json.RawMessage(raw)
}

// Result is the outcome of one call of a tool.
type Result struct {
	Content string
	IsError bool
}

// Provider offers tools.
type Provider interface {
	// List returns the tools of the provider.
	List(ctx context.Context) ([]Tool, error)
	// Call runs the tool with the arguments.
	Call(ctx context.Context, name string, arguments json.RawMessage) (Result, error)
}

// UnknownTool is the result of a call of a tool the provider does not offer.
func UnknownTool(name string) Result {
	return Result{Content: fmt.Sprintf("unknown tool %q", name), IsError: true}
}
