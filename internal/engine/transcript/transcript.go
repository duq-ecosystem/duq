// Package transcript is the text of a conversation's history that an engine with sessions gives its runtime.
package transcript

import (
	"fmt"
	"html"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// Prompt returns the texts an engine with sessions gives its runtime for the request: one text per message after the
// last assistant message, preceded, in a fresh session, that is one that holds none of the earlier messages, by a
// summary block when there is a summary and a history block of the earlier messages when there are any. Every text and
// attribute of the history is escaped, so that no message closes its element.
func Prompt(req engine.Request, fresh bool) []string {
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
		out = append(out, m.Text())
	}
	return out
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
