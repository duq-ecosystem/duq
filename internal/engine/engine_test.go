package engine_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestErrorsAreTheEightErrorsACallEndsWith(t *testing.T) {
	t.Parallel()
	want := []error{
		engine.ErrSignedOut, engine.ErrNoText, engine.ErrCutOff, engine.ErrRefused, engine.ErrTimeout, engine.ErrNoUsage,
		engine.ErrToolRejected, engine.ErrClosed,
	}
	if got := engine.Errors(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Errors = %v, want %v", got, want)
	}
}

func TestSummaryIsTheBlockOfAConversationsSummary(t *testing.T) {
	t.Parallel()
	if got, want := engine.Summary("Earlier."), "<conversation_summary>\nEarlier.\n</conversation_summary>"; got != want {
		t.Fatalf("Summary = %q, want %q", got, want)
	}
}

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
		{"a thought and a text", true, "thinking", "Hello.", nil, []dialog.Part{reasoning, text}},
		{"no thought", false, "", "Hello.", nil, []dialog.Part{text}},
		{"no text", true, "thinking", "", nil, []dialog.Part{reasoning}},
		{"a thought, tool parts and a text", true, "thinking", "Hello.", []dialog.Part{call, response}, []dialog.Part{reasoning, call, response, text}},
		{"tool parts and a text", false, "", "Hello.", []dialog.Part{call, response}, []dialog.Part{call, response, text}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := engine.Message(c.thought, c.reasoning, c.answer, c.toolParts...)
			want := dialog.Message{Role: dialog.Assistant, Parts: c.want}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Message(%v, %q, %q, %+v) = %+v, want %+v", c.thought, c.reasoning, c.answer, c.toolParts, got, want)
			}
		})
	}
}
