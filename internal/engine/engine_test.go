package engine_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// Pipeline: The model's message is built by one function.
// Pipeline: A reply has its parts in the port's order.
func TestMessageHoldsTheReasoningThenTheToolPartsThenTheText(t *testing.T) {
	t.Parallel()
	reasoning := dialog.Part{Type: dialog.Reasoning, Content: "thinking"}
	text := dialog.Part{Type: dialog.Text, Content: "Hello."}
	call := dialog.Part{Type: dialog.ToolCall, ID: "1", Name: "read_note", Arguments: json.RawMessage(`{"path":"a"}`)}
	response := dialog.Part{Type: dialog.ToolResponse, ID: "1", Name: "read_note", Content: "hi"}
	for _, c := range []struct {
		name              string
		thought           bool
		reasoning, answer string
		toolParts         []dialog.Part
		want              []dialog.Part
	}{
		{name: "thought_and_text", thought: true, reasoning: "thinking", answer: "Hello.", want: []dialog.Part{reasoning, text}},
		{name: "no_thought", answer: "Hello.", want: []dialog.Part{text}},
		{name: "no_text", thought: true, reasoning: "thinking", want: []dialog.Part{reasoning}},
		{
			name: "thought_tool_parts_and_text", thought: true, reasoning: "thinking", answer: "Hello.",
			toolParts: []dialog.Part{call, response}, want: []dialog.Part{reasoning, call, response, text},
		},
		{
			name: "tool_parts_and_text", answer: "Hello.",
			toolParts: []dialog.Part{call, response}, want: []dialog.Part{call, response, text},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := engine.Message(c.thought, c.reasoning, c.answer, c.toolParts...)
			want := dialog.Message{Role: dialog.Assistant, Parts: c.want}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Message(%v, %q, %q, %+v) = %+v; want %+v", c.thought, c.reasoning, c.answer, c.toolParts, got, want)
			}
		})
	}
}
