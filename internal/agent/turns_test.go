package agent

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// An empty answer still fails the turn.
// Pipeline: Engine reports an answer without text.
// Tool permission is rejected.
func TestAnAnswerWithoutTextFailsItsTurnAndTheNextMessageIsAnswered(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, answer string }{
		{name: "no_text", answer: ""},
		// Pipeline: An answer of white space fails the turn.
		{name: "white_space", answer: " \n\t"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				ch, p := example(t)
				p.Engine = replying(func(text string) (string, dialog.Usage, error) {
					if strings.HasSuffix(text, "first") {
						return c.answer, dialog.Usage{}, nil
					}
					return "after " + text, dialog.Usage{}, nil
				})

				talk(t, ch, p, "first", "second")

				want := []string{`send 4242: Turn failed: the engine returned no text\.`, "send 4242: after [channel: example, modality: text]\nsecond"}
				if got := ch.Calls(); !slices.Equal(got, want) {
					t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
				}
			})
		})
	}
}

// Empty summary fails the turn.
func TestASummaryWithoutTextFailsTheTurnAndCompactsNothing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch, p := example(t)
		eng := replying(func(text string) (string, dialog.Usage, error) {
			if text == compaction {
				return "", dialog.Usage{}, nil
			}
			return "after " + text, dialog.Usage{}, nil
		})
		p.Engine = eng
		p.Fits = holds(2)

		talk(t, ch, p, "first", "hello")

		want := []string{"send 4242: after [channel: example, modality: text]\nfirst", `send 4242: Turn failed: context compaction failed: the engine returned no text\.`}
		if got := ch.Calls(); !slices.Equal(got, want) {
			t.Errorf("the channel %s was called %q; want %q", ch.Name(), got, want)
		}
		if got := data(t, p.Journal, contextCompacted); len(got) != 0 || len(eng.Requests()) != 2 {
			t.Errorf("the journal holds the compactions %s and the engine was asked %d times; want no compaction and 2 calls", got, len(eng.Requests()))
		}
	})
}
