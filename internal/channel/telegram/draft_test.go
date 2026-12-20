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
	"unicode/utf8"

	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"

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
			if got := thinkingLine(c.reasoning); got != c.want {
				t.Fatalf("thinkingLine(%q) = %q, want %q", c.reasoning, got, c.want)
			}
		})
	}
}

// thinkingText returns the text of the thinking block the rich draft of d begins with.
func thinkingText(t *testing.T, d channel.Draft) string {
	t.Helper()
	params, err := richDraft(42, 7, d)
	if err != nil {
		t.Fatal(err)
	}
	block, ok := params.RichMessage.Blocks[0].(*telego.InputRichBlockThinking)
	if !ok {
		t.Fatalf("the first block is %T, want the thinking block", params.RichMessage.Blocks[0])
	}
	text, ok := block.Text.(*telego.RichTextPlain)
	if !ok {
		t.Fatalf("the thinking block's text is %T, want plain text", block.Text)
	}
	return string(*text)
}

func TestTheThinkingIsCutOnlyAtTelegramsLimit(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat("a", 4096)
	room := richLimit - 4096
	fits := strings.Repeat("я", room)
	if got := thinkingText(t, channel.Draft{Thinking: fits, Text: answer}); got != fits {
		t.Errorf("a thought that fits beside the answer is %d characters, want all %d", utf8.RuneCountInString(got), room)
	}
	got := thinkingText(t, channel.Draft{Thinking: fits + "я", Text: answer})
	if want := strings.Repeat("я", room-1) + "…"; got != want {
		t.Errorf("a thought one character too long is %d characters ending with %q, want %d ending with …",
			utf8.RuneCountInString(got), got[len(got)-3:], room)
	}
}

