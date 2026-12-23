// Package tools is the port of the tools the model may use (A-17).
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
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
	// Call runs the tool with the arguments. An error is a failure of the core, not of the tool.
	Call func(ctx context.Context, arguments json.RawMessage) (Result, error)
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
	// List returns the tools of the provider, each with its Call.
	List(ctx context.Context) ([]Tool, error)
	// Call runs the tool name with the arguments; a name the provider does not offer is UnknownTool.
	Call(ctx context.Context, name string, arguments json.RawMessage) (Result, error)
}

// ProviderFunc is the provider of the function that lists its tools.
type ProviderFunc func(ctx context.Context) ([]Tool, error)

// List returns the tools the function lists.
func (p ProviderFunc) List(ctx context.Context) ([]Tool, error) {
	return p(ctx)
}

// Call runs the tool name among the tools the function lists at the call, by the tool's own Call: the one place a
// name becomes a tool.
func (p ProviderFunc) Call(ctx context.Context, name string, arguments json.RawMessage) (Result, error) {
	list, err := p(ctx)
	if err != nil {
		return Result{}, err
	}
	i := slices.IndexFunc(list, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return UnknownTool(name), nil
	}
	return list[i].Call(ctx, arguments)
}

// UnknownTool is the result of a call of a tool the provider does not offer.
func UnknownTool(name string) Result {
	return Result{Content: fmt.Sprintf("unknown tool %q", name), IsError: true}
}
