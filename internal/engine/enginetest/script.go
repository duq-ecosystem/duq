package enginetest

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Script is what the model does in a step: its model calls in order, the last of them without a tool call.
type Script struct {
	Calls []Call
	// NoUsage is set when the runtime reports no usage of the step.
	NoUsage bool
}

// Call is one model call: what the model thinks and writes, the tools it calls, and the usage of the call.
type Call struct {
	Reasoning string
	Text      string
	Tools     []ToolCall
	Usage     dialog.Usage
}

// ToolCall is the call of the tool named Name with Arguments.
type ToolCall struct {
	Name      string
	Arguments json.RawMessage
}

// Last returns the last model call of the script.
func (s Script) Last() Call {
	return s.Calls[len(s.Calls)-1]
}

// Scripted returns the engine in memory that plays the script by the port's contract: it reports what the model writes
// after every model call, runs the calls of the tools the request offers and refuses every other, and returns the
// reasoning, the tool parts, the text of the last model call and its usage.
func Scripted(script Script) *Engine {
	return New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		var reasoning, text string
		var parts []dialog.Part
		for i, call := range script.Calls {
			reasoning += call.Reasoning
			text = call.Text
			if req.Watch != nil {
				req.Watch(engine.Message(reasoning != "", reasoning, text))
			}
			called, err := run(ctx, req.Tools, i, call.Tools)
			if err != nil {
				return engine.Reply{}, err
			}
			parts = append(parts, called...)
		}
		if script.NoUsage {
			return engine.Reply{}, engine.ErrNoUsage
		}
		return engine.Reply{Message: engine.Message(reasoning != "", reasoning, text, parts...), Usage: script.Last().Usage}, nil
	})
}

// run runs the tool calls of the model call n that provider, which may be nil, offers, and returns their parts.
func run(ctx context.Context, provider tools.Provider, n int, calls []ToolCall) ([]dialog.Part, error) {
	var list []tools.Tool
	if provider != nil {
		var err error
		if list, err = provider.List(ctx); err != nil {
			return nil, err
		}
	}
	var parts []dialog.Part
	for i, tc := range calls {
		if !slices.ContainsFunc(list, func(t tools.Tool) bool { return t.Name == tc.Name }) {
			continue
		}
		res, err := provider.Call(ctx, tc.Name, tc.Arguments)
		if err != nil {
			return nil, err
		}
		parts = append(parts, dialog.ToolCalled(fmt.Sprintf("call-%d-%d", n, i), tc.Name, tc.Arguments, res.Content, res.IsError)...)
	}
	return parts, nil
}