func TestTheThinkingBlockComesFirstThenTheAnswer(t *testing.T) {
	t.Parallel()
	params, err := richDraft(42, 7, channel.Draft{Thinking: "Plan", Text: "Hi"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"chat_id":42,"draft_id":7,"rich_message":{"blocks":[{"type":"thinking","text":"Plan"},` +
		`{"type":"paragraph","text":"Hi"}]}}`
	if string(got) != want {
		t.Fatalf("the draft is %s, want %s", got, want)
	}
}

func TestNothingToShowIsThePlaceholder(t *testing.T) {
	t.Parallel()
	for _, d := range []channel.Draft{{}, {Thinking: " \n"}, {Text: "#"}} {
		params, err := richDraft(42, 7, d)
		if err != nil || params != nil {
			t.Errorf("richDraft(%+v) = %+v, %v, want none: the placeholder", d, params, err)
		}
	}
}

func TestEveryMarkOfTheFinalMessageHasItsRichForm(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, markdown string
		final          formatted
		rich           string
	}{
		{"a heading is bold", "# Title",
			formatted{"Title", []telego.MessageEntity{entity("bold", 0, 5)}},
			`[{"type":"paragraph","text":{"type":"bold","text":"Title"}}]`},
		{"bold", "a **b** c",
			formatted{"a b c", []telego.MessageEntity{entity("bold", 2, 1)}},
			`[{"type":"paragraph","text":["a ",{"type":"bold","text":"b"}," c"]}]`},
		{"italic", "*i*",
			formatted{"i", []telego.MessageEntity{entity("italic", 0, 1)}},
			`[{"type":"paragraph","text":{"type":"italic","text":"i"}}]`},
		{"strikethrough", "~~s~~",
			formatted{"s", []telego.MessageEntity{entity("strikethrough", 0, 1)}},
			`[{"type":"paragraph","text":{"type":"strikethrough","text":"s"}}]`},
		{"code", "`c`",
			formatted{"c", []telego.MessageEntity{entity("code", 0, 1)}},
			`[{"type":"paragraph","text":{"type":"code","text":"c"}}]`},
		{"a web link", "[t](https://example.com)",
			formatted{"t", []telego.MessageEntity{link(0, 1, "https://example.com")}},
			`[{"type":"paragraph","text":{"type":"url","text":"t","url":"https://example.com"}}]`},
		{"a link that is not a web address", "[t](./doc)",
			formatted{"t (./doc)", nil},
			`[{"type":"paragraph","text":"t (./doc)"}]`},
		{"a bullet list", "- a\n- b",
			formatted{"• a\n• b", nil},
			`[{"type":"paragraph","text":"• a\n• b"}]`},
		{"a task list", "- [x] a\n- [ ] b",
			formatted{"• ☑ a\n• ☐ b", nil},
			`[{"type":"paragraph","text":"• ☑ a\n• ☐ b"}]`},
		{"a quotation", "> one\n>\n> two",
			formatted{"one\n\ntwo", []telego.MessageEntity{entity("blockquote", 0, 8)}},
			`[{"type":"blockquote","blocks":[{"type":"paragraph","text":"one\n\ntwo"}]}]`},
		{"a fenced code block with a language", "```go\nx := 1\n```",
			formatted{"x := 1", []telego.MessageEntity{{Type: "pre", Offset: 0, Length: 6, Language: "go"}}},
			`[{"type":"pre","text":"x := 1","language":"go"}]`},
		{"a table", "| a | b |\n|---|---|\n| 1 | 2 |",
			formatted{"a | b\n--+--\n1 | 2", []telego.MessageEntity{entity("pre", 0, 17)}},
			`[{"type":"pre","text":"a | b\n--+--\n1 | 2"}]`},
		{"a thematic break", "a\n\n---\n\nb",
			formatted{"a\n\n———\n\nb", nil},
			`[{"type":"paragraph","text":"a\n\n———\n\nb"}]`},
		{"paragraphs around a code block", "Intro\n\n```\ncode\n```\n\nOutro",
			formatted{"Intro\n\ncode\n\nOutro", []telego.MessageEntity{entity("pre", 7, 4)}},
			`[{"type":"paragraph","text":"Intro"},{"type":"pre","text":"code"},{"type":"paragraph","text":"Outro"}]`},
		{"nested marks", "**bold *both***",
			formatted{"bold both", []telego.MessageEntity{entity("bold", 0, 9), entity("italic", 5, 4)}},
			`[{"type":"paragraph","text":{"type":"bold","text":["bold ",{"type":"italic","text":"both"}]}}]`},
		{"code inside bold", "**a `c` b**",
			formatted{"a c b", []telego.MessageEntity{entity("bold", 0, 2), entity("code", 2, 1), entity("bold", 3, 2)}},
			`[{"type":"paragraph","text":[{"type":"bold","text":"a "},{"type":"code","text":"c"},` +
				`{"type":"bold","text":" b"}]}]`},
		{"a link inside a quotation", "> see [x](https://e.com) now",
			formatted{"see x now", []telego.MessageEntity{
				entity("blockquote", 0, 4), link(4, 1, "https://e.com"),
				entity("blockquote", 5, 4),
			}},
			`[{"type":"blockquote","blocks":[{"type":"paragraph","text":"see "}]},` +
				`{"type":"paragraph","text":{"type":"url","text":"x","url":"https://e.com"}},` +
				`{"type":"blockquote","blocks":[{"type":"paragraph","text":" now"}]}]`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			final := format(c.markdown)
			if !reflect.DeepEqual(final, c.final) {
				t.Fatalf("the final message of %q is %+v, want %+v", c.markdown, final, c.final)
			}
			blocks, err := rich(final)
			if err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(blocks)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.rich {
				t.Fatalf("the rich form of %q is %s, want %s", c.markdown, got, c.rich)
			}
		})
	}
}

func TestAnEntityWithoutARichFormIsAnError(t *testing.T) {
	t.Parallel()
	for _, f := range []formatted{
		{"a", []telego.MessageEntity{entity("spoiler", 0, 1)}},
		{"abc", []telego.MessageEntity{entity("bold", 0, 2), entity("italic", 1, 2)}},
		{"ab", []telego.MessageEntity{entity("bold", 0, 2), entity("pre", 0, 1)}},
	} {
		if _, err := rich(f); err == nil {
			t.Errorf("rich(%+v) made blocks, want an error", f)
		}
	}
}

// answerJSON returns the answer's blocks of the rich draft of markdown, as JSON.
func answerJSON(t *testing.T, markdown string) string {
	t.Helper()
	params, err := richDraft(42, 7, channel.Draft{Text: markdown})
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(params.RichMessage.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func TestAnUnclosedMarkIsDrawnAsText(t *testing.T) {
	t.Parallel()
	if got, want := answerJSON(t, "Here is **bold"), `[{"type":"paragraph","text":"Here is **bold"}]`; got != want {
		t.Errorf("the draft of an unclosed mark is %s, want %s", got, want)
	}
	want := `[{"type":"paragraph","text":["Here is ",{"type":"bold","text":"bold"}," text"]}]`
	if got := answerJSON(t, "Here is **bold** text"); got != want {
		t.Errorf("the draft of a closed mark is %s, want %s", got, want)
	}
}

func TestTheDraftOfALongAnswerIsItsFirstMessage(t *testing.T) {
	t.Parallel()
	answer := "**" + strings.Repeat("a", 30000) + "**\n" + strings.Repeat("b", 30000)
	final, err := messages(42, answer)
	if err != nil {
		t.Fatal(err)
	}
	if len(final) != 2 {
		t.Fatalf("the answer is sent as %d messages, want 2", len(final))
	}
	want, err := json.Marshal(final[0].RichMessage.Blocks)
	if err != nil {
		t.Fatal(err)
	}
	if got := answerJSON(t, answer); got != string(want) {
		t.Fatalf("the draft of a long answer is %d bytes of JSON, want the first message's %d", len(got), len(want))
	}
}

func TestTheFinalMessageIsTheRichMessageOfTheDraftsAnswer(t *testing.T) {
	t.Parallel()
	final, err := messages(42, "Here is **bold** text")
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(final)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"chat_id":42,"rich_message":{"blocks":[{"type":"paragraph","text":["Here is ",` +
		`{"type":"bold","text":"bold"}," text"]}]}}]`
	if string(got) != want {
		t.Fatalf("the final messages are %s, want %s", got, want)
	}
	draft, err := richDraft(42, 7, channel.Draft{Thinking: "Plan", Text: "Here is **bold** text"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(draft.RichMessage.Blocks[1:], final[0].RichMessage.Blocks) {
		t.Fatal("the final message's blocks are not the draft's blocks after its thinking block")
	}
}

func TestTheThinkingIsLeftOutWhenTheAnswerFillsTheDraft(t *testing.T) {
	t.Parallel()
	params, err := richDraft(42, 7, channel.Draft{Thinking: "Plan", Text: strings.Repeat("a", richLimit)})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := params.RichMessage.Blocks[0].(*telego.InputRichBlockThinking); ok || len(params.RichMessage.Blocks) != 1 {
		t.Fatalf("the draft of an answer of %d characters has %d blocks, the first %T, want the answer alone",
			richLimit, len(params.RichMessage.Blocks), params.RichMessage.Blocks[0])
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

func TestA429HoldsTheDraftsOfTheChat(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	c := unreachable(t)
	c.pace.hold(42, time.Now().Add(time.Hour))
	if err := c.Draft(context.Background(), "42", 7, channel.Draft{Text: "Hi"}); !errors.Is(err, channel.ErrDraftLater) {
		t.Fatalf("Draft of a held chat returned %v, want %v without a call", err, channel.ErrDraftLater)
	}
}

func TestADraftThatCannotReachTelegramIsAnErrorWithoutTheToken(t *testing.T) {
	t.Parallel()
	for _, d := range []channel.Draft{{}, {Thinking: "Plan", Text: "Hi"}} {
		err := unreachable(t).Draft(context.Background(), "42", 7, d)
		if err == nil || errors.Is(err, channel.ErrDraftLater) || strings.Contains(err.Error(), strings.Repeat("a", 35)) {
			t.Fatalf("Draft of %+v to an unreachable Telegram returned %v, want an error without the token", d, err)
		}
	}
}
