package enginetest

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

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

// Call is one model call: the messages of the owner it reads that arrived during the call before it, what the model
// thinks and writes, the tools it calls, and the usage of the call. A call that follows one without a tool follows an
// answer that its messages continue.
type Call struct {
	Joined    []string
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

// Answered reports whether the model call before the call n ended an answer.
func (s Script) Answered(n int) bool {
	return n > 0 && len(s.Calls[n-1].Tools) == 0
}

// Scripted returns the engine in memory that plays the script by the port's contract: it takes the messages each model
// call reads, reports what the model writes after every model call, runs the calls of the tools the request offers and
// refuses every other, and returns the reasoning, the tool parts, the answers with the text of the last model call, the
// accumulated usage of all model calls and the count of the messages.
func Scripted(script Script) *Engine {
	return New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		var reasoning, answers, text string
		totalUsage := dialog.Usage{UsageState: dialog.UsageUnavailable}
		joined := 0
		var parts []dialog.Part
		for i, call := range script.Calls {
			if err := joining(ctx, req.Joining, call.Joined); err != nil {
				return engine.Reply{Usage: totalUsage}, err
			}
			joined += len(call.Joined)
			if script.Answered(i) {
				answers += text + "\n\n"
			}
			reasoning += call.Reasoning
			text = call.Text
			if req.Watch != nil {
				req.Watch(engine.Message(reasoning != "", reasoning, answers+text))
			}
			totalUsage = totalUsage.Add(call.Usage)
			called, err := run(ctx, req.Tools, i, call.Tools)
			if err != nil {
				return engine.Reply{Usage: totalUsage}, err
			}
			parts = append(parts, called...)
		}
		if script.NoUsage {
			return engine.Reply{Usage: dialog.Usage{UsageState: dialog.UsageUnavailable}}, engine.ErrNoUsage
		}
		return engine.Reply{
			Message: engine.Message(reasoning != "", reasoning, answers+text, parts...), Usage: totalUsage, Joined: joined,
		}, nil
	})
}

// joining takes the messages of the texts from messages, in order; another message is an error.
func joining(ctx context.Context, messages <-chan dialog.Message, texts []string) error {
	for _, text := range texts {
		select {
		case m := <-messages:
			if m.Text() != text {
				return fmt.Errorf("the message %q joined the step; want %q", m.Text(), text)
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// run runs the tool calls of the model call n that provider, which may be nil, offers, concurrently, and returns their
// parts in call order.
func run(ctx context.Context, provider tools.Provider, n int, calls []ToolCall) ([]dialog.Part, error) {
	var list []tools.Tool
	if provider != nil {
		var err error
		if list, err = provider.List(ctx); err != nil {
			return nil, err
		}
	}
	type outcome struct {
		parts []dialog.Part
		err   error
	}
	outcomes := make([]outcome, len(calls))
	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	for i, tc := range calls {
		if !slices.ContainsFunc(list, func(t tools.Tool) bool { return t.Name == tc.Name }) {
			continue
		}
		wg.Add(1)
		go func(i int, tc ToolCall) {
			defer wg.Done()
			res, err := provider.Call(tools.WithCallIndex(callCtx, i), tc.Name, tc.Arguments)
			if err != nil {
				outcomes[i].err = err
				cancel()
				return
			}
			outcomes[i].parts = dialog.ToolCalled(fmt.Sprintf("call-%d-%d", n, i), tc.Name, tc.Arguments, res.JournalContent(), res.IsError)
		}(i, tc)
	}
	wg.Wait()
	parts := make([]dialog.Part, 0, 2*len(outcomes))
	for _, o := range outcomes {
		if o.err != nil {
			return nil, o.err
		}
		parts = append(parts, o.parts...)
	}
	return parts, nil
}
