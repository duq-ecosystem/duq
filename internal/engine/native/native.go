// Package native is Duq's own engine adapter: it calls a model by the chat completion protocol of its provider
// through the protocol's maintained client, one streamed completion per step with the whole context, and keeps no
// session. Its sign-in is the provider's API key, kept in Config.Credentials.
package native

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/process"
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
	chat   openai.ChatCompletionService
}

// New returns the engine.
func New(cfg engine.Config) (engine.Engine, error) {
	client := &http.Client{Transport: cfg.Transport}
	return &Engine{cfg: cfg, client: client, chat: openai.NewChatCompletionService(options(cfg, client)...)}, nil
}

// options are the options of every request to the provider: its address, the client of the configuration's
// transport, and no retry. The services are built from them alone, so that the library reads nothing of the
// machine's environment.
func options(cfg engine.Config, client *http.Client) []option.RequestOption {
	return []option.RequestOption{option.WithBaseURL(cfg.URL), option.WithHTTPClient(client), option.WithMaxRetries(0)}
}

// Close closes the idle connections to the provider.
func (e *Engine) Close() error {
	e.client.CloseIdleConnections()
	return nil
}

// Step sends the context to the provider within the time limit and returns the model's message.
func (e *Engine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	return process.Timed(ctx, e.cfg.Timeout, func(ctx context.Context) (engine.Reply, error) { return e.step(ctx, req) }, nil)
}

// step runs a call without its time limit: a completion, and, while the model asks for tools, the round of its calls
// and the next completion.
func (e *Engine) step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	key, ok, err := e.cfg.Credentials.Load(ctx)
	switch {
	case err != nil:
		return engine.Reply{}, err
	case !ok:
		return engine.Reply{}, engine.ErrSignedOut
	}
	offered, err := offer(ctx, req.Tools)
	if err != nil {
		return engine.Reply{}, err
	}
	params := openai.ChatCompletionNewParams{
		Model:         e.cfg.Model,
		Messages:      messages(req),
		Tools:         offered,
		StreamOptions: openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)},
	}
	var total dialog.Usage
	var toolParts []dialog.Part
	for {
		c, err := e.complete(ctx, key, params, req.Watch)
		if err != nil {
			return engine.Reply{}, err
		}
		if c.Choices[0].FinishReason != "tool_calls" {
			return c.reply(total, toolParts)
		}
		if len(offered) == 0 {
			return engine.Reply{}, engine.ErrToolRejected
		}
		if !c.reported {
			return engine.Reply{}, engine.ErrNoUsage
		}
		total = c.add(total)
		r, err := call(ctx, req.Tools, c)
		if err != nil {
			return engine.Reply{}, err
		}
		params.Messages = append(params.Messages, r.messages()...)
		toolParts = append(toolParts, r.parts...)
	}
}

// complete streams one completion with the key, gives watch, when set, the model's message as it stands after every
// chunk of a choice, and returns the completion once the provider has given its finish reason.
func (e *Engine) complete(ctx context.Context, key string, params openai.ChatCompletionNewParams, watch func(dialog.Message)) (_ completion, err error) {
	stream := e.chat.NewStreaming(ctx, params, option.WithAPIKey(key))
	defer func() { err = errors.Join(err, stream.Close()) }()
	var acc openai.ChatCompletionAccumulator
	var c completion
	for stream.Next() {
		chunk := stream.Current()
		if err := indexed(chunk); err != nil {
			return completion{}, err
		}
		if !acc.AddChunk(chunk) {
			return completion{}, fmt.Errorf("the model provider sent a chunk that does not continue its stream: %s", chunk.RawJSON())
		}
		c.reported = c.reported || chunk.JSON.Usage.Valid()
		if len(chunk.Choices) == 0 {
			continue
		}
		thought, err := reasoning(chunk.Choices[0].Delta)
		if err != nil {
			return completion{}, err
		}
		c.reasoning += thought
		if watch != nil {
			watch(engine.Message(c.reasoning != "", c.reasoning, acc.Choices[0].Message.Content))
		}
	}
	if err := stream.Err(); err != nil {
		return completion{}, named(err)
	}
	if len(acc.Choices) == 0 || acc.Choices[0].FinishReason == "" {
		return completion{}, errStreamEnded
	}
	c.ChatCompletion = acc.ChatCompletion
	return c, nil
}

// offer returns the definitions of the provider's tools, none when there is no provider.
func offer(ctx context.Context, provider tools.Provider) ([]openai.ChatCompletionToolUnionParam, error) {
	if provider == nil {
		return nil, nil
	}
	list, err := provider.List(ctx)
	if err != nil {
		return nil, err
	}
	var defs []openai.ChatCompletionToolUnionParam
	for _, t := range list {
		var schema openai.FunctionParameters
		if err := json.Unmarshal(t.Schema(), &schema); err != nil {
			return nil, fmt.Errorf("the schema of the tool %q: %w", t.Name, err)
		}
		defs = append(defs, openai.ChatCompletionFunctionTool(openai.FunctionDefinitionParam{
			Name:        t.Name,
			Description: openai.String(t.Description),
			Parameters:  schema,
		}))
	}
	return defs, nil
}

// call runs the tool calls of the completion's message in order and returns the round they make. A call whose
// arguments are not JSON is answered with an error and not run; its part keeps the text the model sent as a JSON
// string, so that the message stays JSON.
func call(ctx context.Context, provider tools.Provider, c completion) (round, error) {
	m := c.Choices[0].Message
	if len(m.ToolCalls) == 0 {
		return round{}, errors.New("the model call ended with tool_calls but named no tools.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	}
	r := round{reasoning: c.reasoning, text: m.Content}
	for _, tc := range m.ToolCalls {
		name, args := tc.Function.Name, tools.Arguments(tc.Function.Arguments)
		if !json.Valid(args) {
			sent, err := json.Marshal(tc.Function.Arguments)
			if err != nil {
				return round{}, err
			}
			r.answer(tc.ID, name, sent, tools.Result{Content: fmt.Sprintf("invalid arguments for tool %q: not JSON", name), IsError: true})
			continue
		}
		res, err := provider.Call(ctx, name, args)
		if err != nil {
			return round{}, err
		}
		r.answer(tc.ID, name, args, res)
	}
	return r, nil
}
