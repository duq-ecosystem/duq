// Package native is Duq's own engine adapter: it calls a model by the chat completion protocol of its provider, one
// POST <URL>/chat/completions per step with the whole context, and keeps no session. Its sign-in is the provider's API
// key, kept in Config.Credentials.
package native

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// The text of this error is shown to the owner as sentences, so it ends with a period.
var errBalance = errors.New("the model provider's balance is used up.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.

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
	call, cancel := context.WithTimeout(ctx, e.cfg.Timeout)
	defer cancel()
	reply, err := e.step(call, req)
	if err != nil && call.Err() != nil && ctx.Err() == nil {
		return engine.Reply{}, engine.ErrTimeout
	}
	return reply, err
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
		resp, err := e.complete(ctx, key, completionRequest{
			Model: e.cfg.Model, Messages: msgs, Tools: offered, Stream: true, StreamOptions: streamOptions{IncludeUsage: true},
		}, req.Watch)
		if err != nil {
			return engine.Reply{}, err
		}
		if len(resp.Choices) == 0 || resp.Choices[0].FinishReason != "tool_calls" {
			return finishReply(resp, total, toolParts)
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
	err = call(ctx, e.client, http.MethodPost, e.cfg.URL+"/chat/completions", key, bytes.NewReader(body), func(body io.Reader) error {
		resp, err = readStream(body, watch)
		return err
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
			params = json.RawMessage("{}")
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
	if u == nil {
		return total
	}
	return dialog.Usage{
		InputTokens:          total.InputTokens + u.PromptTokens,
		OutputTokens:         total.OutputTokens + u.CompletionTokens,
		CacheReadInputTokens: total.CacheReadInputTokens + u.PromptTokensDetails.CachedTokens,
	}
}

func finishReply(resp completionResponse, total dialog.Usage, toolParts []dialog.Part) (engine.Reply, error) {
	reply, err := resp.reply()
	if err != nil {
		return engine.Reply{}, err
	}
	reply.Usage = addUsage(total, resp.Usage)
	if len(toolParts) > 0 {
		parts := make([]dialog.Part, 0, len(toolParts)+len(reply.Message.Parts))
		parts = append(parts, toolParts...)
		parts = append(parts, reply.Message.Parts...)
		reply.Message.Parts = parts
	}
	return reply, nil
}

// message is one message of the chat completion protocol.
type message struct {
	Role             string     `json:"role"`
	Content          string     `json:"content"`
	ReasoningContent string     `json:"reasoning_content,omitempty"`
	ToolCalls        []toolCall `json:"tool_calls,omitempty"`
	ToolCallID       string     `json:"tool_call_id,omitempty"`
}

type toolDefinition struct {
	Type     string             `json:"type"`
	Function functionDefinition `json:"function"`
}

type functionDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

type toolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function functionCall `json:"function"`
}

type functionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type toolCallDelta struct {
	Index    int          `json:"index"`
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function functionCall `json:"function"`
}

type completionRequest struct {
	Model         string           `json:"model"`
	Messages      []message        `json:"messages"`
	Tools         []toolDefinition `json:"tools,omitempty"`
	Stream        bool             `json:"stream"`
	StreamOptions streamOptions    `json:"stream_options"`
}

// streamOptions asks for the usage of the call in the last chunk of the stream.
type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

// chunk is one event of the provider's stream: a piece of the model's message, or the usage of the call.
type chunk struct {
	Choices []struct {
		Delta struct {
			Content          string          `json:"content"`
			ReasoningContent string          `json:"reasoning_content"`
			ToolCalls        []toolCallDelta `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *usage `json:"usage"`
}

// errStreamEnded is the error of a stream that ends before the provider has said it is done.
var errStreamEnded = errors.New("the model provider's stream ended early.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.

// readStream reads the provider's server-sent events up to data: [DONE] into the response they make up together, and
// gives watch, when set, the model's message as it stands after every chunk of it. A data: line carries one chunk;
// every other line is ignored.
func readStream(body io.Reader, watch func(dialog.Message)) (completionResponse, error) {
	var resp completionResponse
	lines := bufio.NewReader(body)
	for {
		data, err := nextData(lines)
		switch {
		case err != nil:
			return completionResponse{}, err
		case data == "[DONE]":
			return resp, nil
		}
		var c chunk
		if err := json.Unmarshal([]byte(data), &c); err != nil {
			return completionResponse{}, fmt.Errorf("the model provider sent %q: %w", data, err)
		}
		if c.Usage != nil {
			resp.Usage = c.Usage
		}
		if len(c.Choices) == 0 {
			continue
		}
		if len(resp.Choices) == 0 {
			resp.Choices = make([]choice, 1)
		}
		got, delta := &resp.Choices[0], c.Choices[0].Delta
		got.Message.Content += delta.Content
		got.Message.ReasoningContent += delta.ReasoningContent
		if err := mergeToolCalls(&got.Message.ToolCalls, delta.ToolCalls); err != nil {
			return completionResponse{}, err
		}
		if c.Choices[0].FinishReason != "" {
			got.FinishReason = c.Choices[0].FinishReason
		}
		if watch != nil {
			watch(got.Message.message())
		}
	}
}

func mergeToolCalls(dst *[]toolCall, deltas []toolCallDelta) error {
	for _, d := range deltas {
		if d.Index < 0 {
			return fmt.Errorf("the model provider sent negative tool call index %d", d.Index)
		}
		for len(*dst) <= d.Index {
			*dst = append(*dst, toolCall{Type: "function"})
		}
		tc := &(*dst)[d.Index]
		if d.ID != "" {
			tc.ID = d.ID
		}
		if d.Type != "" {
			tc.Type = d.Type
		}
		tc.Function.Name += d.Function.Name
		tc.Function.Arguments += d.Function.Arguments
	}
	return nil
}

// nextData returns the data of the next data: line of the stream; a stream that ends first is errStreamEnded.
func nextData(lines *bufio.Reader) (string, error) {
	for {
		line, err := lines.ReadString('\n')
		switch {
		case errors.Is(err, io.EOF) && line == "":
			return "", errStreamEnded
		case err != nil && !errors.Is(err, io.EOF):
			return "", err
		}
		if data, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "data:"); ok {
			return strings.TrimPrefix(data, " "), nil
		}
	}
}

// completionResponse is the model's message of a call, made up of the chunks of its stream.
type completionResponse struct {
	Choices []choice
	// Usage is nil when the stream reports no usage.
	Usage *usage
}

type choice struct {
	Message      written
	FinishReason string
}

// written is the model's message: its reasoning, empty when it did not think, its text, and any tool calls it requested.
type written struct {
	Content          string
	ReasoningContent string
	ToolCalls        []toolCall
}

// message returns the model's message: a reasoning part when it thought, then a text part when it wrote any.
func (w written) message() dialog.Message {
	m := dialog.Message{Role: dialog.Assistant}
	if w.ReasoningContent != "" {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Reasoning, Content: w.ReasoningContent})
	}
	if w.Content != "" {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Text, Content: w.Content})
	}
	return m
}

// usage is the usage of a call; PromptTokensDetails.CachedTokens is the part of PromptTokens the provider read from its
// prompt cache, zero when it sends none.
type usage struct {
	PromptTokens        int64 `json:"prompt_tokens"`
	CompletionTokens    int64 `json:"completion_tokens"`
	PromptTokensDetails struct {
		CachedTokens int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

// reply returns the model's message, or the error its finish reason, its empty text or its missing usage names.
func (r completionResponse) reply() (engine.Reply, error) {
	if len(r.Choices) == 0 {
		return engine.Reply{}, engine.ErrNoText
	}
	choice := r.Choices[0]
	switch choice.FinishReason {
	case "stop":
	case "length":
		return engine.Reply{}, engine.ErrCutOff
	case "content_filter":
		return engine.Reply{}, engine.ErrRefused
	case "tool_calls":
		return engine.Reply{}, engine.ErrToolRejected
	default:
		return engine.Reply{}, fmt.Errorf("the model call ended early: %s.", choice.FinishReason) //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	}
	if choice.Message.Content == "" {
		return engine.Reply{}, engine.ErrNoText
	}
	if r.Usage == nil {
		return engine.Reply{}, engine.ErrNoUsage
	}
	return engine.Reply{
		Message: choice.Message.message(),
		Usage: dialog.Usage{
			InputTokens:          r.Usage.PromptTokens,
			OutputTokens:         r.Usage.CompletionTokens,
			CacheReadInputTokens: r.Usage.PromptTokensDetails.CachedTokens,
		},
	}, nil
}

// messages returns the messages of a call: the system text, the summary as a user message when there is one, and the
// text of every message of the request. Neighbouring messages of one role are joined into one, their texts separated
// by an empty line: a provider may refuse two in a row.
func messages(req engine.Request) []message {
	out := []message{{Role: "system", Content: req.System}}
	if req.Summary != "" {
		out = append(out, message{Role: string(dialog.User), Content: "<conversation_summary>\n" + req.Summary + "\n</conversation_summary>"})
	}
	for _, m := range req.Messages {
		if hasToolParts(m) {
			out = append(out, replayToolMessage(m)...)
			continue
		}
		last := &out[len(out)-1]
		if last.Role == string(m.Role) && len(last.ToolCalls) == 0 {
			last.Content += "\n\n" + m.Text()
			continue
		}
		out = append(out, message{Role: string(m.Role), Content: m.Text()})
	}
	return out
}

func hasToolParts(m dialog.Message) bool {
	if m.Role != dialog.Assistant {
		return false
	}
	return slices.ContainsFunc(m.Parts, func(p dialog.Part) bool {
		return p.Type == dialog.ToolCall || p.Type == dialog.ToolResponse
	})
}

func replayToolMessage(m dialog.Message) []message {
	var out []message
	var content, reasoning string
	var calls []toolCall
	flush := func() {
		out = append(out, message{
			Role:             string(dialog.Assistant),
			Content:          content,
			ReasoningContent: reasoning,
			ToolCalls:        calls,
		})
		content, reasoning, calls = "", "", nil
	}
	for _, p := range m.Parts {
		switch p.Type {
		case dialog.Reasoning:
			reasoning += p.Content
		case dialog.Text:
			content += p.Content
		case dialog.ToolCall:
			calls = append(calls, toolCall{
				ID:       p.ID,
				Type:     "function",
				Function: functionCall{Name: p.Name, Arguments: string(toolCallArgs(string(p.Arguments)))},
			})
		case dialog.ToolResponse:
			if len(calls) > 0 {
				flush()
			}
			out = append(out, message{Role: "tool", ToolCallID: p.ID, Content: p.Content})
		}
	}
	if len(calls) > 0 {
		flush()
	} else if content != "" {
		out = append(out, message{Role: string(dialog.Assistant), Content: content})
	}
	return out
}

// providerError is the body of a response other than 200.
type providerError struct {
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

// call sends a request with the key as the bearer token and gives the body of a 200 response to read. The status 401
// is engine.ErrSignedOut, 402 errBalance, and any other but 200 an error with the provider's message.
func call(ctx context.Context, client *http.Client, method, url, key string, body io.Reader, read func(io.Reader) error) (err error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	switch resp.StatusCode {
	case http.StatusOK:
		return read(resp.Body)
	case http.StatusUnauthorized:
		return engine.ErrSignedOut
	case http.StatusPaymentRequired:
		return errBalance
	}
	var failure providerError
	if err := json.NewDecoder(resp.Body).Decode(&failure); err != nil || failure.Error.Message == "" {
		failure.Error.Message = http.StatusText(resp.StatusCode)
	}
	return fmt.Errorf("the model provider answered %d: %s", resp.StatusCode, failure.Error.Message)
}

// models asks the provider for its models with the key, within the time limit; it is how a key is checked.
func models(ctx context.Context, cfg engine.Config, key string) error {
	check, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	err := call(check, &http.Client{Transport: cfg.Transport}, http.MethodGet, cfg.URL+"/models", key, http.NoBody, func(body io.Reader) error {
		var list struct{}
		return json.NewDecoder(body).Decode(&list)
	})
	if err != nil && check.Err() != nil && ctx.Err() == nil {
		return engine.ErrTimeout
	}
	return err
}

// SignedIn reports whether the provider accepts the kept key.
func SignedIn(ctx context.Context, cfg engine.Config) (bool, error) {
	key, ok, err := cfg.Credentials.Load(ctx)
	if err != nil || !ok {
		return false, err
	}
	err = models(ctx, cfg, key)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, engine.ErrSignedOut):
		return false, nil
	default:
		return false, err
	}
}

// keyQuestion is what the sign-in asks the owner.
const keyQuestion = "API key of the model provider"

// errKeyRefused ends an attempt whose key the provider refused.
var errKeyRefused = errors.New("the provider refused this key")

// Login asks the owner for the API key in the dialogue, checks it with GET <URL>/models, and keeps a key the provider
// accepts, within the dialogue's check. A refused key ends the attempt with errKeyRefused as an engine.RefusalError. The
// provider has no sign-in of its own, so the owner's terminal is not used.
func Login(ctx context.Context, cfg engine.Config, d engine.Dialogue, _ engine.Terminal) error {
	key, err := d.Ask(ctx, keyQuestion)
	if err != nil {
		return err
	}
	return d.Check(ctx, func(ctx context.Context) error {
		err := models(ctx, cfg, key)
		switch {
		case errors.Is(err, engine.ErrSignedOut):
			return engine.RefusalError{Err: errKeyRefused}
		case err != nil:
			return err
		}
		return cfg.Credentials.Save(ctx, key)
	})
}
