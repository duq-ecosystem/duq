package native

import (
	"context"
	"encoding/base64"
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

// The text of this error is shown to the owner as sentences, so it ends with a period.
var errBalance = errors.New("the model provider's balance is used up.")

// contentPart is one multimodal element of an OpenAI-compatible chat message's content array.
type contentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
	File     *filePart `json:"file,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

type filePart struct {
	Filename string `json:"filename,omitempty"`
	FileData string `json:"file_data"`
}

// message is one message of the chat completion protocol. When Parts is non-empty it is marshaled as an array of
// multimodal content parts instead of a plain Content string.
type message struct {
	Role             string        `json:"role"`
	Content          string        `json:"content"`
	Parts            []contentPart `json:"-"`
	ReasoningContent string        `json:"reasoning_content,omitempty"`
	ToolCalls        []toolCall    `json:"tool_calls,omitempty"`
	ToolCallID       string        `json:"tool_call_id,omitempty"`
}

func (m message) MarshalJSON() ([]byte, error) {
	if len(m.Parts) == 0 {
		type plain message
		return json.Marshal(plain(m))
	}
	return json.Marshal(struct {
		Role             string        `json:"role"`
		Content          []contentPart `json:"content"`
		ReasoningContent string        `json:"reasoning_content,omitempty"`
		ToolCalls        []toolCall    `json:"tool_calls,omitempty"`
		ToolCallID       string        `json:"tool_call_id,omitempty"`
	}{
		Role:             m.Role,
		Content:          m.Parts,
		ReasoningContent: m.ReasoningContent,
		ToolCalls:        m.ToolCalls,
		ToolCallID:       m.ToolCallID,
	})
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
	toolCall
	Index int `json:"index"`
}

type completionRequest struct {
	Model           string           `json:"model"`
	ReasoningEffort string           `json:"reasoning_effort,omitempty"`
	Messages        []message        `json:"messages"`
	Tools           []toolDefinition `json:"tools,omitempty"`
	Stream          bool             `json:"stream"`
	// StreamOptions asks for the usage of the call in the last chunk of the stream.
	StreamOptions struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
}

func (r completionRequest) hasMedia() bool {
	for _, m := range r.Messages {
		for _, p := range m.Parts {
			if p.ImageURL != nil || p.File != nil {
				return true
			}
		}
	}
	return false
}

// chunk is one event of the provider's stream, a piece of the model's message or the usage of the call, and the
// model's message of a call that the events of its stream make up together. Usage is nil when the stream reports
// none, which complete refuses.
type chunk struct {
	Choices []struct {
		Delta        delta  `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *usage `json:"usage"`
}

// delta is the model's message, or a piece of it: its reasoning, its text and the tool calls it requested.
type delta struct {
	Content          string          `json:"content"`
	ReasoningContent string          `json:"reasoning_content"`
	Reasoning        string          `json:"reasoning"`
	ToolCalls        []toolCallDelta `json:"tool_calls"`
}

func (d delta) reasoningText() string {
	if d.ReasoningContent != "" {
		return d.ReasoningContent
	}
	return d.Reasoning
}

