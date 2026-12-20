package agent

import (
	"strings"
	"testing"
)

func TestShown(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, answer, text string
		sent               bool
	}{
		{"the marker is silence", "NO_REPLY", "", false},
		{"the marker in any letter case with white space is silence", " no_reply \n", "", false},
		{"a leading marker line is removed", "NO_REPLY\nDone.", "Done.", true},
		{"a leading marker line in lower case is removed", "no_reply\nDone.", "Done.", true},
		{"what follows a leading marker line is sent even when it is the marker", "NO_REPLY\nNO_REPLY x\nNO_REPLY", "NO_REPLY x\nNO_REPLY", true},
		{"a trailing marker line is removed", "Here it is.\n\nno_reply", "Here it is.", true},
		{"a trailing marker line with white space is removed", "Here it is.\r\n  NO_REPLY \n", "Here it is.", true},
		{"a marker inside a line is text", "I could reply NO_REPLY here.", "I could reply NO_REPLY here.", true},
		{"a marker ending a line of prose is text", "Nothing to add NO_REPLY", "Nothing to add NO_REPLY", true},
		{"a punctuated marker is text", "NO_REPLY.", "NO_REPLY.", true},
		{"a marker in code is text", "`NO_REPLY`", "`NO_REPLY`", true},
		{"a normal answer is sent as written", "Four.\n", "Four.\n", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			text, sent := shown(c.answer)
			if text != c.text || sent != c.sent {
				t.Fatalf("shown(%q) = %q, %v, want %q, %v", c.answer, text, sent, c.text, c.sent)
			}
		})
	}
}

func TestTheSystemTextNamesTheMarker(t *testing.T) {
	t.Parallel()
	if !strings.Contains(system(), "exactly "+silence+" and nothing else") {
		t.Fatalf("the system text does not tell the model to reply with exactly %s:\n%s", silence, system())
	}
}

func TestTheSystemTextNamesTheMarkOfACommand(t *testing.T) {
	t.Parallel()
	if !strings.Contains(system(), "[command /") || !strings.Contains(system(), "sent as a command of the messenger") {
		t.Fatalf("the system text does not tell the model what a message preceded by [command /<name>] is:\n%s", system())
	}
}
