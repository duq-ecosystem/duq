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
	if len(parts) != 2 || strings.ReplaceAll(strings.Join(parts, ""), "  \n", "\n") != answer {
		t.Fatalf("Send posted %d messages that do not concatenate to the answer and its hard line breaks", len(parts))
	}
	if n := len(units(parts[0])); !strings.HasSuffix(parts[0], "\n") || n > richLimit {
		t.Fatalf("the first message has %d units and ends with %q", n, parts[0][len(parts[0])-1:])
	}
}

func TestLongLineIsSplitAtTheLimit(t *testing.T) {
	t.Parallel()
	letters := strings.Repeat("a", richLimit-1)
	if got, want := sent(t, letters+"😀b"), []string{letters, "😀b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Send posted %d messages, want the letters and %q", len(got), "😀b")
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
		t.Fatalf("Send posted %d messages that are not two code blocks of the forty lines", len(got))
	}
}

func TestTheArgumentsOfACardAreCutWithoutFences(t *testing.T) {
	t.Parallel()
	c, r := recording(t, sentMessages())
	arguments := strings.Repeat(line+"\n", 40) + "```\n" + strings.Repeat(line+"\n", 40) + "```"
	if _, err := c.SendApproval(t.Context(), "4242", channel.ApprovalCard{ID: "7-1", Tool: "write_note", Arguments: arguments}); err != nil {
		t.Fatal(err)
	}
	var joined strings.Builder
	calls := r.Calls()
	for _, call := range calls {
		raw, err := json.Marshal(call.body["rich_message"])
		if err != nil {
			t.Fatal(err)
		}
		var message struct {
			Blocks []struct {
				Type string          `json:"type"`
				Text json.RawMessage `json:"text"`
			} `json:"blocks"`
		}
		if err := json.Unmarshal(raw, &message); err != nil {
			t.Fatal(err)
		}
		for _, block := range message.Blocks {
			if block.Type != "pre" {
				continue
			}
			var text string
			if err := json.Unmarshal(block.Text, &text); err != nil {
				t.Fatal(err)
			}
			joined.WriteString(text)
		}
	}
	if len(calls) != 3 || joined.String() != arguments {
		t.Fatalf("SendApproval posted %d messages whose pre-formatted blocks do not concatenate to the arguments", len(calls))
	}
}

func TestACodeBlockWhoseOpeningLineLeavesLittleRoomIsCutIntoTwoParts(t *testing.T) {
	t.Parallel()
	opening := "```" + strings.Repeat("a", richLimit-6-len("```"))
	for _, rest := range []string{strings.Repeat("b", 50), strings.Repeat("b", 50) + "😀"} {
		parts := sent(t, opening+"\n"+rest+"\n```")
		if len(parts) != 2 {
			t.Fatalf("Send posted %d messages, want 2", len(parts))
		}
		for i, part := range parts {
			if n := len(units(part)); n > richLimit {
				t.Fatalf("message %d has %d units, more than the limit", i, n)
			}
		}
	}
}

func TestACodeBlockWhoseOpeningLineFillsAMessageIsCutIntoPartsWithinTheLimit(t *testing.T) {
	t.Parallel()
	for i, part := range sent(t, "```"+strings.Repeat("a", richLimit)+"\n"+strings.Repeat(line+"\n", 40)+"```") {
		if n := len(units(part)); n > richLimit {
			t.Fatalf("message %d has %d units, more than the limit", i, n)
		}
	}
}
