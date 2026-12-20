// Package approval is the single safety gate through which every tool call from every engine passes (A-12).
package approval

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/duq-ecosystem/duq/internal/tools"
)

const confirmationRequested = "Confirmation requested from the owner in the chat; the action has not run yet."

// Pending holds a frozen tool call waiting for the owner's explicit confirmation.
type Pending struct {
	ID          string
	Tool        string
	Description string
	Arguments   json.RawMessage
}

// Recorder records a pending approval request for the current turn.
type Recorder interface {
	Record(ctx context.Context, p Pending) error
}

// Gate wraps a tools.Provider so tools marked with Consequences never run on a model call directly.
type Gate struct {
	inner tools.Provider
}

// NewGate constructs an approval gate wrapping inner. A nil inner offers zero tools.
func NewGate(inner tools.Provider) *Gate {
	return &Gate{inner: inner}
}

// ForTurn returns a per-step tools.Provider view backed by this gate.
func (g *Gate) ForTurn(rec Recorder, nextID func() string) tools.Provider {
	return &turnView{gate: g, rec: rec, nextID: nextID}
}

// ExecuteApproved runs a previously gated call with its exact frozen arguments: by CallPrepared of a provider that
// prepared it, and otherwise by Call. It is the only entry point through which a Consequences tool invokes the
// underlying provider.
func (g *Gate) ExecuteApproved(ctx context.Context, p Pending) (tools.Result, error) {
	if g.inner == nil {
		return tools.Result{Content: fmt.Sprintf("unknown tool %q", p.Tool), IsError: true}, nil
	}
	if preparer, ok := g.inner.(tools.Preparer); ok {
		return preparer.CallPrepared(ctx, p.Tool, p.Arguments)
	}
	return g.inner.Call(ctx, p.Tool, p.Arguments)
}

type turnView struct {
	gate   *Gate
	rec    Recorder
	nextID func() string
}

func (v *turnView) List(ctx context.Context) ([]tools.Tool, error) {
	if v.gate.inner == nil {
		return nil, nil
	}
	return v.gate.inner.List(ctx)
}

func (v *turnView) Call(ctx context.Context, name string, arguments json.RawMessage) (tools.Result, error) {
	if v.gate.inner == nil {
		return tools.Result{Content: fmt.Sprintf("unknown tool %q", name), IsError: true}, nil
	}
	list, err := v.gate.inner.List(ctx)
	if err != nil {
		return tools.Result{}, err
	}
	i := slices.IndexFunc(list, func(t tools.Tool) bool { return t.Name == name })
	if i < 0 {
		return tools.Result{Content: fmt.Sprintf("unknown tool %q", name), IsError: true}, nil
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

func (v *turnView) requestApproval(ctx context.Context, tool tools.Tool, arguments json.RawMessage) (tools.Result, error) {
	if v.rec == nil || v.nextID == nil {
		return tools.Result{}, errors.New("approval recorder is not configured")
	}
	description := tool.Description
	if preparer, ok := v.gate.inner.(tools.Preparer); ok {
		prepared, err := preparer.Prepare(ctx, tool.Name, arguments)
		var refused tools.RefusalError
		switch {
		case errors.As(err, &refused):
			return tools.Result{Content: refused.Text, IsError: true}, nil
		case err != nil:
			return tools.Result{}, err
		}
		arguments, description = prepared.Arguments, prepared.Card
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

func normalizeArguments(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage(`{}`), nil
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, trimmed); err != nil {
		return nil, err
	}
	return json.RawMessage(buf.Bytes()), nil
}
