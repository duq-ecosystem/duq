// Package tools is the port of the tools the model may use (A-17).
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Tool describes one tool.
type Tool struct {
	Name        string
	Description string
	// InputSchema is a JSON Schema, as in MCP, that ValidateSchema accepts: the contract of the port with every engine.
	InputSchema json.RawMessage
	// Consequences reports whether calling the tool requires the owner's explicit confirmation before execution.
	Consequences bool
}

// headerAnnotation is the keyword by which a schema maps an argument to an HTTP header. An engine that serves a tool
// over MCP refuses a schema that places it anywhere but on a primitive property, and Duq gives the model no header
// mapping, so the port takes no schema that holds it.
const headerAnnotation = "x-mcp-header"

// maxDepth is the deepest JSON nesting of a schema the port takes: an engine that serves a tool over MCP parses the
// schema with a decoder that refuses a deeper one.
const maxDepth = 1000

// ValidateSchema returns nil for an input schema every engine takes, and otherwise an error that says what is wrong
// with it. That is the contract of the port: a JSON object whose type is "object", that holds no headerAnnotation key
// at any depth, and that nests no deeper than maxDepth.
func ValidateSchema(schema json.RawMessage) error {
	var v any
	if err := json.Unmarshal(schema, &v); err != nil {
		return fmt.Errorf("it is not JSON: %w", err)
	}
	object, ok := v.(map[string]any)
	if !ok {
		return errNotObject
	}
	if object["type"] != "object" {
		return errNotObjectType
	}
	return fits(object, 1)
}

// The errors of a schema that is not the input schema every engine takes.
var (
	errNotObject     = errors.New("it is not a JSON object")
	errNotObjectType = errors.New(`its type is not "object"`)
	errHeader        = errors.New("it holds " + headerAnnotation)
	errDeep          = fmt.Errorf("it nests deeper than %d levels", maxDepth)
)

// fits returns nil when the JSON value v, at the depth level, holds no headerAnnotation key and nests no deeper than
// maxDepth, and otherwise what is wrong.
func fits(v any, level int) error {
	var inner []any
	switch v := v.(type) {
	case map[string]any:
		if _, ok := v[headerAnnotation]; ok {
			return errHeader
		}
		for _, e := range v {
			inner = append(inner, e)
		}
	case []any:
		inner = v
	default:
		return nil
	}
	if level > maxDepth {
		return errDeep
	}
	for _, e := range inner {
		if err := fits(e, level+1); err != nil {
			return err
		}
	}
	return nil
}

// Prepared is a call prepared for the owner's confirmation: the arguments the approved call runs with and the card
// shown in place of the tool's description.
type Prepared struct {
	Arguments json.RawMessage
	Card      string
}

// RefusalError is the error of a call refused before the owner's confirmation: its text is the call's result, and nothing
// is confirmed.
type RefusalError struct {
	Text string
}

func (r RefusalError) Error() string {
	return r.Text
}

// Preparer is a Provider that prepares a call of a tool with consequences before the owner's confirmation, and runs
// the call it prepared once the owner confirmed it. Any other error of Prepare than a RefusalError is an error of the
// core.
type Preparer interface {
	Prepare(ctx context.Context, name string, arguments json.RawMessage) (Prepared, error)
	// CallPrepared runs the tool name with the arguments Prepare returned for it, after the owner's confirmation:
	// the approved path, on which alone what Prepare added to the arguments is read.
	CallPrepared(ctx context.Context, name string, arguments json.RawMessage) (Result, error)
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
