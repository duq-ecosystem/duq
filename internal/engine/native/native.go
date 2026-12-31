// Package native is Duq's own engine adapter: it calls a model by the chat completion protocol of its provider, one
// POST <URL>/chat/completions per step with the whole context, and keeps no session. Its sign-in is the provider's API
// key, kept in Config.Credentials.
package native

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/step"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// text returns the bytes of the text of the messages of a call of the request: the system text, the summary, the texts
// of the messages and the arguments of their tool calls.
func text(req engine.Request) int {
	size := 0
	for _, m := range messages(req) {
		size += len(m.Content)
		for _, p := range m.Parts {
			size += len(p.Text)
		}
		for _, call := range m.ToolCalls {
			size += len(call.Function.Arguments)
		}
	}
	return size
}

// Adapter returns the adapter of the native engine, set up for DeepSeek.
func Adapter() adapter.Adapter {
	return adapter.Adapter{
		New:          New,
		Text:         text,
		RequestBytes: adapter.Window.RequestBytes,
		Login:        Login,
		SignedIn:     SignedIn,
		Credentials:  true,
		Setup: adapter.Setup{
			Description: "any OpenAI-compatible provider, an API key",
			URL:         "https://api.deepseek.com",
		},
	}
}

// Engine runs calls on the model provider.
type Engine struct {
	cfg    adapter.Config
	client *http.Client
}

// New returns the engine.
func New(cfg adapter.Config) engine.Engine {
	return &Engine{cfg: cfg, client: &http.Client{Transport: cfg.Provider.Transport}}
}

// Close closes the idle connections to the provider.
func (e *Engine) Close() error {
	e.client.CloseIdleConnections()
	return nil
}

// Step sends the context to the provider within the time limit and returns the model's message.
func (e *Engine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	return step.Timed(ctx, e.cfg.Timeout, func(ctx context.Context) (engine.Reply, error) { return e.step(ctx, req) }, nil)
}

// step runs a call without its time limit: completions until one stops, the reply holding the tool parts of the step,
// the text of the last completion and the accumulated usage across all completions. Errors preserve any usage already
// reported, or dialog.UsageUnavailable when none arrived yet.
func (e *Engine) step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	totalUsage := dialog.Usage{UsageState: dialog.UsageUnavailable}
	key, err := e.cfg.KeptSecret(ctx)
	if err != nil {
		return engine.Reply{Usage: totalUsage}, err
	}
	offered, err := listTools(ctx, req.Tools)
	if err != nil {
		return engine.Reply{Usage: totalUsage}, err
	}
	msgs := messages(req)
	written := step.NewWritten(req.Watch)
	var toolParts []dialog.Part
	joined := 0
	for {
		call := completionRequest{
			Model:           e.cfg.Model,
			ReasoningEffort: e.cfg.ReasoningEffort,
			Messages:        msgs,
			Tools:           offered,
			Stream:          true,
		}
		call.StreamOptions.IncludeUsage = true
		resp, err := e.complete(ctx, key, call, written)
		totalUsage = totalUsage.Add(dialogUsage(resp.Usage))
		if err != nil {
			return engine.Reply{Usage: totalUsage}, err
		}
		choice := resp.Choices[0]
		stopped, err := finished(choice.FinishReason)
		if err != nil {
			return engine.Reply{Usage: totalUsage}, err
		}
		if stopped {
			arrived, n := arrivals(req.Joining)
			if n == 0 {
				return engine.Reply{Message: written.Message(toolParts...), Usage: totalUsage, Joined: joined}, nil
			}
			written.Answered()
			msgs = append(msgs, message{Role: string(dialog.Assistant), Content: choice.Delta.Content})
			msgs, joined = append(msgs, arrived...), joined+n
			continue
		}
		written.ToolCalled()
		nextMsgs, parts, err := runToolCalls(ctx, req.Tools, offered, choice.Delta)
		if err != nil {
			return engine.Reply{Usage: totalUsage}, err
		}
		toolParts = append(toolParts, parts...)
		arrived, n := arrivals(req.Joining)
		msgs, joined = append(append(msgs, nextMsgs...), arrived...), joined+n
	}
}

// arrivals receives the messages that are there to join the step, without waiting for one, and returns how many they are
// and the one message of the user they make, none when there is none: neighbouring messages of one role are joined, as
// in the context (messages).
func arrivals(joining <-chan dialog.Message) ([]message, int) {
	var msgs []dialog.Message
	for {
		select {
		case m, open := <-joining:
			if open {
				msgs = append(msgs, m)
				continue
			}
		default:
		}
		if len(msgs) == 0 {
			return nil, 0
		}
		var out []message
		for _, m := range msgs {
			converted := toWireMessage(m)
			if len(out) > 0 && len(out[len(out)-1].Parts) == 0 && len(converted.Parts) == 0 {
				out[len(out)-1].Content += "\n\n" + converted.Content
				continue
			}
			out = append(out, converted)
		}
		return out, len(msgs)
	}
}

