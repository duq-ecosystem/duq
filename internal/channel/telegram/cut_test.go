package telegram

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

// line is a line of 1000 letters: 32 of them, each with its line break, fit in one rich message, 33 do not.
var line = strings.Repeat("a", 1000)

func TestLongAnswerIsSplitAtALineBreak(t *testing.T) {
	t.Parallel()
	answer := strings.TrimSuffix(strings.Repeat(line+"\n", 40), "\n")
	parts := cut(answer, richLimit, true)
	if len(parts) != 2 || strings.Join(parts, "") != answer {
		t.Fatalf("cut returned %d parts that do not concatenate to the answer", len(parts))
	}
	if units := len(utf16.Encode([]rune(parts[0]))); !strings.HasSuffix(parts[0], "\n") || units > richLimit {
		t.Fatalf("the first part has %d units and ends with %q", units, parts[0][len(parts[0])-1:])
	}
}

func TestLongLineIsSplitAtTheLimit(t *testing.T) {
	t.Parallel()
	letters := strings.Repeat("a", richLimit-1)
	if got, want := cut(letters+"😀b", richLimit, true), []string{letters, "😀b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cut returned parts of %d and %d bytes, want the letters and %q", len(got[0]), len(got[len(got)-1]), "😀b")
	}
}

func TestACodeBlockCutByASplitIsACodeBlockInBothMessages(t *testing.T) {
	t.Parallel()
	code := strings.TrimSuffix(strings.Repeat(line+"\n", 40), "\n")
	got := cut("```go\n"+code+"\n```", richLimit, true)
	want := []string{
		"```go\n" + strings.Repeat(line+"\n", 32) + "```",
		"```go\n" + strings.Repeat(line+"\n", 7) + line + "\n```",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cut returned %d parts that are not two code blocks of the forty lines", len(got))
	}
}

func TestATextCutWithoutFencesKeepsNoFence(t *testing.T) {
	t.Parallel()
	code := strings.TrimSuffix(strings.Repeat(line+"\n", 40), "\n")
	text := "```\n" + code + "\n```"
	if got := cut(text, richLimit, false); len(got) != 2 || strings.Join(got, "") != text {
		t.Fatalf("cut without fences returned %d parts that do not concatenate to the text", len(got))
	}
}
