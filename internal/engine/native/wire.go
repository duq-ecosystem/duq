package native

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	engnative "github.com/duq-ecosystem/engine/native"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/step"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type (
	contentPart        = engnative.ContentPart
	imageURL           = engnative.ImageURL
	filePart           = engnative.FilePart
	message            = engnative.Message
	toolDefinition     = engnative.ToolDefinition
	functionDefinition = engnative.FunctionDefinition
	toolCall           = engnative.ToolCall
	functionCall       = engnative.FunctionCall
	toolCallDelta      = engnative.ToolCallDelta
	completionRequest  = engnative.CompletionRequest
	chunk              = engnative.Chunk
	delta              = engnative.Delta
	statusError        = engnative.StatusError
)

// The text of this error is shown to the owner as sentences, so it ends with a period.
var errBalance = engnative.ErrBalanceExhausted

func dialogUsage(u *engnative.APIUsage) dialog.Usage {
	if u == nil {
		return dialog.Usage{UsageState: dialog.UsageUnavailable}
	}
	eu := u.ToUsage()
	return dialog.Usage{
		InputTokens:              eu.InputTokens,
		OutputTokens:             eu.OutputTokens,
		CacheReadInputTokens:     eu.CacheReadTokens,
		CacheCreationInputTokens: eu.CacheWriteTokens,
		ReasoningOutputTokens:    eu.ThoughtTokens,
	}
}

func readStream(body io.Reader, written *step.Written) (chunk, error) {
	return engnative.ReadStream(body, written.Reasoning, written.Text)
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

// request is one request to the provider, made with the key as the bearer token.
type request struct {
	method, url, key string
	body             io.Reader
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
	return engnative.IsMediaRejectionStatus(code)
}

// do sends r via github.com/duq-ecosystem/engine/native.Do, translating HTTP 401 into engine.ErrSignedOut.
func do(ctx context.Context, client *http.Client, r request, read func(io.Reader) error) error {
	err := engnative.Do(ctx, client, engnative.HTTPRequest{
		Method: r.method,
		URL:    r.url,
		Key:    r.key,
		Body:   r.body,
	}, read)
	if errors.Is(err, engnative.ErrUnauthorized) {
		return engine.ErrSignedOut
	}
	return err
}
