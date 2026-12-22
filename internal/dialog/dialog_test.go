package dialog_test

import (
	"encoding/json"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// answer is a message with a part of every type.
var answer = dialog.Message{
	Role: dialog.Assistant,
	Parts: []dialog.Part{
		{Type: dialog.Reasoning, Content: "Checking the note first."},
		{Type: dialog.ToolCall, ID: "call-1", Name: "read_note", Arguments: json.RawMessage(`{"path":"daily.md"}`)},
		{Type: dialog.ToolResponse, ID: "call-1", Name: "read_note", Content: "note missing", IsError: true},
		{Type: dialog.Text, Content: "Done. "},
		{Type: dialog.Text, Content: "All clear."},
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
	if dialog.TextMessage(dialog.User, "hi").HasToolParts() {
		t.Error("HasToolParts() of a text message = true; want false")
	}
}
