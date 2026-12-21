package native

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// The text of this error is shown to the owner as sentences, so it ends with a period.
var errBalance = errors.New("the model provider's balance is used up.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.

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

// reply returns the model's message after toolParts, with its usage added to total, or the error its finish reason, its
// empty text or its missing usage names.
func (r completionResponse) reply(total dialog.Usage, toolParts []dialog.Part) (engine.Reply, error) {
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
	default:
		return engine.Reply{}, fmt.Errorf("the model call ended early: %s.", choice.FinishReason) //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.
	}
	if choice.Message.Content == "" {
		return engine.Reply{}, engine.ErrNoText
	}
	if r.Usage == nil {
		return engine.Reply{}, engine.ErrNoUsage
	}
	message := choice.Message.message()
	message.Parts = slices.Concat(toolParts, message.Parts)
	return engine.Reply{Message: message, Usage: addUsage(total, r.Usage)}, nil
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

// request is one request to the provider, made with the key as the bearer token.
type request struct {
	method, url, key string
	body             io.Reader
}

// do sends r and gives the body of a 200 response to read. The status 401 is engine.ErrSignedOut, 402 errBalance, and
// any other but 200 an error with the provider's message.
func do(ctx context.Context, client *http.Client, r request, read func(io.Reader) error) (err error) {
	req, err := http.NewRequestWithContext(ctx, r.method, r.url, r.body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.key)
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
