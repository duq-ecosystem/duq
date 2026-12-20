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
}

// headerAnnotation is the keyword by which a schema maps an argument to an HTTP header; the bridge's SDK refuses a
// schema that places it anywhere but on a primitive property, and Duq takes no schema that holds it.
const headerAnnotation = "x-mcp-header"

// maxDepth is the deepest JSON nesting the bridge's SDK parses: defaultMaxDepth of internal/json/json.go of
// github.com/modelcontextprotocol/go-sdk v1.9.1, which Server.AddTool parses a schema with.
const maxDepth = 1000

// ObjectSchema reports whether the schema is the input schema every engine takes, by the rule of the bridge's SDK
// and nothing more: a JSON object whose type is "object", that holds no headerAnnotation key at any depth, and that
// nests no deeper than maxDepth.
func ObjectSchema(schema json.RawMessage) bool {
	var object map[string]any
	return json.Unmarshal(schema, &object) == nil && object["type"] == "object" && fits(object, 1)
}

// fits reports whether the JSON value v, at the depth level, holds no headerAnnotation key and nests no deeper than
// maxDepth.
func fits(v any, level int) bool {
	switch v := v.(type) {
	case map[string]any:
		if _, ok := v[headerAnnotation]; ok || level > maxDepth {
			return false
		}
		for _, e := range v {
			if !fits(e, level+1) {
				return false
			}
		}
	case []any:
		if level > maxDepth {
			return false
		}
		for _, e := range v {
			if !fits(e, level+1) {
				return false
			}
		}
	}
	return true
}

// Prepared is a call prepared for the owner's confirmation: the arguments the approved call runs with and the card
// shown in place of the tool's description.
type Prepared struct {
	Arguments json.RawMessage
	Card      string
}

// Refusal is the error of a call refused before the owner's confirmation: its text is the call's result, and nothing
// is confirmed.
type Refusal struct {
	Text string
}

func (r Refusal) Error() string {
	return r.Text
}

// Preparer is a Provider that prepares a call of a tool with consequences before the owner's confirmation. Any other
// error than a Refusal is an error of the core.
type Preparer interface {
	Prepare(ctx context.Context, name string, arguments json.RawMessage) (Prepared, error)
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