// usage is the usage of a call; PromptTokensDetails.CachedTokens is the part of PromptTokens read from the prompt
// cache, cache writes are read from top-level cache_creation_input_tokens, prompt_tokens_details.cache_creation_input_tokens,
// or OpenRouter's prompt_tokens_details.cache_write_tokens, and CompletionTokensDetails.ReasoningTokens is the reasoning
// subset of CompletionTokens.
type usage struct {
	PromptTokens             int64 `json:"prompt_tokens"`
	CompletionTokens         int64 `json:"completion_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	PromptTokensDetails      struct {
		CachedTokens             int64 `json:"cached_tokens"`
		CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
		CacheWriteTokens         int64 `json:"cache_write_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionTokensDetails struct {
		ReasoningTokens int64 `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

// dialog returns the token counts of the usage, or dialog.UsageUnavailable when u is nil.
func (u *usage) dialog() dialog.Usage {
	if u == nil {
		return dialog.Usage{UsageState: dialog.UsageUnavailable}
	}
	cacheWrite := u.CacheCreationInputTokens
	if cacheWrite == 0 {
		cacheWrite = u.PromptTokensDetails.CacheCreationInputTokens
	}
	if cacheWrite == 0 {
		cacheWrite = u.PromptTokensDetails.CacheWriteTokens
	}
	cacheRead := u.PromptTokensDetails.CachedTokens
	// Trade-off: avoids double-counting inclusive prompt_tokens (OpenAI/OpenRouter), though uncached tokens cannot be inferred if an Anthropic-style proxy sends strictly uncached prompt_tokens smaller than cacheRead+cacheWrite.
	input := max(u.PromptTokens, cacheRead+cacheWrite)
	return dialog.Usage{
		InputTokens:              input,
		OutputTokens:             u.CompletionTokens,
		CacheReadInputTokens:     cacheRead,
		CacheCreationInputTokens: cacheWrite,
		ReasoningOutputTokens:    u.CompletionTokensDetails.ReasoningTokens,
	}
}

// messages returns the messages of a call: the system text, the summary as a user message when there is one, and the
// text of every message of the request. Neighbouring messages of one role are joined into one, their texts separated
// by an empty line: a provider may refuse two in a row.
func messages(req engine.Request) []message {
	out := []message{{Role: "system", Content: req.System}}
	if req.Summary != "" {
		out = append(out, message{Role: string(dialog.User), Content: req.Summary})
	}
	for _, m := range req.Messages {
		if m.Role == dialog.Assistant && m.HasToolParts() {
			out = append(out, replayToolMessage(m)...)
			continue
		}
		converted := toWireMessage(m)
		last := &out[len(out)-1]
		if last.Role == converted.Role && len(last.ToolCalls) == 0 && len(last.Parts) == 0 && len(converted.Parts) == 0 {
			last.Content += "\n\n" + converted.Content
			continue
		}
		out = append(out, converted)
	}
	return out
}

func toWireMessage(m dialog.Message) message {
	if !m.HasBlobs() {
		return message{Role: string(m.Role), Content: m.Text()}
	}
	var parts []contentPart
	var textBuf strings.Builder
	flushText := func() {
		if textBuf.Len() > 0 {
			parts = append(parts, contentPart{Type: "text", Text: textBuf.String()})
			textBuf.Reset()
		}
	}
	appendText := func(s string) {
		if s == "" {
			return
		}
		if textBuf.Len() > 0 {
			textBuf.WriteString("\n\n")
		}
		textBuf.WriteString(s)
	}
	hasNative := false
	for _, p := range m.Parts {
		switch p.Type {
		case dialog.Text:
			appendText(p.Content)
		case dialog.Blob:
			if cp, ok := blobContentPart(p); ok {
				flushText()
				hasNative = true
				parts = append(parts, cp)
			} else {
				appendText(p.InlineText())
			}
		case dialog.Reasoning, dialog.ToolCall, dialog.ToolResponse:
		}
	}
	if !hasNative {
		return message{Role: string(m.Role), Content: textBuf.String()}
	}
	flushText()
	return message{Role: string(m.Role), Parts: parts}
}

func blobContentPart(p dialog.Part) (contentPart, bool) {
	switch {
	case p.IsImage():
		dataURI := "data:" + p.MimeType + ";base64," + base64.StdEncoding.EncodeToString(p.Data)
		return contentPart{Type: "image_url", ImageURL: &imageURL{URL: dataURI}}, true
	case p.IsPDF():
		dataURI := "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(p.Data)
		return contentPart{Type: "file", File: &filePart{Filename: p.Name, FileData: dataURI}}, true
	default:
		return contentPart{}, false
	}
}

// errorMark is the line the content of a tool's response that is an error begins with: the chat completion protocol
// has no field that tells the model a tool failed.
const errorMark = "[tool error]\n"

// toolMessage returns the provider's message of res, the response to the tool call id: the one a step sends after the
// call and replays of the history alike.
func toolMessage(id string, res tools.Result) message {
	if res.IsError {
		res.Content = errorMark + res.Content
	}
	return message{Role: "tool", ToolCallID: id, Content: res.Content}
}

func toolImageParts(toolName, callID string, blobs []tools.Blob) []contentPart {
	var parts []contentPart
	for _, b := range blobs {
		mime, ok := b.ImageMime()
		if !ok {
			continue
		}
		dataURI := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b.Data)
		parts = append(parts,
			contentPart{Type: "text", Text: fmt.Sprintf("[tool image from %s (call %s)]", toolName, callID)},
			contentPart{Type: "image_url", ImageURL: &imageURL{URL: dataURI}},
		)
	}
	return parts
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
				Function: functionCall{Name: p.Name, Arguments: string(tools.Arguments(string(p.Arguments)))},
			})
		case dialog.ToolResponse:
			if len(calls) > 0 {
				flush()
			}
			out = append(out, toolMessage(p.ID, tools.Result{Content: p.Content, IsError: p.IsError}))
		case dialog.Blob:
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

// statusError is a non-200 HTTP refusal from the model provider other than 401 and 402.
type statusError struct {
	code    int
	message string
}

func (e statusError) Error() string {
	return fmt.Sprintf("the model provider answered %d: %s", e.code, e.message)
}

// mediaUnsupportedError marks an HTTP 400/415/422 refusal on a request carrying image or file parts as
// engine.ErrMediaUnsupported while preserving the provider refusal text.
type mediaUnsupportedError struct {
	err statusError
}

func (e mediaUnsupportedError) Error() string {
	return e.err.Error()
}

func (e mediaUnsupportedError) Unwrap() []error {
	return []error{e.err, engine.ErrMediaUnsupported}
}

func isMediaRejectionStatus(code int) bool {
	return code == http.StatusBadRequest ||
		code == http.StatusUnsupportedMediaType ||
		code == http.StatusUnprocessableEntity
}

// do sends r and gives the body of a 200 response to read. The status 401 is engine.ErrSignedOut, 402 errBalance, and
// any other but 200 an error with the provider's message, or with the text of the status when the body holds none.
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
	failure := providerError{}
	if json.NewDecoder(resp.Body).Decode(&failure) != nil || failure.Error.Message == "" {
		failure.Error.Message = http.StatusText(resp.StatusCode)
	}
	return statusError{code: resp.StatusCode, message: failure.Error.Message}
}
