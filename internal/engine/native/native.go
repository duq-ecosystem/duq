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
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// The texts of these errors are shown to the owner as sentences, so they end with a period.
var (
	errToolRejected = errors.New("the model tried to use a tool; tools are not available yet.") //nolint:staticcheck // ST1005: a sentence for the owner.
	errBalance      = errors.New("the model provider's balance is used up.")                    //nolint:staticcheck // ST1005: a sentence for the owner.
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
	body, err := json.Marshal(completionRequest{
		Model: e.cfg.Model, Messages: messages(req), Stream: true, StreamOptions: streamOptions{IncludeUsage: true},
	})
	if err != nil {
		return engine.Reply{}, err
	}
	var resp completionResponse
	err = call(ctx, e.client, http.MethodPost, e.cfg.URL+"/chat/completions", key, bytes.NewReader(body), func(body io.Reader) error {
		resp, err = readStream(body, req.Watch)
		return err
	})
	if err != nil {
		return engine.Reply{}, err
	}
	return resp.reply()
}

// message is one message of the chat completion protocol.
type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type completionRequest struct {
	Model         string        `json:"model"`
	Messages      []message     `json:"messages"`
	Stream        bool          `json:"stream"`
	StreamOptions streamOptions `json:"stream_options"`
}

// streamOptions asks for the usage of the call in the last chunk of the stream.
type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

// chunk is one event of the provider's stream: a piece of the model's message, or the usage of the call.
type chunk struct {
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *usage `json:"usage"`
}

// errStreamEnded is the error of a stream that ends before the provider has said it is done.
var errStreamEnded = errors.New("the model provider's stream ended early.") //nolint:staticcheck // ST1005: a sentence for the owner.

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
		if c.Choices[0].FinishReason != "" {
			got.FinishReason = c.Choices[0].FinishReason
		}
		if watch != nil {
			watch(got.Message.message())
		}
	}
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

// written is the model's message: its reasoning, empty when it did not think, and its text.
type written struct {
	Content          string
	ReasoningContent string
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
		return engine.Reply{}, errToolRejected
	default:
		return engine.Reply{}, fmt.Errorf("the model call ended early: %s.", choice.FinishReason) //nolint:staticcheck // ST1005: a sentence for the owner.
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
		last := &out[len(out)-1]
		if last.Role == string(m.Role) {
			last.Content += "\n\n" + m.Text()
			continue
		}
		out = append(out, message{Role: string(m.Role), Content: m.Text()})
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
// accepts, within the dialogue's check. A refused key ends the attempt with errKeyRefused as an engine.Refusal. The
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
			return engine.Refusal{Err: errKeyRefused}
		case err != nil:
			return err
		}
		return cfg.Credentials.Save(ctx, key)
	})
}
