package e2e

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func TestLongAnswerIsSplitAtALineBreak(t *testing.T) {
	w := running(t)
	line := strings.Repeat("a", 1000)
	text := strings.Join([]string{line, line, line, line, line, line}, "\n")
	w.send(text)
	first, second := w.next(), w.next()
	if first+second != "echo: "+text {
		t.Errorf("the two messages concatenate to a text of %d characters, want %q plus the %d characters sent",
			len(first+second), "echo: ", len(text))
	}
	if !strings.HasSuffix(first, "\n") || len(utf16.Encode([]rune(first))) > 4096 {
		t.Errorf("the first message has %d UTF-16 code units and ends with %q, want at most 4096 and a line break",
			len(utf16.Encode([]rune(first))), first[len(first)-1:])
	}
}

func TestLongLineIsSplitAtTheLimit(t *testing.T) {
	w := running(t)
	letters := strings.Repeat("a", 4089)
	w.send(letters + "😀b")
	w.expect("echo: "+letters, "😀b")
}
