package agent

import (
	"slices"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
)

// Pipeline: The rule of the marker by rows.
func TestTheOwnerIsSentWhatIsVisibleOfAnAnswer(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, answer, text string
		sent               bool
	}{
		{name: "the_marker_is_silence", answer: "NO_REPLY", text: "", sent: false},
		{name: "the_marker_in_any_letter_case_with_white_space_is_silence", answer: " no_reply \n", text: "", sent: false},
		{name: "a_leading_marker_line_is_removed", answer: "NO_REPLY\nDone.", text: "Done.", sent: true},
		{name: "a_leading_marker_line_in_lower_case_is_removed", answer: "no_reply\nDone.", text: "Done.", sent: true},
		{name: "a_leading_marker_line_with_white_space_after_it_is_removed", answer: "NO_REPLY \nDone.", text: "Done.", sent: true},
		{name: "a_leading_marker_line_with_a_carriage_return_is_removed", answer: "NO_REPLY\r\nDone.", text: "Done.", sent: true},
		{name: "a_leading_marker_line_with_white_space_before_it_is_removed", answer: " NO_REPLY\nDone.", text: "Done.", sent: true},
		{name: "a_leading_marker_line_after_a_blank_line_is_removed", answer: "\nNO_REPLY\nDone.", text: "Done.", sent: true},
		{name: "a_leading_and_a_trailing_marker_line_are_both_removed", answer: "NO_REPLY\nNO_REPLY x\nNO_REPLY", text: "NO_REPLY x", sent: true},
		{name: "a_marker_line_in_the_middle_is_removed", answer: "One.\nNO_REPLY\nTwo.", text: "One.\nTwo.", sent: true},
		{name: "two_leading_marker_lines_are_removed", answer: "NO_REPLY\nNO_REPLY\nDone.", text: "Done.", sent: true},
		{name: "marker_lines_alone_are_silence", answer: "NO_REPLY\n\nno_reply\n", text: "", sent: false},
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
			synctest.Test(t, func(t *testing.T) {
				ch := channeltest.New("example")
				p := parts(t, ch.Approvals())
				p.Engine = enginetest.New(enginetest.Answer(c.answer))

				serve(t, p, ch, message("7", "hello"))

				var want []string
				if c.sent {
					want = []string{"send 4242: " + c.text}
				}
				if got := ch.Calls(); !slices.Equal(got, want) {
					t.Errorf("the channel %s was called %q for the answer %q; want %q", ch.Name(), got, c.answer, want)
				}
			})
		})
	}
}
