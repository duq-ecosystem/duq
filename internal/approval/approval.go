// Package approval is the single safety gate through which every tool call from every engine passes (A-12).
package approval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/tools"
)

const confirmationRequested = "Confirmation requested from the owner in the chat; the action has not run yet."

// Pending holds a frozen tool call waiting for the owner's explicit confirmation.
type Pending struct {
	Tool        string
	Description string
	Arguments   json.RawMessage
	Order       int
	HasOrder    bool
}

// Gate wraps a tools.Source so tools marked with Consequences never run on a model call directly.
type Gate struct {
	inner tools.Source
}

// NewGate constructs an approval gate wrapping inner.
func NewGate(inner tools.Source) *Gate {
	return &Gate{inner: inner}
}

// ForTurn returns the tools of one step: the tools and groups of the wrapped source, each with the call that passes
// the gate, which gives record every call with consequences, serialized across concurrent calls and stamped with any
// call-order index carried on the context.
func (g *Gate) ForTurn(record func(Pending)) tools.Source {
	var mu sync.Mutex
	serialized := func(p Pending) {
		mu.Lock()
		defer mu.Unlock()
		record(p)
	}
	return g.passing(func(ctx context.Context, tool tools.Tool, arguments json.RawMessage) (tools.Result, error) {
		return requestApproval(ctx, tool, arguments, serialized)
	})
}

// ExecuteApproved runs a previously gated call with its exact frozen arguments: the call passes the gate as every
// call does, and its tool, whose consequences the owner approved, runs. It is the only entry point through which a
// Consequences tool invokes the underlying source.
func (g *Gate) ExecuteApproved(ctx context.Context, p Pending) (tools.Result, error) {
	src := g.passing(func(ctx context.Context, tool tools.Tool, arguments json.RawMessage) (tools.Result, error) {
		return tool.Call(ctx, arguments)
	})
	list, err := src.List(ctx)
	if err != nil {
		return tools.Result{}, err
	}
	if i := slices.IndexFunc(list, func(t tools.Tool) bool { return t.Name == p.Tool }); i >= 0 {
		return list[i].Call(ctx, p.Arguments)
	}
	groups, err := src.Groups(ctx)
	if err != nil {
		return tools.Result{}, err
	}
	tool, refused, found, err := tools.Find(ctx, groups, p.Tool)
	switch {
	case err != nil:
		return tools.Result{}, err
	case refused != "":
		return tools.Result{Content: refused, IsError: true}, nil
	case !found:
		return tools.UnknownTool(p.Tool), nil
	}
	return tool.Call(ctx, p.Arguments)
}

// decision is what the gate does with a call of a tool with consequences: it asks for the owner's approval, or runs
// the call the owner approved.
type decision func(ctx context.Context, tool tools.Tool, arguments json.RawMessage) (tools.Result, error)

// gatedSource is a tools.Source whose tools and groups all pass through the gate with decide.
type gatedSource struct {
	inner  tools.Source
	decide decision
}

func (s gatedSource) List(ctx context.Context) ([]tools.Tool, error) {
	inner, err := s.inner.List(ctx)
	return wrapTools(inner, s.decide), err
}

func (s gatedSource) Groups(ctx context.Context) ([]tools.Group, error) {
	groups, err := s.inner.Groups(ctx)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(groups)
	for i, grp := range groups {
		if grp.Held != nil {
			out[i].Held = wrapTools(grp.Held, s.decide)
		}
		if grp.Read != nil {
			read := grp.Read
			out[i].Read = func(ctx context.Context) ([]tools.Tool, string, error) {
				list, refused, err := read(ctx)
				if err != nil || refused != "" {
					return nil, refused, err
				}
				return wrapTools(list, s.decide), "", nil
			}
		}
	}
	return out, nil
}

// wrapTools returns a copy of inner whose Call passes through the gate with decide.
func wrapTools(inner []tools.Tool, decide decision) []tools.Tool {
	list := slices.Clone(inner)
	for i, tool := range inner {
		list[i].Call = func(ctx context.Context, arguments json.RawMessage) (tools.Result, error) {
			return call(ctx, tool, arguments, decide)
		}
	}
	return list
}

// passing returns the source of the wrapped source, each tool with the call that passes the gate: the one path of
// every call of a tool, the model's and the approved one, whose call with consequences is given to decide.
func (g *Gate) passing(decide decision) tools.Source {
	return gatedSource{inner: g.inner, decide: decide}
}

// call is the call of tool that passes the gate, with the arguments compacted: with consequences it is given to
// decide, and otherwise the tool runs.
func call(ctx context.Context, tool tools.Tool, arguments json.RawMessage, decide decision) (tools.Result, error) {
	var compact bytes.Buffer
	if err := json.Compact(&compact, tools.Arguments(string(arguments))); err != nil {
		return tools.Result{Content: fmt.Sprintf("invalid arguments for tool %q: %v", tool.Name, err), IsError: true}, nil
	}
	if tool.Consequences {
		return decide(ctx, tool, compact.Bytes())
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
	order, hasOrder := tools.CallIndex(ctx)
	record(Pending{
		Tool:        tool.Name,
		Description: description,
		Arguments:   arguments,
		Order:       order,
		HasOrder:    hasOrder,
	})
	return tools.Result{Content: confirmationRequested}, nil
}
