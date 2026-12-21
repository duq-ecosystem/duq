// Package transcript is the text of a conversation's history that an engine with sessions gives its runtime.
package transcript

import (
	"fmt"
	"slices"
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
		out = append(out, "<conversation_summary>\n"+req.Summary+"\n</conversation_summary>")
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

func formatHistoryMessage(m dialog.Message) string {
	hasTools := slices.ContainsFunc(m.Parts, func(p dialog.Part) bool {
		return p.Type == dialog.ToolCall || p.Type == dialog.ToolResponse
	})
	if !hasTools {
		return m.Text()
	}
	var b strings.Builder
	prevWasTool := false
	for _, p := range m.Parts {
		if p.Type == dialog.Text {
			if p.Content == "" {
				continue
			}
			if prevWasTool {
				b.WriteByte('\n')
			}
			b.WriteString(p.Content)
			prevWasTool = false
			continue
		}
		if writeToolPart(&b, p) {
			prevWasTool = true
		}
	}
	return b.String()
}

func writeToolPart(b *strings.Builder, p dialog.Part) bool {
	if p.Type != dialog.ToolCall && p.Type != dialog.ToolResponse {
		return false
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	if p.Type == dialog.ToolCall {
		fmt.Fprintf(b, "<tool_call id=%q name=%q>%s</tool_call>", p.ID, p.Name, p.Arguments)
		return true
	}
	if p.IsError {
		fmt.Fprintf(b, "<tool_call_response id=%q name=%q is_error=\"true\">%s</tool_call_response>", p.ID, p.Name, p.Content)
		return true
	}
	fmt.Fprintf(b, "<tool_call_response id=%q name=%q>%s</tool_call_response>", p.ID, p.Name, p.Content)
	return true
}
