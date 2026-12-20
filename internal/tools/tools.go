// Package tools is the port of the tools the model may use (A-17).
package tools

import (
	"context"
	"encoding/json"
)

// Tool describes one tool.
type Tool struct {
	Name        string
	Description string
	// InputSchema is a JSON Schema, as in MCP.
	InputSchema json.RawMessage
	// Consequences reports whether calling the tool requires the owner's explicit confirmation before execution.
	Consequences bool
	// Card returns the text the owner's confirmation shows of a call with the arguments, in place of the
	// description; nil for a tool that has none.
	Card func(arguments json.RawMessage) string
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
