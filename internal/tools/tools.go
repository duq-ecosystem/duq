// Package tools is the port of the tools the model may use (A-17).
package tools

import (
	"context"
	"encoding/json"
	"fmt"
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
