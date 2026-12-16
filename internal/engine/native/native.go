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
	"os"
	"strings"

	"golang.org/x/term"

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
	key, ok, err := e.cfg.Credentials.Load(ctx)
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
	// Usage is nil when the response reports no usage.
	Usage *struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
	} `json:"usage"`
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

// Login asks for the API key until the provider accepts one, and keeps it. An empty answer is asked again without
// asking the provider.
func Login(ctx context.Context, cfg engine.Config, stdio engine.Stdio) error {
	read := lineReader(stdio.In, stdio.Out, "API key of the model provider: ")
	for {
		key, err := read()
		if err != nil {
			return err
		}
		if key == "" {
			continue
		}
		err = models(ctx, cfg, key)
		switch {
		case err == nil:
			return cfg.Credentials.Save(ctx, key)
		case !errors.Is(err, engine.ErrSignedOut):
			return err
		}
		if _, err := fmt.Fprintln(stdio.Out, "The provider refused this key."); err != nil {
			return err
		}
	}
}

// errNoKey is the error of a question about the key that got no answer.
var errNoKey = errors.New("no API key was entered")

// lineReader returns what shows the prompt and reads one line of in without the spaces around it, on a terminal by
// terminalReader.
func lineReader(in io.Reader, out io.Writer, prompt string) func() (string, error) {
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		return terminalReader(f, out, prompt)
	}
	lines := bufio.NewReader(in)
	return func() (string, error) {
		if _, err := fmt.Fprint(out, prompt); err != nil {
			return "", err
		}
		line, err := lines.ReadString('\n')
		if errors.Is(err, io.EOF) && line == "" {
			return "", errNoKey
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		return strings.TrimSpace(line), nil
	}
}

// terminalReader returns what shows the prompt and reads one line of the terminal f without the spaces around it. The
// line is edited by golang.org/x/term's Terminal in bracketed paste mode: what is typed or pasted is shown, a paste
// arrives without its markers, a control key that is not an edit, such as Ctrl+V, adds nothing, and Ctrl-C ends the
// line, as Enter does, and the read with engine.ErrInterrupted. One Terminal reads every line, so that what it has
// read past a line is the start of the next one.
func terminalReader(f *os.File, out io.Writer, prompt string) func() (string, error) {
	t := term.NewTerminal(struct {
		io.Reader
		io.Writer
	}{keyboard{f}, out}, prompt)
	return func() (line string, err error) {
		state, err := term.MakeRaw(int(f.Fd()))
		if err != nil {
			return "", err
		}
		defer func() { err = errors.Join(err, term.Restore(int(f.Fd()), state)) }()
		t.SetBracketedPasteMode(true)
		defer t.SetBracketedPasteMode(false)
		line, err = t.ReadLine()
		switch {
		case errors.Is(err, io.EOF):
			return "", errNoKey
		case errors.Is(err, engine.ErrInterrupted):
			_, shown := io.WriteString(out, "\r\n")
			return "", errors.Join(err, shown)
		case err != nil && !errors.Is(err, term.ErrPasteIndicator):
			return "", err
		}
		return strings.TrimSpace(line), nil
	}
}

// ctrlC is the byte Ctrl-C sends on a terminal in raw mode.
const ctrlC = 0x03

// keyboard is the input of a terminal in raw mode, where Ctrl-C arrives as the byte ctrlC instead of SIGINT. Terminal
// reports that byte as io.EOF, the same as Ctrl-D on an empty line; keyboard ends its input at the byte with
// engine.ErrInterrupted instead, so that the two are told apart.
type keyboard struct {
	in io.Reader
}

func (k keyboard) Read(p []byte) (int, error) {
	n, err := k.in.Read(p)
	if i := bytes.IndexByte(p[:n], ctrlC); i >= 0 {
		return i, engine.ErrInterrupted
	}
	return n, err
}
