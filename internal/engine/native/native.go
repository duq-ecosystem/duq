// Package native is Duq's own engine adapter: it calls a model by the chat completion protocol of its provider, one
// POST <URL>/chat/completions per step with the whole context, and keeps no session. Its sign-in is the provider's API
// key, kept in the file key of the engine's directory.
package native

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// keyFile is the name of the file of the API key in the engine's directory.
const keyFile = "key"

// The texts of these errors are shown to the owner as sentences, so they end with a period.
var (
	errToolRejected = errors.New("the model tried to use a tool; tools are not available yet.") //nolint:staticcheck // ST1005: a sentence for the owner.
	errBalance      = errors.New("the model provider's balance is used up.")                    //nolint:staticcheck // ST1005: a sentence for the owner.
)

// Adapter returns the adapter of the native engine, set up for DeepSeek.
func Adapter() engine.Adapter {
	return engine.Adapter{
		New:      New,
		Login:    Login,
		SignedIn: SignedIn,
		Setup: engine.Setup{
			Model: "deepseek-flash",
			URL:   "https://api.deepseek.com",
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
	return &Engine{cfg: cfg, client: &http.Client{}}, nil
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
	key, ok, err := readKey(e.cfg.Dir)
	switch {
	case err != nil:
		return engine.Reply{}, err
	case !ok:
		return engine.Reply{}, engine.ErrSignedOut
	}
	body, err := json.Marshal(completionRequest{Model: e.cfg.Model, Messages: messages(req), Stream: false})
	if err != nil {
		return engine.Reply{}, err
	}
	var resp completionResponse
	if err := call(ctx, e.client, http.MethodPost, e.cfg.URL+"/chat/completions", key, bytes.NewReader(body), &resp); err != nil {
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
	Model    string    `json:"model"`
	Messages []message `json:"messages"`
	Stream   bool      `json:"stream"`
}

type completionResponse struct {
	Choices []struct {
		Message struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
	} `json:"usage"`
}

// reply returns the model's message, or the error its finish reason or its empty text names.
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
	reply := engine.Reply{
		Message: dialog.Message{Role: dialog.Assistant},
		Usage:   dialog.Usage{InputTokens: r.Usage.PromptTokens, OutputTokens: r.Usage.CompletionTokens},
	}
	if choice.Message.ReasoningContent != "" {
		reply.Message.Parts = append(reply.Message.Parts, dialog.Part{Type: dialog.Reasoning, Content: choice.Message.ReasoningContent})
	}
	reply.Message.Parts = append(reply.Message.Parts, dialog.Part{Type: dialog.Text, Content: choice.Message.Content})
	return reply, nil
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

// call sends a request with the key as the bearer token and decodes the body of a 200 response into out. The status
// 401 is engine.ErrSignedOut, 402 errBalance, and any other but 200 an error with the provider's message.
func call(ctx context.Context, client *http.Client, method, url, key string, body io.Reader, out any) (err error) {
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
		return json.NewDecoder(resp.Body).Decode(out)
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
	var list struct{}
	err := call(check, http.DefaultClient, http.MethodGet, cfg.URL+"/models", key, http.NoBody, &list)
	if err != nil && check.Err() != nil && ctx.Err() == nil {
		return engine.ErrTimeout
	}
	return err
}

// readKey returns the kept key and whether there is one.
func readKey(dir string) (string, bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, keyFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	return string(data), true, nil
}

// SignedIn reports whether the provider accepts the kept key.
func SignedIn(ctx context.Context, cfg engine.Config) (bool, error) {
	key, ok, err := readKey(cfg.Dir)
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

// Login asks for the API key until the provider accepts one, and keeps it in the engine's directory, readable by its
// owner only.
func Login(ctx context.Context, cfg engine.Config, stdio engine.Stdio) error {
	read := lineReader(stdio.In, stdio.Out)
	for {
		if _, err := fmt.Fprint(stdio.Out, "API key of the model provider: "); err != nil {
			return err
		}
		key, err := read()
		if err != nil {
			return err
		}
		err = models(ctx, cfg, key)
		switch {
		case err == nil:
			return keep(cfg.Dir, key)
		case !errors.Is(err, engine.ErrSignedOut):
			return err
		}
		if _, err := fmt.Fprintln(stdio.Out, "The provider refused this key."); err != nil {
			return err
		}
	}
}

// lineReader returns what reads one line of in without the spaces around it: without echo when in is a terminal.
func lineReader(in io.Reader, out io.Writer) func() (string, error) {
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		return func() (string, error) {
			line, err := term.ReadPassword(int(f.Fd()))
			if err != nil {
				return "", err
			}
			_, err = fmt.Fprintln(out)
			return strings.TrimSpace(string(line)), err
		}
	}
	lines := bufio.NewReader(in)
	return func() (string, error) {
		line, err := lines.ReadString('\n')
		if errors.Is(err, io.EOF) && line == "" {
			return "", errors.New("no API key was entered")
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		return strings.TrimSpace(line), nil
	}
}

// keep writes the key to the file key of dir with the mode 0600, by renaming a written temporary file over it.
func keep(dir, key string) error {
	f, err := os.CreateTemp(dir, keyFile+".*")
	if err != nil {
		return err
	}
	_, err = f.WriteString(key)
	err = errors.Join(err, f.Chmod(0o600), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(dir, keyFile))
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}
