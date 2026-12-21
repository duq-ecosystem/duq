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

// Pending holds a frozen tool call waiting for the owner's explicit confirmation. Its JSON names are those the
// journal keeps of it.
type Pending struct {
	ID          string          `json:"id"`
	Tool        string          `json:"tool"`
	Description string          `json:"description"`
	Arguments   json.RawMessage `json:"arguments"`
}

// Recorder records a pending approval request for the current turn.
type Recorder interface {
	Record(ctx context.Context, p Pending) error
}

// Gate wraps a tools.Provider so tools marked with Consequences never run on a model call directly.
type Gate struct {
	inner tools.Provider
}

// NewGate constructs an approval gate wrapping inner.
func NewGate(inner tools.Provider) *Gate {
	return &Gate{inner: inner}
}

// ForTurn returns a per-step tools.Provider view backed by this gate, recording by rec with identifiers of nextID.
func (g *Gate) ForTurn(rec Recorder, nextID func() string) tools.Provider {
	return &turnView{gate: g, rec: rec, nextID: nextID}
}

// ExecuteApproved runs a previously gated call with its exact frozen arguments. It is the only entry point through
// which a Consequences tool invokes the underlying provider.
func (g *Gate) ExecuteApproved(ctx context.Context, p Pending) (tools.Result, error) {
	return g.inner.Call(ctx, p.Tool, p.Arguments)
}

type turnView struct {
	gate   *Gate
	rec    Recorder
	nextID func() string
}

func (v *turnView) List(ctx context.Context) ([]tools.Tool, error) {
	return v.gate.inner.List(ctx)
}

func (v *turnView) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	list, err := v.List(ctx)
	if err != nil {
		return tools.Result{}, err
	}
	i := slices.IndexFunc(list, func(t tools.Tool) bool { return t.Name == name })
	if i < 0 {
		return tools.UnknownTool(name), nil
	}
	compact, err := normalizeArguments(arguments)
	if err != nil {
		return tools.Result{Content: fmt.Sprintf("invalid arguments for tool %q: %v", name, err), IsError: true}, nil
	}
	if list[i].Consequences {
		return v.requestApproval(ctx, list[i], compact)
	}
	return v.gate.inner.Call(ctx, name, compact)
}

// requestApproval records the call of tool with the arguments as pending, described by the tool's card when it has
// one, or answers the model with the card's refusal.
func (v *turnView) requestApproval(ctx context.Context, tool tools.Tool, arguments json.RawMessage) (tools.Result, error) {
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
	pending := Pending{
		ID:          v.nextID(),
		Tool:        tool.Name,
		Description: description,
		Arguments:   arguments,
	}
	if err := v.rec.Record(ctx, pending); err != nil {
		return tools.Result{}, err
	}
	return tools.Result{Content: confirmationRequested}, nil
}

// normalizeArguments returns the arguments of the call, as tools.Arguments gives them, compacted.
func normalizeArguments(raw json.RawMessage) (json.RawMessage, error) {
	var buf bytes.Buffer
	if err := json.Compact(&buf, tools.Arguments(string(raw))); err != nil {
		return nil, err
	}
	return json.RawMessage(buf.Bytes()), nil
}
