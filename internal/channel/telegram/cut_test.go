package telegram

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// line is a line of 1000 letters: 32 of them, each with its line break, fit in one rich message, 33 do not.
var line = strings.Repeat("a", 1000)

func TestLongAnswerIsSplitAtALineBreak(t *testing.T) {
	t.Parallel()
	answer := strings.TrimSuffix(strings.Repeat(line+"\n", 40), "\n")
	parts := sent(t, answer)
	if len(parts) != 2 {
		t.Fatalf("Send of %d lines posted %d messages; want 2", 40, len(parts))
	}
	if strings.ReplaceAll(strings.Join(parts, ""), "  \n", "\n") != answer {
		t.Errorf("Send of %d lines posted messages that do not concatenate to the answer and its hard line breaks; want them to", 40)
	}
	if n := len(units(parts[0])); !strings.HasSuffix(parts[0], "\n") || n > richLimit {
		t.Errorf("Send posted a first message of %d units ending with %q; want at most %d units ending with a line break",
			n, parts[0][max(len(parts[0])-1, 0):], richLimit)
	}
}

func TestLongLineIsSplitAtTheLimit(t *testing.T) {
	t.Parallel()
	letters := strings.Repeat("a", richLimit-1)
	if got, want := sent(t, letters+"😀b"), []string{letters, "😀b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Send of %d letters and %q posted %d messages; want the letters and %q", richLimit-1, "😀b", len(got), "😀b")
	}
}

func TestACodeBlockCutByASplitIsACodeBlockInBothMessages(t *testing.T) {
	t.Parallel()
	code := strings.TrimSuffix(strings.Repeat(line+"\n", 40), "\n")
	want := []string{
		"```go\n" + strings.Repeat(line+"\n", 32) + "```",
		"```go\n" + strings.Repeat(line+"\n", 7) + line + "\n```",
	}
	if got := sent(t, "```go\n"+code+"\n```"); !reflect.DeepEqual(got, want) {
		t.Errorf("Send of a code block of forty lines posted %d messages; want two code blocks of 32 and 8 lines", len(got))
	}
}

func TestTheArgumentsOfACardAreCutWithoutFences(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	arguments := strings.Repeat(line+"\n", 40) + "```\n" + strings.Repeat(line+"\n", 40) + "```"
	if _, err := c.SendApproval(t.Context(), "4242", channel.ApprovalCard{ID: "7-1", Tool: "write_note", Arguments: arguments}); err != nil {
		t.Fatalf("SendApproval of long arguments = %v; want nil", err)
	}
	var joined strings.Builder
	calls := r.Calls()
	for _, call := range calls {
		raw, err := json.Marshal(call.body["rich_message"])
		if err != nil {
			t.Fatalf("json.Marshal of the rich message = %v; want nil", err)
		}
		var message struct {
			Blocks []struct {
				Type string          `json:"type"`
				Text json.RawMessage `json:"text"`
			} `json:"blocks"`
		}
		if err := json.Unmarshal(raw, &message); err != nil {
			t.Fatalf("json.Unmarshal(%s) = %v; want nil", raw, err)
		}
		for _, block := range message.Blocks {
			if block.Type != "pre" {
				continue
			}
			var text string
			if err := json.Unmarshal(block.Text, &text); err != nil {
				t.Fatalf("json.Unmarshal(%s) = %v; want nil", block.Text, err)
			}
			joined.WriteString(text)
		}
	}
	if len(calls) != 3 || joined.String() != arguments {
		t.Errorf("SendApproval posted %d messages whose pre-formatted blocks concatenate to the arguments: %v; want 3 and true", len(calls), joined.String() == arguments)
	}
}

func TestACodeBlockWhoseOpeningLineLeavesLittleRoomIsCutIntoTwoParts(t *testing.T) {
	t.Parallel()
	opening := "```" + strings.Repeat("a", richLimit-6-len("```"))
	for _, rest := range []string{strings.Repeat("b", 50), strings.Repeat("b", 50) + "😀"} {
		parts := sent(t, opening+"\n"+rest+"\n```")
		if len(parts) != 2 {
			t.Errorf("Send posted %d messages; want 2", len(parts))
		}
		for i, part := range parts {
			if n := len(units(part)); n > richLimit {
				t.Errorf("Send posted the message %d of %d units; want at most %d", i, n, richLimit)
			}
		}
	}
}

func TestACodeBlockWhoseOpeningLineFillsAMessageIsCutIntoPartsWithinTheLimit(t *testing.T) {
	t.Parallel()
	for i, part := range sent(t, "```"+strings.Repeat("a", richLimit)+"\n"+strings.Repeat(line+"\n", 40)+"```") {
		if n := len(units(part)); n > richLimit {
			t.Errorf("Send posted the message %d of %d units; want at most %d", i, n, richLimit)
		}
	}
}
