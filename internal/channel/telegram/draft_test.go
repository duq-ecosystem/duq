package telegram

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestTheThinkingTextIsTheLatestParagraphInFull(t *testing.T) {
	t.Parallel()
	long := "Second, a much longer step " + strings.Repeat("of many words ", 20)
	for _, c := range []struct{ name, reasoning, want string }{
		{"the latest paragraph is whole", "First step.\n\n" + long, strings.TrimSpace(long)},
		{"an empty paragraph after the last is passed over", "First step.\n\n", "First step."},
		{"white space around a paragraph is trimmed", "  Plan the answer \n", "Plan the answer"},
		{"a line break inside a paragraph is kept", "One line\nthe next", "One line\nthe next"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got, want := draftOf(t, channel.Draft{Thinking: c.reasoning}), "<tg-thinking>"+c.want+"</tg-thinking>"; got != want {
				t.Fatalf("the draft of the reasoning %q is %q, want %q", c.reasoning, got, want)
			}
		})
	}
}

func TestPipelineTheThinkingTextIsTheLatestParagraphInFull(t *testing.T) {
	t.Parallel()
	d := channel.Draft{Thinking: "First step.\n\nSecond, a < b isn't \"c\""}
	if got, want := draftOf(t, d), "<tg-thinking>Second, a &lt; b isn&#39;t &#34;c&#34;</tg-thinking>"; got != want {
		t.Fatalf("the draft's Markdown is %q, want %q", got, want)
	}
}

func TestPipelineTheThinkingIsCutOnlyAtTelegramsLimit(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat("a", 4096)
	room := richLimit - 4096
	for _, c := range []struct {
		name, character string
		units           int
	}{
		{"a character of one unit", "я", 1},
		{"a character outside the BMP", "😀", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fits := strings.Repeat(c.character, room/c.units)
			if got := draftOf(t, channel.Draft{Thinking: fits, Text: answer}); got != "<tg-thinking>"+fits+"</tg-thinking>\n\n"+answer {
				t.Errorf("a thought that fits beside the answer is not whole in the draft of %d bytes", len(got))
			}
			cutShort := strings.Repeat(c.character, (room-1)/c.units) + "…"
			if got := draftOf(t, channel.Draft{Thinking: fits + c.character, Text: answer}); got != "<tg-thinking>"+cutShort+"</tg-thinking>\n\n"+answer {
				t.Errorf("a thought one character too long is not its first %d units and … in the draft of %d bytes", room-1, len(got))
			}
		})
	}
}

func TestPipelineTheThinkingIsLeftOutWhenTheAnswerFillsTheDraft(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat("a", richLimit)
	if got := draftOf(t, channel.Draft{Thinking: "Plan", Text: answer}); got != answer {
		t.Fatalf("the draft of an answer of %d letters is %d bytes, want the answer alone", richLimit, len(got))
	}
}

func TestPipelineTheFinalMessageIsTheRichMessageOfTheDraftsAnswer(t *testing.T) {
	t.Parallel()
	const answer = "Here is **bold** text"
	if final := sent(t, answer); len(final) != 1 || final[0] != answer {
		t.Fatalf("the final messages are %q, want one of the Markdown %q", final, answer)
	}
	if got, want := draftOf(t, channel.Draft{Thinking: "Plan", Text: answer}), "<tg-thinking>Plan</tg-thinking>\n\n"+answer; got != want {
		t.Fatalf("the draft is %q, want %q: the final message after the thinking element", got, want)
	}
}

func TestPipelineTheDraftOfALongAnswerIsItsFirstMessage(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat(line+"\n", 40)
	final := sent(t, answer)
	if len(final) != 2 {
		t.Fatalf("the answer is sent as %d messages, want 2", len(final))
	}
	if got := draftOf(t, channel.Draft{Text: answer}); got != final[0] {
		t.Fatalf("the draft of a long answer is %d bytes, want the first message's %d", len(got), len(final[0]))
	}
}

func TestNothingToShowIsThePlaceholder(t *testing.T) {
	t.Parallel()
	for _, d := range []channel.Draft{{}, {Thinking: " \n"}, {Text: " \n"}} {
		c, r := recording(t, func(string) (int, string) { return http.StatusOK, `{"ok":true,"result":true}` })
		if err := c.Draft(t.Context(), "42", 7, d); err != nil {
			t.Fatal(err)
		}
		if calls := r.Calls(); len(calls) != 1 || calls[0].method != "sendMessageDraft" {
			t.Errorf("the draft of %+v is %+v, want the placeholder of sendMessageDraft", d, calls)
		}
	}
}

// elapse returns when d has passed on the clock of the test's bubble.
func elapse(d time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	<-ctx.Done()
}

