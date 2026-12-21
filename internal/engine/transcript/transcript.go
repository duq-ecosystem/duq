// Package transcript is the text of a conversation's history that an engine with sessions gives its runtime.
package transcript

import (
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// Prompt returns the texts an engine with sessions gives its runtime for the request: one text per message after the
// last assistant message, preceded, in a fresh session, that is one that holds none of the earlier messages, by a
// summary block when there is a summary and a history block of the earlier messages when there are any.
func Prompt(req engine.Request, fresh bool) []string {
	messages := req.Messages
	tail := len(messages)
	for tail > 0 && messages[tail-1].Role != dialog.Assistant {
		tail--
	}
	var out []string
	if fresh && req.Summary != "" {
		out = append(out, engine.Summary(req.Summary))
	}
	if fresh && tail > 0 {
		var h strings.Builder
		h.WriteString("<conversation_history>\n")
		for _, m := range messages[:tail] {
			fmt.Fprintf(&h, "<message role=%q>%s</message>\n", m.Role, formatHistoryMessage(m))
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
			b.WriteString(p.Content)
			prevWasTool = false
		case dialog.ToolCall:
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "<tool_call id=%q name=%q>%s</tool_call>", p.ID, p.Name, p.Arguments)
			prevWasTool = true
		case dialog.ToolResponse:
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "<tool_call_response id=%q name=%q%s>%s</tool_call_response>", p.ID, p.Name, errorMark(p), p.Content)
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