// finished reports whether a completion of the finish reason ends the step, stop, or is followed by another,
// tool_calls; every other reason fails the step with the error it names.
func finished(reason string) (bool, error) {
	switch reason {
	case "stop":
		return true, nil
	case "tool_calls":
		return false, nil
	case "length":
		return false, engine.ErrCutOff
	case "content_filter":
		return false, engine.ErrRefused
	}
	return false, fmt.Errorf("the model call ended early: %s.", reason)
}

func (e *Engine) complete(ctx context.Context, key string, req completionRequest, written *step.Written) (chunk, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return chunk{}, err
	}
	var resp chunk
	err = do(ctx, e.client, request{method: http.MethodPost, url: e.cfg.Provider.URL + "/chat/completions", key: key, body: bytes.NewReader(body)}, func(body io.Reader) error {
		var read error
		resp, read = readStream(body, written)
		return read
	})
	if err != nil {
		var se statusError
		if req.HasMedia() && errors.As(err, &se) && isMediaRejectionStatus(se.Code) {
			return chunk{Usage: resp.Usage}, mediaUnsupportedError{err: se}
		}
		return chunk{Usage: resp.Usage}, err
	}
	if resp.Usage == nil {
		return chunk{}, engine.ErrNoUsage
	}
	return resp, nil
}

func listTools(ctx context.Context, provider tools.Provider) ([]toolDefinition, error) {
	if provider == nil {
		return nil, nil
	}
	list, err := provider.List(ctx)
	if err != nil {
		return nil, err
	}
	defs := make([]toolDefinition, len(list))
	for i, t := range list {
		defs[i] = toolDefinition{
			Type: "function",
			Function: functionDefinition{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Schema(),
			},
		}
	}
	return defs, nil
}

type callOutcome struct {
	msg        message
	parts      []dialog.Part
	imageParts []contentPart
	err        error
}

// runToolCalls runs the tool calls of the model's message concurrently and returns the messages of the exchange and the
// parts of the calls that ran, both in call order. A call of a tool that is not offered runs nothing and records no
// part: the model is answered that the tool is unknown.
func runToolCalls(ctx context.Context, provider tools.Provider, offered []toolDefinition, w delta) ([]message, []dialog.Part, error) {
	if len(w.ToolCalls) == 0 {
		return nil, nil, errors.New("the model call ended with tool_calls but named no tools.")
	}
	calls := make([]toolCall, len(w.ToolCalls))
	for i, d := range w.ToolCalls {
		calls[i] = d.ToolCall
	}
	outcomes := make([]callOutcome, len(calls))
	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	for i, tc := range calls {
		if !slices.ContainsFunc(offered, func(def toolDefinition) bool { return def.Function.Name == tc.Function.Name }) {
			outcomes[i].msg = toolMessage(tc.ID, tools.UnknownTool(tc.Function.Name))
			continue
		}
		args := tools.Arguments(tc.Function.Arguments)
		if !json.Valid(args) {
			res := tools.Result{Content: fmt.Sprintf("invalid arguments for tool %q: not JSON", tc.Function.Name), IsError: true}
			// The part keeps the text the model sent as a JSON string, so that the message stays JSON.
			raw, err := json.Marshal(tc.Function.Arguments)
			outcomes[i] = callOutcome{
				msg:   toolMessage(tc.ID, res),
				parts: dialog.ToolCalled(tc.ID, tc.Function.Name, raw, res.Content, true),
				err:   err,
			}
			continue
		}
		wg.Add(1)
		go func(i int, tc toolCall, args json.RawMessage) {
			defer wg.Done()
			res, err := provider.Call(tools.WithCallIndex(callCtx, i), tc.Function.Name, args)
			if err != nil {
				outcomes[i].err = err
				cancel()
				return
			}
			outcomes[i] = callOutcome{
				msg:        toolMessage(tc.ID, res),
				parts:      dialog.ToolCalled(tc.ID, tc.Function.Name, args, res.JournalContent(), res.IsError),
				imageParts: toolImageParts(tc.Function.Name, tc.ID, res.Blobs),
			}
		}(i, tc, args)
	}
	wg.Wait()
	return collectOutcomes(w, calls, outcomes)
}

func collectOutcomes(w delta, calls []toolCall, outcomes []callOutcome) ([]message, []dialog.Part, error) {
	out := make([]message, 1, 1+len(outcomes)+1)
	out[0] = message{Role: string(dialog.Assistant), Content: w.Content, ReasoningContent: w.ReasoningContent, ToolCalls: calls}
	parts := make([]dialog.Part, 0, 2*len(outcomes))
	var imageParts []contentPart
	for _, o := range outcomes {
		if o.err != nil {
			return nil, nil, o.err
		}
		parts = append(parts, o.parts...)
		out = append(out, o.msg)
		imageParts = append(imageParts, o.imageParts...)
	}
	if len(imageParts) > 0 {
		out = append(out, message{Role: string(dialog.User), Parts: imageParts})
	}
	return out, parts, nil
}
