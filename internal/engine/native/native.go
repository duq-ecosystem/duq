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
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Adapter returns the adapter of the native engine, set up for DeepSeek.
func Adapter() engine.Adapter {
	return engine.Adapter{
		New:         New,
		Login:       Login,
		SignedIn:    SignedIn,
		Credentials: true,
		Setup: engine.Setup{
			Description: "any OpenAI-compatible provider, an API key",
			URL:         "https://api.deepseek.com",
		},
	}
}

// Engine runs calls on the model provider.
type Engine struct {
	cfg    engine.Config
	client *http.Client
}

// New returns the engine.
func New(cfg engine.Config) (engine.Engine, error) {
	return &Engine{cfg: cfg, client: &http.Client{Transport: cfg.Transport}}, nil
}

// Close closes the idle connections to the provider.
func (e *Engine) Close() error {
	e.client.CloseIdleConnections()
	return nil
}

// Step sends the context to the provider within the time limit and returns the model's message.
func (e *Engine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	return engine.Timed(ctx, e.cfg.Timeout, func(ctx context.Context) (engine.Reply, error) { return e.step(ctx, req) }, nil)
}

// step runs a call without its time limit.
func (e *Engine) step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	key, ok, err := e.cfg.Credentials.Load(ctx)
	switch {
	case err != nil:
		return engine.Reply{}, err
	case !ok:
		return engine.Reply{}, engine.ErrSignedOut
	}
	offered, err := listTools(ctx, req.Tools)
	if err != nil {
		return engine.Reply{}, err
	}
	msgs := messages(req)
	var total dialog.Usage
	var toolParts []dialog.Part
	for {
		call := completionRequest{Model: e.cfg.Model, Messages: msgs, Tools: offered, Stream: true}
		call.StreamOptions.IncludeUsage = true
		resp, err := e.complete(ctx, key, call, req.Watch)
		if err != nil {
			return engine.Reply{}, err
		}
		if len(resp.Choices) == 0 || resp.Choices[0].FinishReason != "tool_calls" {
			return resp.reply(total, toolParts)
		}
		if len(offered) == 0 {
			return engine.Reply{}, engine.ErrToolRejected
		}
		if resp.Usage == nil {
			return engine.Reply{}, engine.ErrNoUsage
		}
		total = addUsage(total, resp.Usage)
		nextMsgs, parts, err := runToolCalls(ctx, req.Tools, resp.Choices[0].Message)
		if err != nil {
			return engine.Reply{}, err
		}
		msgs = append(msgs, nextMsgs...)
		toolParts = append(toolParts, parts...)
	}
}

func (e *Engine) complete(ctx context.Context, key string, req completionRequest, watch func(dialog.Message)) (completionResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return completionResponse{}, err
	}
	var resp completionResponse
	err = do(ctx, e.client, request{method: http.MethodPost, url: e.cfg.URL + "/chat/completions", key: key, body: bytes.NewReader(body)}, func(body io.Reader) error {
		var read error
		resp, read = readStream(body, watch)
		return read
	})
	return resp, err
}

func listTools(ctx context.Context, provider tools.Provider) ([]toolDefinition, error) {
	if provider == nil {
		return nil, nil
	}
	list, err := provider.List(ctx)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	defs := make([]toolDefinition, len(list))
	for i, t := range list {
		params := t.InputSchema
		if len(bytes.TrimSpace(params)) == 0 {
			params = json.RawMessage(tools.EmptySchema)
		}
		defs[i] = toolDefinition{
			Type: "function",
			Function: functionDefinition{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  params,
			},
		}
	}
	return defs, nil
}

func runToolCalls(ctx context.Context, provider tools.Provider, w written) ([]message, []dialog.Part, error) {
	if len(w.ToolCalls) == 0 {
		return nil, nil, errors.New("the model call ended with tool_calls but named no tools.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	}
	out := make([]message, 0, 1+len(w.ToolCalls))
	out = append(out, message{
		Role:             string(dialog.Assistant),
		Content:          w.Content,
		ReasoningContent: w.ReasoningContent,
		ToolCalls:        w.ToolCalls,
	})
	parts := make([]dialog.Part, 0, 2*len(w.ToolCalls))
	for _, tc := range w.ToolCalls {
		args := toolCallArgs(tc.Function.Arguments)
		var res tools.Result
		var err error
		if json.Valid(args) {
			res, err = provider.Call(ctx, tc.Function.Name, json.RawMessage(tc.Function.Arguments))
		} else {
			res = tools.Result{Content: fmt.Sprintf("invalid arguments for tool %q: not JSON", tc.Function.Name), IsError: true}
			// The part keeps the text the model sent as a JSON string, so that the message stays JSON.
			args, err = json.Marshal(tc.Function.Arguments)
		}
		if err != nil {
			return nil, nil, err
		}
		parts = append(parts,
			dialog.Part{Type: dialog.ToolCall, ID: tc.ID, Name: tc.Function.Name, Arguments: args},
			dialog.Part{Type: dialog.ToolResponse, ID: tc.ID, Name: tc.Function.Name, Content: res.Content, IsError: res.IsError},
		)
		out = append(out, message{Role: "tool", ToolCallID: tc.ID, Content: res.Content})
	}
	return out, parts, nil
}

func toolCallArgs(raw string) json.RawMessage {
	if strings.TrimSpace(raw) == "" {
		return json.RawMessage("{}")
	}
	return json.RawMessage(raw)
}

func addUsage(total dialog.Usage, u *usage) dialog.Usage {
	return dialog.Usage{
		InputTokens:          total.InputTokens + u.PromptTokens,
		OutputTokens:         total.OutputTokens + u.CompletionTokens,
		CacheReadInputTokens: total.CacheReadInputTokens + u.PromptTokensDetails.CachedTokens,
	}
}
