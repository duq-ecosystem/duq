package dialog

import (
	"encoding/json"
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

func TestTextIsTheTextPartsConcatenated(t *testing.T) {
	t.Parallel()
	if text := answer.Text(); text != "Done. All clear." {
		t.Errorf("Text() = %q; want %q", text, "Done. All clear.")
	}
}

func TestHasToolPartsIsWhetherAToolCallOrResponseIsThere(t *testing.T) {
	t.Parallel()
	if !answer.HasToolParts() {
		t.Error("HasToolParts() of a message with tool parts = false; want true")
	}
	if TextMessage(User, "hi").HasToolParts() {
		t.Error("HasToolParts() of a text message = true; want false")
	}
}
