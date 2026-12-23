package dialog

import (
	"encoding/json"
	"reflect"
	"testing"
)

// answer is a message with a part of every type.
var answer = Message{
	Role: Assistant,
	Parts: []Part{
		{Type: Reasoning, Content: "Checking the note first."},
		{Type: ToolCall, ID: "call-1", Name: "read_note", Arguments: json.RawMessage(`{"path":"daily.md"}`)},
		{Type: ToolResponse, ID: "call-1", Name: "read_note", Content: "note missing", IsError: true},
		{Type: Text, Content: "Done. "},
		{Type: Text, Content: "All clear."},
	},
}

// Pipeline: Message parts carry tool calls and tool responses.
func TestTextIsTheTextPartsConcatenated(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(answer)
	if err != nil {
		t.Fatalf("json.Marshal(answer) = %v; want nil", err)
	}
	var got Message
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("json.Unmarshal(raw) = %v; want nil", err)
	}
	if !reflect.DeepEqual(got, answer) {
		t.Errorf("JSON round-trip = %+v; want %+v", got, answer)
	}
	if text := got.Text(); text != "Done. All clear." {
		t.Errorf("Text() = %q; want %q", text, "Done. All clear.")
	}
}

// Pipeline: A message with a tool part says so.
func TestHasToolPartsIsWhetherAToolCallOrResponseIsThere(t *testing.T) {
	t.Parallel()
	if !answer.HasToolParts() {
		t.Error("HasToolParts() of a message with tool parts = false; want true")
	}
	if TextMessage(User, "hi").HasToolParts() {
		t.Error("HasToolParts() of a text message = true; want false")
	}
}
