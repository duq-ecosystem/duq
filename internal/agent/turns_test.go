package agent

import (
	"slices"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// An empty answer still fails the turn.
// Engine reports an answer without text.
// Tool permission is rejected.
func TestAnAnswerWithoutTextFailsItsTurnAndTheNextMessageIsAnswered(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, answer string }{
		{name: "no_text", answer: ""},
		{name: "white_space", answer: " \n\t"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch, p := example(t)
				p.Engine = replying(func(text string) (string, dialog.Usage, error) {
					if text == "first" {
						return c.answer, dialog.Usage{}, nil
					}
					return "after " + text, dialog.Usage{}, nil
				})

				talk(t, ch, p, "first", "second")

				want := []string{"send 4242: Turn failed: the engine returned no text.", "send 4242: after second"}
				if got := ch.Calls(); !slices.Equal(got, want) {
					t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
				}
			})
		})
	}
}
