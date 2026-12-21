package telegram

import (
	"errors"
	"net/http"
	"strings"
	"testing"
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
		{"no words are no text", " \n\n ", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := thinkingParagraph(c.reasoning); got != c.want {
				t.Fatalf("thinkingParagraph(%q) = %q, want %q", c.reasoning, got, c.want)
			}
		})
	}
}

func TestPipelineTheThinkingTextIsTheLatestParagraphInFull(t *testing.T) {
	t.Parallel()
	d := channel.Draft{Thinking: "First step.\n\nSecond, a < b"}
	if got, want := richDraft(d), "<tg-thinking>Second, a &lt; b</tg-thinking>"; got != want {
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
			if got := richDraft(channel.Draft{Thinking: fits, Text: answer}); got != "<tg-thinking>"+fits+"</tg-thinking>\n\n"+answer {
				t.Errorf("a thought that fits beside the answer is not whole in the draft of %d bytes", len(got))
			}
			cutShort := strings.Repeat(c.character, (room-1)/c.units) + "…"
			if got := richDraft(channel.Draft{Thinking: fits + c.character, Text: answer}); got != "<tg-thinking>"+cutShort+"</tg-thinking>\n\n"+answer {
				t.Errorf("a thought one character too long is not its first %d units and … in the draft of %d bytes", room-1, len(got))
			}
		})
	}
}

func TestPipelineTheThinkingIsLeftOutWhenTheAnswerFillsTheDraft(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat("a", richLimit)
	if got := richDraft(channel.Draft{Thinking: "Plan", Text: answer}); got != answer {
		t.Fatalf("the draft of an answer of %d letters is %d bytes, want the answer alone", richLimit, len(got))
	}
}

func TestPipelineTheFinalMessageIsTheRichMessageOfTheDraftsAnswer(t *testing.T) {
	t.Parallel()
	const answer = "Here is **bold** text"
	final := markdown(answer)
	if len(final) != 1 || final[0].Markdown != answer || final[0].Blocks != nil {
		t.Fatalf("the final messages are %+v, want one of the Markdown %q", final, answer)
	}
	if got, want := richDraft(channel.Draft{Thinking: "Plan", Text: answer}), "<tg-thinking>Plan</tg-thinking>\n\n"+answer; got != want {
		t.Fatalf("the draft is %q, want %q: the final message after the thinking element", got, want)
	}
}

func TestPipelineTheDraftOfALongAnswerIsItsFirstMessage(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat(line+"\n", 40)
	final := markdown(answer)
	if len(final) != 2 {
		t.Fatalf("the answer is sent as %d messages, want 2", len(final))
	}
	if got := richDraft(channel.Draft{Text: answer}); got != final[0].Markdown {
		t.Fatalf("the draft of a long answer is %d bytes, want the first message's %d", len(got), len(final[0].Markdown))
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

// limits are Telegram's published limits of drafts per chat.
var limits = []Limit{{Calls: 20, Within: 5 * time.Second}, {Calls: 40, Within: 30 * time.Second}}

func TestTheShortLimitSkipsADraft(t *testing.T) {
	t.Parallel()
	p := newPace(limits)
	start := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	for i := range 20 {
		if !p.allow(1, start.Add(time.Duration(i)*100*time.Millisecond)) {
			t.Fatalf("draft %d was skipped", i+1)
		}
	}
	at := start.Add(2 * time.Second)
	if p.allow(1, at) {
		t.Error("the 21st draft within 5 seconds was allowed")
	}
	if !p.allow(2, at) {
		t.Error("a draft to another chat was skipped")
	}
	if !p.allow(1, start.Add(5*time.Second)) {
		t.Error("a draft was skipped once the oldest of the 20 was 5 seconds old")
	}
}

func TestTheLongLimitSkipsADraft(t *testing.T) {
	t.Parallel()
	p := newPace(limits)
	start := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	for i := range 40 {
		if !p.allow(1, start.Add(time.Duration(i)*500*time.Millisecond)) {
			t.Fatalf("draft %d was skipped", i+1)
		}
	}
	if p.allow(1, start.Add(25*time.Second)) {
		t.Error("the 41st draft within 30 seconds was allowed")
	}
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
		if err == nil || errors.Is(err, channel.ErrDraftLater) || strings.Contains(err.Error(), strings.Repeat("a", 35)) {
			t.Fatalf("Draft of %+v to an unreachable Telegram returned %v, want an error without the token", d, err)
		}
	}
}
