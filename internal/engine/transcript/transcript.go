// Package transcript is the text of a conversation's history that an engine with sessions gives its runtime.
package transcript

import (
	"fmt"
	"html"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// Prompt returns the text an engine with sessions gives its runtime for the request: the texts of the messages after
// the last assistant message, preceded, in a fresh session, that is one that holds none of the earlier messages, by a
// summary block when there is a summary and a history block of the earlier messages when there are any, each apart
// from the next by an empty line: a runtime reads the texts of one prompt as one text. Every text and attribute of the
// history is escaped, so that no message closes its element.
func Prompt(req engine.Request, fresh bool) string {
	messages := req.Messages
	tail := len(messages)
	for tail > 0 && messages[tail-1].Role != dialog.Assistant {
		tail--
	}
	var out []string
	if fresh && req.Summary != "" {
		out = append(out, req.Summary)
	}
	if fresh && tail > 0 {
		var h strings.Builder
		h.WriteString("<conversation_history>\n")
		for _, m := range messages[:tail] {
			fmt.Fprintf(&h, "<message role=\"%s\">%s</message>\n", html.EscapeString(string(m.Role)), formatHistoryMessage(m))
		}
		h.WriteString("</conversation_history>")
		out = append(out, h.String())
	}
	for _, m := range messages[tail:] {
		if text := formatCurrentMessage(m); text != "" {
			out = append(out, text)
		}
	}
	return strings.Join(out, "\n\n")
}

// Blobs returns the native binary attachments (images and PDFs) from the current-turn messages of req, in order.
func Blobs(req engine.Request) []dialog.Part {
	messages := req.Messages
	tail := len(messages)
	for tail > 0 && messages[tail-1].Role != dialog.Assistant {
		tail--
	}
	var blobs []dialog.Part
	for _, m := range messages[tail:] {
		for _, p := range m.Parts {
			if p.IsImage() || p.IsPDF() {
				blobs = append(blobs, p)
			}
		}
	}
	return blobs
}

// formatCurrentMessage returns the text of a current-turn message, including inline text for UTF-8 text files and
// placeholders for non-native binary attachments. Native images and PDFs are delivered via Blobs.
func formatCurrentMessage(m dialog.Message) string {
	var parts []string
	if text := m.Text(); text != "" {
		parts = append(parts, text)
	}
	for _, p := range m.Parts {
		if p.Type == dialog.Blob && !p.IsImage() && !p.IsPDF() {
			parts = append(parts, p.InlineText())
		}
	}
	return strings.Join(parts, "\n\n")
}

// formatHistoryMessage returns the text of a message of the history: its text parts, and its tool parts each on a
// line of its own; its reasoning is left out.
func formatHistoryMessage(m dialog.Message) string {
	var b strings.Builder
	prevWasTool := false
	for _, p := range m.Parts {
		switch p.Type {
		case dialog.Text:
			if p.Content == "" {
				continue
			}
			if prevWasTool {
				b.WriteByte('\n')
			}
			b.WriteString(html.EscapeString(p.Content))
			prevWasTool = false
		case dialog.ToolCall:
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "<tool_call id=\"%s\" name=\"%s\">%s</tool_call>", html.EscapeString(p.ID), html.EscapeString(p.Name), html.EscapeString(string(p.Arguments)))
			prevWasTool = true
		case dialog.ToolResponse:
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "<tool_call_response id=\"%s\" name=\"%s\"%s>%s</tool_call_response>", html.EscapeString(p.ID), html.EscapeString(p.Name), errorMark(p), html.EscapeString(p.Content))
			prevWasTool = true
		case dialog.Blob:
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "<attachment name=\"%s\" mime_type=\"%s\" bytes=\"%d\"/>", html.EscapeString(p.Name), html.EscapeString(p.MimeType), len(p.Data))
			prevWasTool = true
		case dialog.Reasoning:
		}
	}
	return b.String()
}

// errorMark returns the attribute of a tool response that is an error.
func errorMark(p dialog.Part) string {
	if p.IsError {
		return ` is_error="true"`
	}
	return ""
}
