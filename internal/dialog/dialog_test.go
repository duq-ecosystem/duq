package dialog_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

func TestMessagePartsCarryToolCallsAndToolResponses(t *testing.T) {
	t.Parallel()
	orig := dialog.Message{
		Role: dialog.Assistant,
		Parts: []dialog.Part{
			{Type: dialog.Reasoning, Content: "Checking the note first."},
			{Type: dialog.ToolCall, ID: "call-1", Name: "read_note", Arguments: json.RawMessage(`{"path":"daily.md"}`)},
			{Type: dialog.ToolResponse, ID: "call-1", Name: "read_note", Content: "note missing", IsError: true},
			{Type: dialog.Text, Content: "Done. "},
			{Type: dialog.Text, Content: "All clear."},
		},
	}

	raw, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("Marshal returned error %v", err)
	}
	if strings.Contains(string(raw), `"type":"tool_call","content":`) {
		t.Fatalf("marshalled tool_call unexpectedly includes empty content: %s", raw)
	}
	var got dialog.Message
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("Unmarshal returned error %v", err)
	}
	if !reflect.DeepEqual(got, orig) {
		t.Fatalf("round-tripped message = %+v, want %+v", got, orig)
	}
	if text := got.Text(); text != "Done. All clear." {
		t.Fatalf("Message.Text() = %q, want %q", text, "Done. All clear.")
	}
}
