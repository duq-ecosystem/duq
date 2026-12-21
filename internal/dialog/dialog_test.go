package dialog_test

import (
	"encoding/json"
	"reflect"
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

func TestTextMessageIsOneTextPart(t *testing.T) {
	t.Parallel()
	want := dialog.Message{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "hi"}}}
	if got := dialog.TextMessage(dialog.User, "hi"); !reflect.DeepEqual(got, want) {
		t.Errorf("TextMessage(User, hi) = %+v; want %+v", got, want)
	}
}

func TestAMessageIsStoredWithoutItsEmptyFields(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(answer)
	want := `{"role":"assistant","parts":[{"type":"reasoning","content":"Checking the note first."},` +
		`{"type":"tool_call","id":"call-1","name":"read_note","arguments":{"path":"daily.md"}},` +
		`{"type":"tool_call_response","content":"note missing","id":"call-1","name":"read_note","is_error":true},` +
		`{"type":"text","content":"Done. "},{"type":"text","content":"All clear."}]}`
	if err != nil || string(raw) != want {
		t.Errorf("json.Marshal(answer) = %s, %v; want %s, nil", raw, err, want)
	}
}

func TestAToolCallIsFollowedByItsResponse(t *testing.T) {
	t.Parallel()
	got := dialog.ToolCalled("call-1", "read_note", json.RawMessage(`{"path":"daily.md"}`), "note missing", true)
	if want := answer.Parts[1:3]; !reflect.DeepEqual(got, want) {
		t.Errorf("ToolCalled(call-1, read_note, ...) = %+v; want %+v", got, want)
	}
}
