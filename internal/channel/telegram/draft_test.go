package telegram

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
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
		{name: "the_latest_paragraph_is_whole", reasoning: "First step.\n\n" + long, want: strings.TrimSpace(long)},
		{name: "an_empty_paragraph_after_the_last_is_passed_over", reasoning: "First step.\n\n", want: "First step."},
		{name: "white_space_around_a_paragraph_is_trimmed", reasoning: "  Plan the answer \n", want: "Plan the answer"},
		{name: "a_line_break_inside_a_paragraph_is_kept", reasoning: "One line\nthe next", want: "One line\nthe next"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got, want := draftOf(t, channel.Draft{Thinking: c.reasoning}), "<tg-thinking>"+c.want+"</tg-thinking>"; got != want {
				t.Errorf("Draft of the reasoning %q sent %q; want %q", c.reasoning, got, want)
			}
		})
	}
}

func TestPipelineTheThinkingTextIsTheLatestParagraphInFull(t *testing.T) {
	t.Parallel()
	d := channel.Draft{Thinking: "First step.\n\nSecond, a < b isn't \"c\""}
	if got, want := draftOf(t, d), "<tg-thinking>Second, a &lt; b isn&#39;t &#34;c&#34;</tg-thinking>"; got != want {
		t.Errorf("Draft of %+v sent %q; want %q", d, got, want)
	}
}

func TestPipelineTheThinkingIsCutOnlyAtTelegramsLimit(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat("a", 4096)
	room := richLimit - len("<tg-thinking></tg-thinking>\n\n") - 4096
	for _, c := range []struct {
		name, character string
		units           int
	}{
		{name: "a_character_of_one_unit", character: "я", units: 1},
		{name: "a_character_outside_the_bmp", character: "😀", units: 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fits := strings.Repeat(c.character, room/c.units)
			if got := draftOf(t, channel.Draft{Thinking: fits, Text: answer}); got != "<tg-thinking>"+fits+"</tg-thinking>\n\n"+answer {
				t.Errorf("Draft of a thought that fits beside the answer sent %d bytes; want the thought whole and the answer", len(got))
			}
			cutShort := strings.Repeat(c.character, (room-1)/c.units) + "…"
			got := draftOf(t, channel.Draft{Thinking: fits + c.character, Text: answer})
			if got != "<tg-thinking>"+cutShort+"</tg-thinking>\n\n"+answer || len(units(got)) != richLimit {
				t.Errorf("Draft of a thought one character too long sent %d units; want its first %d units and … and the answer, %d units",
					len(units(got)), room-1, richLimit)
			}
		})
	}
}

func TestPipelineAThoughtOfCharactersWrittenAsEntitiesStaysInsideTheLimit(t *testing.T) {
	t.Parallel()
	got := draftOf(t, channel.Draft{Thinking: strings.Repeat("&", richLimit)})
	if len(units(got)) > richLimit || !strings.HasSuffix(got, "…</tg-thinking>") ||
		strings.Count(got, "&") != strings.Count(got, "&amp;") || strings.Count(got, "&") == 0 {
		t.Errorf("Draft of %d characters & sent %d units ending %q; want at most %d units of whole &amp; ending with …</tg-thinking>",
			richLimit, len(units(got)), got[max(0, len(got)-20):], richLimit)
	}
}

func TestPipelineTheThinkingIsLeftOutWhenTheAnswerFillsTheDraft(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat("a", richLimit)
	if got := draftOf(t, channel.Draft{Thinking: "Plan", Text: answer}); got != answer {
		t.Errorf("Draft of an answer of %d letters sent %d bytes; want the answer alone", richLimit, len(got))
	}
}

func TestPipelineTheFinalMessageIsTheRichMessageOfTheDraftsAnswer(t *testing.T) {
	t.Parallel()
	const answer = "Here is **bold** text"
	if final := sent(t, answer); len(final) != 1 || final[0] != answer {
		t.Errorf("Send(%q) sent %q; want one message of that Markdown", answer, final)
	}
	if got, want := draftOf(t, channel.Draft{Thinking: "Plan", Text: answer}), "<tg-thinking>Plan</tg-thinking>\n\n"+answer; got != want {
		t.Errorf("Draft of %q with the thinking sent %q; want %q: the final message after the thinking element", answer, got, want)
	}
}

func TestPipelineTheDraftOfALongAnswerIsItsFirstMessage(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat(line+"\n", 40)
	final := sent(t, answer)
	if len(final) != 2 {
		t.Fatalf("Send of a long answer sent %d messages; want 2", len(final))
	}
	if got := draftOf(t, channel.Draft{Text: answer}); got != final[0] {
		t.Errorf("Draft of a long answer sent %d bytes; want the first message's %d", len(got), len(final[0]))
	}
}

