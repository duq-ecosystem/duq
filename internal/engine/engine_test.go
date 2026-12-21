package engine_test

import (
	"reflect"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// Pipeline: The model's message is built by one function.
func TestMessageHoldsTheReasoningThenTheText(t *testing.T) {
	t.Parallel()
	reasoning := dialog.Part{Type: dialog.Reasoning, Content: "thinking"}
	text := dialog.Part{Type: dialog.Text, Content: "Hello."}
	for _, c := range []struct {
		name              string
		thought           bool
		reasoning, answer string
		want              []dialog.Part
	}{
		{"a thought and a text", true, "thinking", "Hello.", []dialog.Part{reasoning, text}},
		{"no thought", false, "", "Hello.", []dialog.Part{text}},
		{"no text", true, "thinking", "", []dialog.Part{reasoning}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := engine.Message(c.thought, c.reasoning, c.answer)
			want := dialog.Message{Role: dialog.Assistant, Parts: c.want}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("Message(%v, %q, %q) = %+v, want %+v", c.thought, c.reasoning, c.answer, got, want)
			}
		})
	}
}
