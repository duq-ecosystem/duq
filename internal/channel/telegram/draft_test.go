package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestTheThinkingTextIsTheLatestParagraphCut(t *testing.T) {
	for _, c := range []struct {
		name, reasoning string
		length          int
		want            string
	}{
		{"the latest paragraph is cut", "First step.\n\nSecond, a much longer step", 10, "Second, a…"},
		{"a short paragraph is whole", "First step.\n\nSecond.", 10, "Second."},
		{"an empty paragraph after the last is passed over", "First step.\n\n", 160, "First step."},
		{"white space around a paragraph is trimmed", "  Plan the answer \n", 160, "Plan the answer"},
		{"no words are no text", " \n\n ", 160, ""},
		{"characters are counted, not bytes", "Ünïcödé thoughts", 5, "Ünïc…"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := thinkingLine(c.reasoning, c.length); got != c.want {
				t.Fatalf("thinkingLine(%q, %d) = %q, want %q", c.reasoning, c.length, got, c.want)
			}
		})
	}
}

func TestTheThinkingIsTelegramsThinkingBlock(t *testing.T) {
	got, err := json.Marshal(thinkingDraft(42, 7, "Plan the **answer**"))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"chat_id":42,"draft_id":7,"rich_message":{"blocks":[{"type":"thinking","text":"Plan the **answer**"}]}}`
	if string(got) != want {
		t.Fatalf("the thinking draft is %s, want %s", got, want)
	}
}

func TestAnUnclosedMarkIsDrawnAsText(t *testing.T) {
	if got, want := answerDraft("Here is **bold"), (formatted{Text: "Here is **bold"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("answerDraft of an unclosed mark = %+v, want %+v", got, want)
	}
	closed := "Here is **bold** text"
	got := answerDraft(closed)
	if want := format(closed); !reflect.DeepEqual(got, want) || len(got.Entities) != 1 || got.Entities[0].Type != telego.EntityTypeBold {
		t.Fatalf("answerDraft of a closed mark = %+v, want the final message %+v with its bold", got, want)
	}
}

func TestTheDraftOfALongAnswerIsItsFirstMessage(t *testing.T) {
	answer := "**" + strings.Repeat("a", 3000) + "**\n" + strings.Repeat("b", 3000)
	parts := split(format(answer), messageLimit)
	if len(parts) != 2 {
		t.Fatalf("the answer is split into %d messages, want 2", len(parts))
	}
	if got := answerDraft(answer); !reflect.DeepEqual(got, parts[0]) {
		t.Fatalf("the draft of a long answer is %d units long, want the first message", units(got.Text))
	}
}

// limits are Telegram's published limits of drafts per chat.
var limits = []Limit{{Calls: 20, Within: 5 * time.Second}, {Calls: 40, Within: 30 * time.Second}}

func TestTheShortLimitSkipsADraft(t *testing.T) {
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

func TestA429HoldsTheDraftsOfTheChat(t *testing.T) {
	refused := fmt.Errorf("telego: sendMessageDraft: %w", &ta.Error{
		ErrorCode: 429, Description: "Too Many Requests: retry after 3", Parameters: &ta.ResponseParameters{RetryAfter: 3},
	})
	wait, ok := retryAfter(refused)
	if !ok || wait != 3*time.Second {
		t.Fatalf("retryAfter of a 429 = %v, %v, want 3s", wait, ok)
	}
	if _, ok := retryAfter(errors.New("telego: sendMessageDraft: api: 400")); ok {
		t.Error("an error other than 429 holds the chat")
	}
	p := newPace(limits)
	start := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	p.hold(1, start.Add(wait))
	if p.allow(1, start.Add(2999*time.Millisecond)) {
		t.Error("a draft within the 3 seconds was allowed")
	}
	if !p.allow(2, start) {
		t.Error("a draft to another chat was skipped")
	}
	if !p.allow(1, start.Add(3*time.Second)) {
		t.Error("a draft after the 3 seconds was skipped")
	}
}

func TestASkippedDraftMakesNoCall(t *testing.T) {
	c := unreachable(t)
	c.pace.hold(42, time.Now().Add(time.Hour))
	if err := c.Draft(context.Background(), "42", 7, channel.Draft{Text: "Hi"}); !errors.Is(err, channel.ErrDraftLater) {
		t.Fatalf("Draft of a held chat returned %v, want %v without a call", err, channel.ErrDraftLater)
	}
}

func TestADraftThatCannotReachTelegramIsAnErrorWithoutTheToken(t *testing.T) {
	err := unreachable(t).Draft(context.Background(), "42", 7, channel.Draft{Thinking: "Plan"})
	if err == nil || errors.Is(err, channel.ErrDraftLater) || strings.Contains(err.Error(), strings.Repeat("a", 35)) {
		t.Fatalf("Draft to an unreachable Telegram returned %v, want an error without the token", err)
	}
}
