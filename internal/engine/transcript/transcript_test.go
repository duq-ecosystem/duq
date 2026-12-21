package transcript_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/transcript"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

func TestPromptFormatsToolPartsInHistory(t *testing.T) {
	t.Parallel()
	var provider tools.Provider = toolstest.New()
	req := engine.Request{
		Tools: provider,
		Messages: []dialog.Message{
			{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "check note"}}},
			{
				Role: dialog.Assistant,
				Parts: []dialog.Part{
					{Type: dialog.Reasoning, Content: "thinking"},
					{Type: dialog.ToolCall, ID: "c1", Name: "read_note", Arguments: json.RawMessage(`{"path":"a.md"}`)},
					{Type: dialog.ToolResponse, ID: "c1", Name: "read_note", Content: "note body"},
					{Type: dialog.ToolCall, ID: "c2", Name: "bad_tool", Arguments: json.RawMessage(`{}`)},
					{Type: dialog.ToolResponse, ID: "c2", Name: "bad_tool", Content: "boom", IsError: true},
					{Type: dialog.Text, Content: "Done."},
				},
			},
			{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "thanks"}}},
		},
	}

	got := transcript.Prompt(req, true)
	want := []string{
		"<conversation_history>\n" +
			"<message role=\"user\">check note</message>\n" +
			"<message role=\"assistant\">" +
			"<tool_call id=\"c1\" name=\"read_note\">{\"path\":\"a.md\"}</tool_call>\n" +
			"<tool_call_response id=\"c1\" name=\"read_note\">note body</tool_call_response>\n" +
			"<tool_call id=\"c2\" name=\"bad_tool\">{}</tool_call>\n" +
			"<tool_call_response id=\"c2\" name=\"bad_tool\" is_error=\"true\">boom</tool_call_response>\n" +
			"Done." +
			"</message>\n" +
			"</conversation_history>",
		"thanks",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Prompt(req, true) =\n%q\nwant\n%q", got, want)
	}
}

func TestPromptKeepsTextOnlyHistoryUnchanged(t *testing.T) {
	t.Parallel()
	req := engine.Request{
		Summary: "<conversation_summary>\nearlier\n</conversation_summary>",
		Messages: []dialog.Message{
			{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "hi"}, {Type: dialog.Text, Content: "!"}}},
			{Role: dialog.Assistant, Parts: []dialog.Part{{Type: dialog.Text, Content: "hello"}}},
			{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "next"}}},
		},
	}
	wantFresh := []string{
		"<conversation_summary>\nearlier\n</conversation_summary>",
		"<conversation_history>\n<message role=\"user\">hi!</message>\n<message role=\"assistant\">hello</message>\n</conversation_history>",
		"next",
	}
	if got := transcript.Prompt(req, true); !slices.Equal(got, wantFresh) {
		t.Fatalf("Prompt(req, true) = %q, want %q", got, wantFresh)
	}
	if got := transcript.Prompt(req, false); !slices.Equal(got, []string{"next"}) {
		t.Fatalf("Prompt(req, false) = %q, want [\"next\"]", got)
	}
}