func TestNothingToShowIsThePlaceholder(t *testing.T) {
	t.Parallel()
	for _, d := range []channel.Draft{{}, {Thinking: " \n"}, {Text: " \n"}} {
		c, r := recording(t, func(string) (int, string) { return http.StatusOK, `{"ok":true,"result":true}` })
		if err := c.Draft(t.Context(), "42", 7, d); err != nil {
			t.Errorf("Draft of %+v = %v; want nil", d, err)
		}
		if calls := r.Calls(); len(calls) != 1 || calls[0].method != "sendMessageDraft" {
			t.Errorf("Draft of %+v made the calls %+v; want the placeholder of sendMessageDraft", d, calls)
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
		t.Fatalf("Draft to %s = %v; want nil or %v", address, err, channel.ErrDraftLater)
	}
	return err == nil
}

func TestTheShortLimitSkipsADraft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, _ := recording(t, func(string) (int, string) { return http.StatusOK, `{"ok":true,"result":true}` })
		for i := range 20 {
			if !drafted(t, c, "42") {
				t.Fatalf("Draft %d to 42 = %v; want it made", i+1, channel.ErrDraftLater)
			}
			elapse(100 * time.Millisecond)
		}
		elapse(time.Second)
		if drafted(t, c, "42") {
			t.Errorf("the 21st Draft within 5 seconds was made; want %v", channel.ErrDraftLater)
		}
		if !drafted(t, c, "43") {
			t.Errorf("Draft to another chat = %v; want it made", channel.ErrDraftLater)
		}
		elapse(2 * time.Second)
		if !drafted(t, c, "42") {
			t.Errorf("Draft once the oldest of the 20 was 5 seconds old = %v; want it made", channel.ErrDraftLater)
		}
	})
}

func TestTheLongLimitSkipsADraft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, _ := recording(t, func(string) (int, string) { return http.StatusOK, `{"ok":true,"result":true}` })
		for i := range 40 {
			if !drafted(t, c, "42") {
				t.Fatalf("Draft %d to 42 = %v; want it made", i+1, channel.ErrDraftLater)
			}
			elapse(500 * time.Millisecond)
		}
		elapse(5 * time.Second)
		if drafted(t, c, "42") {
			t.Errorf("the 41st Draft within 30 seconds was made; want %v", channel.ErrDraftLater)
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
			t.Errorf("Draft refused with 429 returned %v; want %v", err, channel.ErrDraftLater)
		}
	}
	if calls := r.Calls(); len(calls) != 1 {
		t.Errorf("two Drafts within the 429's wait made %d calls; want 1", len(calls))
	}
}

func TestADraftThatCannotReachTelegramIsAnErrorWithoutTheToken(t *testing.T) {
	t.Parallel()
	for _, d := range []channel.Draft{{}, {Thinking: "Plan", Text: "Hi"}} {
		err := unreachable(t).Draft(t.Context(), "42", 7, d)
		if err == nil || errors.Is(err, channel.ErrDraftLater) || strings.Contains(err.Error(), credential) {
			t.Errorf("Draft of %+v to an unreachable Telegram returned %v; want an error, not %v, without the token", d, err, channel.ErrDraftLater)
		}
	}
}

// draftOf returns the Markdown of the rich draft Draft sends to Telegram for d.
func draftOf(t *testing.T, d channel.Draft) string {
	t.Helper()
	c, r := recording(t, func(string) (int, string) { return http.StatusOK, acknowledged })
	if err := c.Draft(t.Context(), "42", 7, d); err != nil {
		t.Fatalf("Draft of %+v = %v; want nil", d, err)
	}
	drafts := markdownOf(t, r.Calls())
	if len(drafts) != 1 {
		t.Fatalf("Draft of %+v sent the drafts %q; want one", d, drafts)
	}
	return drafts[0]
}

func TestPipelineADraftWithItsMarksClosedFitsInOneMessage(t *testing.T) {
	t.Parallel()
	answer := "**" + strings.Repeat("a", richLimit-2)
	if got := draftOf(t, channel.Draft{Text: answer}); len(units(got)) > richLimit {
		t.Errorf("Draft of an answer of %d units with an open mark sent %d units; want at most %d", richLimit, len(units(got)), richLimit)
	}
}

// Pipeline: A list item that has only its marker is left out of the draft.
func TestPipelineAListItemThatHasOnlyItsMarkerIsLeftOutOfTheDraft(t *testing.T) {
	t.Parallel()
	if got := draftOf(t, channel.Draft{Text: "1. **Apple**\n2. **"}); got != "1. **Apple**" {
		t.Errorf("Draft of a list whose second item has only its marker sent %q; want %q", got, "1. **Apple**")
	}
}

