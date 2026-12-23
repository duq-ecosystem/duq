package telegram

import (
	"reflect"
	"strings"
	"testing"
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

func TestAFencedCodeBlockIsReadByTheRuleOfCommonMark(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, text, want string }{
		{name: "a_fence_of_tildes", text: "~~~go\nx\ny\n~~~\nafter\nmore", want: "~~~go\nx\ny\n~~~\nafter  \nmore"},
		{name: "a_fence_of_four_backticks_that_holds_one_of_three", text: "````\n```\nx\ny\n```\n````\nafter\nmore", want: "````\n```\nx\ny\n```\n````\nafter  \nmore"},
		{name: "a_fence_indented_by_three_spaces", text: "1. Run:\n   ```sh\n   a\n   b\n   ```\nafter\nmore", want: "1. Run:  \n   ```sh\n   a\n   b\n   ```\nafter  \nmore"},
		{name: "a_fence_with_words_after_it_does_not_close", text: "```\n```go\nx\ny\n```\nafter\nmore", want: "```\n```go\nx\ny\n```\nafter  \nmore"},
		{name: "a_fence_of_the_other_character_does_not_close", text: "~~~\n```\nx\ny\n~~~\nafter\nmore", want: "~~~\n```\nx\ny\n~~~\nafter  \nmore"},
		{name: "a_shorter_fence_does_not_close", text: "~~~~\n~~~\nx\ny\n~~~~\nafter\nmore", want: "~~~~\n~~~\nx\ny\n~~~~\nafter  \nmore"},
		{name: "a_closing_fence_followed_by_spaces", text: "```\nx\ny\n```  \nafter\nmore", want: "```\nx\ny\n```  \nafter  \nmore"},
		{name: "four_spaces_before_backticks_are_no_fence", text: "    ```\nx\ny", want: "    ```  \nx  \ny"},
		{name: "backticks_with_a_backtick_after_them_are_no_fence", text: "``` a`b\nx\ny", want: "``` a`b  \nx  \ny"},
		{name: "two_tildes_are_no_fence", text: "~~gone~~\nx\ny", want: "~~gone~~  \nx  \ny"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := sent(t, c.text); len(got) != 1 || got[0] != c.want {
				t.Errorf("Send(%q) sent the messages %q; want one, %q", c.text, got, c.want)
			}
		})
	}
}

func TestACodeBlockCutByASplitIsClosedAndOpenedAgainByItsOwnFence(t *testing.T) {
	t.Parallel()
	code := strings.TrimSuffix(strings.Repeat(line+"\n", 40), "\n")
	for _, fence := range []string{"~~~", "````", "~~~~~"} {
		want := []string{
			fence + "go\n" + strings.Repeat(line+"\n", 32) + fence,
			fence + "go\n" + strings.Repeat(line+"\n", 7) + line + "\n" + fence,
		}
		if got := sent(t, fence+"go\n"+code+"\n"+fence); !reflect.DeepEqual(got, want) {
			t.Errorf("Send of a code block of forty lines fenced by %s posted %d messages; want two code blocks of 32 and 8 lines, each fenced by %s",
				fence, len(got), fence)
		}
	}
}

func TestACodeBlockOfAnyFenceIsCutIntoPartsWithinTheLimit(t *testing.T) {
	t.Parallel()
	for _, run := range []int{3, 100, richLimit / 4, richLimit/4 + 1, richLimit / 2, richLimit} {
		fence := strings.Repeat("`", run)
		for i, part := range sent(t, "```\n"+strings.Repeat(line+"\n", 31)+"```\n"+fence+"\n"+strings.Repeat(line+"\n", 40)+fence) {
			if n := len(units(part)); n > richLimit {
				t.Errorf("Send of a code block fenced by %d backticks posted the message %d of %d units; want at most %d", run, i, n, richLimit)
			}
		}
	}
}