// drafted reports whether a Draft to the chat of address is made now, the limits of validVariables in force.
func drafted(t *testing.T, c *Channel, address string) bool {
	t.Helper()
	err := c.Draft(t.Context(), address, 7, channel.Draft{Text: "Hi"})
	if err != nil && !errors.Is(err, channel.ErrDraftLater) {
		t.Fatal(err)
	}
	return err == nil
}

func TestTheShortLimitSkipsADraft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, _ := recording(t, func(string) (int, string) { return http.StatusOK, `{"ok":true,"result":true}` })
		for i := range 20 {
			if !drafted(t, c, "42") {
				t.Fatalf("draft %d was skipped", i+1)
			}
			elapse(100 * time.Millisecond)
		}
		elapse(time.Second)
		if drafted(t, c, "42") {
			t.Error("the 21st draft within 5 seconds was allowed")
		}
		if !drafted(t, c, "43") {
			t.Error("a draft to another chat was skipped")
		}
		elapse(2 * time.Second)
		if !drafted(t, c, "42") {
			t.Error("a draft was skipped once the oldest of the 20 was 5 seconds old")
		}
	})
}

func TestTheLongLimitSkipsADraft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, _ := recording(t, func(string) (int, string) { return http.StatusOK, `{"ok":true,"result":true}` })
		for i := range 40 {
			if !drafted(t, c, "42") {
				t.Fatalf("draft %d was skipped", i+1)
			}
			elapse(500 * time.Millisecond)
		}
		elapse(5 * time.Second)
		if drafted(t, c, "42") {
			t.Error("the 41st draft within 30 seconds was allowed")
		}
	})
}

func TestA429HoldsTheDraftsOfTheChatWithoutACall(t *testing.T) {
	t.Parallel()
	c, r := recording(t, func(string) (int, string) {
		return http.StatusTooManyRequests, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 3","parameters":{"retry_after":3}}`
	})
	for range 2 {
		if err := c.Draft(t.Context(), "42", 7, channel.Draft{Text: "Hi"}); !errors.Is(err, channel.ErrDraftLater) {
			t.Fatalf("Draft refused with 429 returned %v, want %v", err, channel.ErrDraftLater)
		}
	}
	if calls := r.Calls(); len(calls) != 1 {
		t.Fatalf("two drafts within the 429's wait made %d calls, want 1", len(calls))
	}
}

func TestADraftThatCannotReachTelegramIsAnErrorWithoutTheToken(t *testing.T) {
	t.Parallel()
	for _, d := range []channel.Draft{{}, {Thinking: "Plan", Text: "Hi"}} {
		err := unreachable(t).Draft(t.Context(), "42", 7, d)
		if err == nil || errors.Is(err, channel.ErrDraftLater) || strings.Contains(err.Error(), credential) {
			t.Fatalf("Draft of %+v to an unreachable Telegram returned %v, want an error without the token", d, err)
		}
	}
}

// draftOf returns the Markdown of the rich draft Draft sends to Telegram for d.
func draftOf(t *testing.T, d channel.Draft) string {
	t.Helper()
	c, r := recording(t, func(string) (int, string) { return http.StatusOK, acknowledged })
	if err := c.Draft(t.Context(), "42", 7, d); err != nil {
		t.Fatal(err)
	}
	drafts := markdownOf(t, r.Calls())
	if len(drafts) != 1 {
		t.Fatalf("the drafts are %q, want one", drafts)
	}
	return drafts[0]
}

func TestPipelineADraftWithItsMarksClosedFitsInOneMessage(t *testing.T) {
	t.Parallel()
	answer := "**" + strings.Repeat("a", richLimit-2)
	if got := draftOf(t, channel.Draft{Text: answer}); len(units(got)) > richLimit {
		t.Fatalf("the draft of an answer of %d units with an open mark has %d units, more than the limit", richLimit, len(units(got)))
	}
}

func TestADraftClosesTheMarksTheAnswerLeftOpen(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, answer, want string }{
		{"bold", "Here is **bold", "Here is **bold**"},
		{"bold over a line", "**One\ntwo ", "**One  \ntwo**"},
		{"a formula", "Then $x^2 +", "Then $x^2 +$"},
		{"marks in their order", "~~struck **bold", "~~struck **bold**~~"},
		{"a mark just opened", "Here is **", "Here is"},
		{"closed marks", "**a** and $x$ and ~~b~~", "**a** and $x$ and ~~b~~"},
		{"an earlier paragraph", "a ** b\n\nnext", "a ** b\n\nnext"},
		{"a code span", "`a ** b` and `c", "`a ** b` and `c`"},
		{"an escaped mark", `2 \*\* 3`, `2 \*\* 3`},
		{"a code block", "```\na ** b", "```\na ** b"},
		{"a mark before white space", "if a == b || c", "if a == b || c"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := draftOf(t, channel.Draft{Text: c.answer}); got != c.want {
				t.Fatalf("the draft of %q is %q, want %q", c.answer, got, c.want)
			}
		})
	}
}
