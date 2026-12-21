package agent

import (
	"testing"
)

func TestShown(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, answer, text string
		sent               bool
	}{
		{name: "the_marker_is_silence", answer: "NO_REPLY", text: "", sent: false},
		{name: "the_marker_in_any_letter_case_with_white_space_is_silence", answer: " no_reply \n", text: "", sent: false},
		{name: "a_leading_marker_line_is_removed", answer: "NO_REPLY\nDone.", text: "Done.", sent: true},
		{name: "a_leading_marker_line_in_lower_case_is_removed", answer: "no_reply\nDone.", text: "Done.", sent: true},
		{name: "what_follows_a_leading_marker_line_is_sent_even_when_it_is_the_marker", answer: "NO_REPLY\nNO_REPLY x\nNO_REPLY", text: "NO_REPLY x\nNO_REPLY", sent: true},
		{name: "a_trailing_marker_line_is_removed", answer: "Here it is.\n\nno_reply", text: "Here it is.", sent: true},
		{name: "a_trailing_marker_line_with_white_space_is_removed", answer: "Here it is.\r\n  NO_REPLY \n", text: "Here it is.", sent: true},
		{name: "a_marker_inside_a_line_is_text", answer: "I could reply NO_REPLY here.", text: "I could reply NO_REPLY here.", sent: true},
		{name: "a_marker_ending_a_line_of_prose_is_text", answer: "Nothing to add NO_REPLY", text: "Nothing to add NO_REPLY", sent: true},
		{name: "a_punctuated_marker_is_text", answer: "NO_REPLY.", text: "NO_REPLY.", sent: true},
		{name: "a_marker_in_code_is_text", answer: "`NO_REPLY`", text: "`NO_REPLY`", sent: true},
		{name: "a_normal_answer_is_sent_as_written", answer: "Four.\n", text: "Four.\n", sent: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			text, sent := shown(c.answer)
			if text != c.text || sent != c.sent {
				t.Errorf("shown(%q) = %q, %v; want %q, %v", c.answer, text, sent, c.text, c.sent)
			}
		})
	}
}

func TestHeld(t *testing.T) {
	t.Parallel()
	for answer, want := range map[string]bool{
		"": true, " \n": true, "NO_": true, " no_reply ": true, "NO_REPLY\n": true,
		"NO_REPLY\nHi": false, "No, thanks": false, "Hello": false,
	} {
		if got := held(answer); got != want {
			t.Errorf("held(%q) = %v; want %v", answer, got, want)
		}
	}
}