// Pipeline: A draft of a marker alone is the thinking.
func TestPipelineADraftOfAMarkerAloneIsTheThinking(t *testing.T) {
	t.Parallel()
	if got, want := draftOf(t, channel.Draft{Thinking: "Plan", Text: "- "}), "<tg-thinking>Plan</tg-thinking>"; got != want {
		t.Errorf("Draft of the thinking and a marker alone sent %q; want %q", got, want)
	}
	c, r := recording(t, func(string) (int, string) { return http.StatusOK, acknowledged })
	if err := c.Draft(t.Context(), "42", 7, channel.Draft{Text: "1."}); err != nil {
		t.Fatalf("Draft of a marker alone = %v; want nil", err)
	}
	if calls := r.Calls(); len(calls) != 1 || calls[0].method != "sendMessageDraft" {
		t.Errorf("Draft of a marker alone made the calls %+v; want the placeholder of sendMessageDraft", calls)
	}
}

// openersOnly reports whether line is a line of a code fence, or each of its words is a block opener of Telegram's
// rich Markdown: a bullet, a number and a dot, a task box, one to six #, or a >.
func openersOnly(line string) bool {
	if strings.HasPrefix(line, fence) {
		return true
	}
	for _, word := range strings.Fields(strings.NewReplacer(">", " > ", "[ ]", "[x]").Replace(line)) {
		number, dotted := strings.CutSuffix(word, ".")
		_, err := strconv.Atoi(number)
		heading := strings.Trim(word, "#") == "" && len(word) <= 6
		if !slices.Contains([]string{"-", "*", "+", ">", "[x]"}, word) && !heading && (!dotted || err != nil) {
			return false
		}
	}
	return true
}

// Pipeline: No prefix of an answer drafts a block of only its openers.
func TestPipelineNoPrefixOfAnAnswerDraftsABlockOfOnlyItsOpeners(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{
		"1. **Apple**\n2. **Mango**\n3. **Fig**",
		"- **Apple**\n- *Mango*\n+ Fig\n* Pear",
		"- [ ] buy\n- [x] sold",
		"# Fruits\n\n## Sweet\nApple",
		">Apple\n>\n>Mango",
		"```go\nfmt.Println(1)\n```\n\nDone",
		"1. Fruits\n   - Apple\n   - > Mango\n> - Fig",
	} {
		for end := 1; end <= len(answer); end++ {
			prefix := answer[:end]
			got := draftOf(t, channel.Draft{Thinking: "Plan", Text: prefix})
			lines := strings.Split(strings.TrimPrefix(got, "<tg-thinking>Plan</tg-thinking>"), "\n")
			fences := 0
			for _, line := range lines[:len(lines)-1] {
				if strings.HasPrefix(line, fence) {
					fences++
				}
			}
			last := lines[len(lines)-1]
			if last != "" && openersOnly(last) && fences%2 == 0 {
				t.Errorf("Draft of %q sent %q, whose last line opens a block and holds nothing; want that line left out", prefix, got)
			}
		}
	}
}

func TestADraftClosesTheMarksTheAnswerLeftOpen(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, answer, want string }{
		{name: "bold", answer: "Here is **bold", want: "Here is **bold**"},
		{name: "bold_over_a_line", answer: "**One\ntwo ", want: "**One  \ntwo**"},
		{name: "a_formula", answer: "Then $$x^2 +", want: "Then $$x^2 +$$"},
		{name: "Pipeline_A_draft_that_names_a_price_gains_no_dollar_sign", answer: "It costs $5", want: "It costs $5"},
		{name: "marks_in_their_order", answer: "~~struck **bold", want: "~~struck **bold**~~"},
		{name: "a_mark_just_opened", answer: "Here is **", want: "Here is"},
		{name: "closed_marks", answer: "**a** and $x$ and ~~b~~", want: "**a** and $x$ and ~~b~~"},
		{name: "an_earlier_paragraph", answer: "a ** b\n\nnext", want: "a ** b\n\nnext"},
		{name: "a_code_span", answer: "`a ** b` and `c", want: "`a ** b` and `c`"},
		{name: "an_escaped_mark", answer: `2 \*\* 3`, want: `2 \*\* 3`},
		{name: "a_code_block", answer: "```\na ** b", want: "```\na ** b"},
		{name: "a_mark_before_white_space", answer: "if a == b || c", want: "if a == b || c"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := draftOf(t, channel.Draft{Text: c.answer}); got != c.want {
				t.Errorf("Draft of %q sent %q; want %q", c.answer, got, c.want)
			}
		})
	}
}
