// Package tools is the port of the tools the model may use (A-17).
package tools

import (
	"context"
	"encoding/json"

	"github.com/google/jsonschema-go/jsonschema"
)

// Tool describes one tool.
type Tool struct {
	Name        string
	Description string
	// InputSchema is a JSON Schema, as in MCP.
	InputSchema json.RawMessage
	// Consequences reports whether calling the tool requires the owner's explicit confirmation before execution.
	Consequences bool
	// Prepare prepares a call with the arguments before the owner's confirmation; nil for a tool that has none.
	Prepare func(ctx context.Context, arguments json.RawMessage) (Prepared, error)
}

// headerAnnotation is the keyword by which a schema maps an argument to an HTTP header; the bridge's SDK refuses a
// schema that places it anywhere but on a primitive property, and Duq takes no schema that holds it.
const headerAnnotation = "x-mcp-header"

// ObjectSchema reports whether the schema is the input schema every engine takes: a JSON object whose type is
// "object", that holds no headerAnnotation key at any depth, and that is a JSON Schema which resolves.
func ObjectSchema(schema json.RawMessage) bool {
	var object map[string]any
	if json.Unmarshal(schema, &object) != nil || object["type"] != "object" || holdsKey(object, headerAnnotation) {
		return false
	}
	var s jsonschema.Schema
	if json.Unmarshal(schema, &s) != nil {
		return false
	}
	_, err := s.Resolve(nil)
	return err == nil
}

// holdsKey reports whether the JSON value v holds an object with the key at any depth.
func holdsKey(v any, key string) bool {
	switch v := v.(type) {
	case map[string]any:
		if _, ok := v[key]; ok {
			return true
		}
		for _, e := range v {
			if holdsKey(e, key) {
				return true
			}
		}
	case []any:
		for _, e := range v {
			if holdsKey(e, key) {
				return true
			}
		}
	}
	return false
}

// Prepared is a call prepared for the owner's confirmation: the arguments the approved call runs with and the card
// shown in place of the description, or the refusal that is the call's result, with nothing to confirm.
type Prepared struct {
	Arguments json.RawMessage
	Card      string
	Refusal   string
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
