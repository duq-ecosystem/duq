// Package approval is the single safety gate through which every tool call from every engine passes (A-12).
package approval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/duq-ecosystem/duq/internal/tools"
)

const confirmationRequested = "Confirmation requested from the owner in the chat; the action has not run yet."

// Pending holds a frozen tool call waiting for the owner's explicit confirmation.
type Pending struct {
	Tool        string
	Description string
	Arguments   json.RawMessage
}

// Gate wraps a tools.Provider so tools marked with Consequences never run on a model call directly.
type Gate struct {
	inner tools.Provider
}

// NewGate constructs an approval gate wrapping inner.
func NewGate(inner tools.Provider) *Gate {
	return &Gate{inner: inner}
}

// ForTurn returns the tools of one step: the tools of the wrapped provider, each with the call that passes the gate,
// which gives record every call with consequences, in order.
func (g *Gate) ForTurn(record func(Pending)) tools.Provider {
	return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) {
		inner, err := g.inner.List(ctx)
		list := slices.Clone(inner)
		for i, tool := range inner {
			list[i].Call = func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
				return call(ctx, tool, arguments, record)
			}
		}
		return list, err
	})
}

// ExecuteApproved runs a previously gated call with its exact frozen arguments. It is the only entry point through
// which a Consequences tool invokes the underlying provider.
func (g *Gate) ExecuteApproved(ctx context.Context, p Pending) (tools.Result, error) {
	return g.inner.Call(ctx, p.Tool, p.Arguments)
}

// call is the call of tool that passes the gate: with consequences it is recorded and does not run, and otherwise
// the tool runs with the arguments compacted.
func call(ctx context.Context, tool tools.Tool, arguments json.RawMessage, record func(Pending)) (tools.Result, error) {
	var compact bytes.Buffer
	if err := json.Compact(&compact, tools.Arguments(string(arguments))); err != nil {
		return tools.Result{Content: fmt.Sprintf("invalid arguments for tool %q: %v", tool.Name, err), IsError: true}, nil
	}
	if tool.Consequences {
		return requestApproval(ctx, tool, compact.Bytes(), record)
	}
	return tool.Call(ctx, compact.Bytes())
}

// requestApproval records the call of tool with the arguments as pending, described by the tool's card when it has
// one, or answers the model with the card's refusal.
func requestApproval(ctx context.Context, tool tools.Tool, arguments json.RawMessage, record func(Pending)) (tools.Result, error) {
	description := tool.Description
	if tool.Card != nil {
		card, frozen, refused, err := tool.Card(ctx, arguments)
		if err != nil {
			return tools.Result{}, err
		}
		if refused != "" {
			return tools.Result{Content: refused, IsError: true}, nil
		}
		description, arguments = card, frozen
	}
	record(Pending{Tool: tool.Name, Description: description, Arguments: arguments})
	return tools.Result{Content: confirmationRequested}, nil
}
