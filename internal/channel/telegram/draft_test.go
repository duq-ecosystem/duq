package telegram

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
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

// Pipeline: The thinking block comes first, then the answer.
func TestPipelineTheThinkingBlockComesFirstThenTheAnswer(t *testing.T) {
	t.Parallel()
	if got, want := draftOf(t, channel.Draft{Thinking: "Plan", Text: "Hi"}), "<tg-thinking>Plan</tg-thinking>\n\nHi"; got != want {
		t.Errorf("Draft(Plan, Hi) = %q; want %q", got, want)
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
		t.Errorf("Send(%q) sent %q; want one message of that Markdown, without a thinking element", answer, final)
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
		c.Draft(t.Context(), "42", 7, d)
		if calls := r.Calls(); len(calls) != 1 || calls[0].method != "sendMessageDraft" {
			t.Errorf("Draft of %+v made the calls %+v; want the placeholder of sendMessageDraft", d, calls)
		}
	}
}

func TestPipelineTheCompactionDraftShowsTheZenStickerAndAppendsSummarySectionsWithoutRewriting(t *testing.T) {
	t.Parallel()
	sentMsg := sentMessages()
	c, r := recording(t, func(method string) (int, string) {
		if method == "sendSticker" || method == "sendRichMessage" {
			return sentMsg(method)
		}
		return http.StatusOK, acknowledged
	})

	// 1. Initial compacting draft sends sendSticker once + calm fixed header once.
	c.Draft(t.Context(), "42", 7, channel.Draft{Compacting: true})
	calls := r.Calls()
	if len(calls) != 2 || calls[0].method != "sendSticker" || calls[1].method != "sendRichMessageDraft" {
		t.Fatalf("first compacting Draft made calls %+v; want sendSticker then sendRichMessageDraft", calls)
	}
	fileInfo, okInfo := calls[0].body["sticker"].(map[string]any)
	fileSize, okSize := fileInfo["size"].(float64)
	if !okInfo || !okSize || calls[0].body["chat_id"] != "42" || calls[0].body["disable_notification"] != "true" ||
		fileInfo["filename"] != "compaction.tgs" || fileSize < 1000 {
		t.Errorf("sendSticker body = %+v; want chat_id=42, disable_notification=true, compaction.tgs", calls[0].body)
	}
	if got := markdownOf(t, calls[1:])[0]; got != "**Сжимаю контекст…**" {
		t.Errorf("initial compacting draft = %q", got)
	}

	// 2. Stream EVERY byte prefix of a multi-section Markdown summary:
	//    - No duplicate sendRichMessageDraft calls when the caption hasn't changed!
	//    - Every emitted sendRichMessageDraft text is a 100% strict byte-for-byte prefix extension of the previous one!
	summary := strings.Join([]string{
		"**Текущее состояние Duq и подключённых MCP-серверов**",
		"- Duq работает на версии **0.6.0.0**.",
		"  - Вложенный подпункт с очень длинным описанием настроек, секретов и параметров окружения.",
		"",
		"**Obsidian-вольт владельца — структура и правила работы с очень длинным заголовком более семидесяти двух символов для проверки обрезки**",
		"- Заметки ведутся через MCP `vault`.",
		"",
		"## Решения & выполненные действия <prod> `card_claim`",
		"- Выкатили `duq-hub` и граф зависимостей.",
	}, "\n") + "\n"
	for end := 1; end <= len(summary); end++ {
		if end < len(summary) && (summary[end]>>6) == 0b10 {
			continue // skip mid-UTF-8 rune byte offsets
		}
		c.Draft(t.Context(), "42", 7, channel.Draft{Compacting: true, Thinking: summary[:end]})
	}

	calls = r.Calls()
	// Expect exactly 1 sendSticker + 4 distinct sendRichMessageDraft calls (initial header + 3 appended sections)!
	if len(calls) != 5 {
		t.Fatalf("streaming %d bytes of summary made %d calls (%+v); want 5 (1 sticker + 4 deduplicated append-only drafts)", len(summary), len(calls), calls)
	}
	drafts := markdownOf(t, calls[1:])
	for i := 1; i < len(drafts); i++ {
		if !strings.HasPrefix(drafts[i], drafts[i-1]) || drafts[i] == drafts[i-1] {
			t.Errorf("draft %d (%q) does not strictly extend draft %d (%q)", i, drafts[i], i-1, drafts[i-1])
		}
	}
	lastDraft := drafts[len(drafts)-1]
	if strings.Contains(lastDraft, "<tg-thinking>") ||
		!strings.Contains(lastDraft, "  \n· _Текущее состояние Duq и подключённых MCP\\-серверов_  \n· _Obsidian\\-вольт владельца") ||
		!strings.Contains(lastDraft, "…_  \n· _Решения &amp; выполненные действия &lt;prod\\> card\\_claim_") {
		t.Errorf("final compacting draft = %q", lastDraft)
	}

	// 3. Non-compacting draft immediately deletes the sticker message once!
	c.Draft(t.Context(), "42", 7, channel.Draft{})
	calls = r.Calls()
	if len(calls) != 7 || calls[5].method != "deleteMessage" || calls[5].body["message_id"] != float64(101) || calls[6].method != "sendMessageDraft" {
		t.Fatalf("transition out of compaction made calls %+v; want deleteMessage(101) then sendMessageDraft", calls)
	}

	// 4. If Send runs directly while a compaction sticker is active, Send deletes it once before sendRichMessage.
	c.Draft(t.Context(), "42", 8, channel.Draft{Compacting: true})
	if _, err := c.Send(t.Context(), "42", "Готово", 0); err != nil {
		t.Fatalf("Send = %v; want nil", err)
	}
	calls = r.Calls()
	lastTwo := calls[len(calls)-2:]
	if lastTwo[0].method != "deleteMessage" || lastTwo[0].body["message_id"] != float64(102) || lastTwo[1].method != "sendRichMessage" {
		t.Errorf("Send after active compaction sticker made calls %+v; want deleteMessage(102) then sendRichMessage", lastTwo)
	}
}

func TestCompactionStickerEdgeCasesAndMarkdownCleaning(t *testing.T) {
	t.Parallel()
	if got := richDraft(channel.Draft{Compacting: true, Thinking: " \n---\n```md\n### \n"}); got != "**Сжимаю контекст…**" {
		t.Errorf("fences and dividers produced %q; want header alone", got)
	}
	// Flat unindented list without blank lines emits first item, every 10th item, and caps at 6 milestones.
	var flat strings.Builder
	for i := range 70 {
		flat.WriteString("- [x] **Пункт** `card_claim` ")
		flat.WriteByte(byte('A' + (i % 26)))
		flat.WriteByte('\n')
	}
	gotFlat := richDraft(channel.Draft{Compacting: true, Thinking: flat.String()})
	if count := strings.Count(gotFlat, "  \n· _"); count != 6 {
		t.Errorf("70-line flat list produced %d milestones (%q); want 6", count, gotFlat)
	}

	// Replacing a prior draft's sticker and recovering from a cancelled delete on Send.
	sentMsg := sentMessages()
	failDelete := true
	c, r := recording(t, func(method string) (int, string) {
		if method == "sendSticker" || method == "sendRichMessage" {
			return sentMsg(method)
		}
		if method == "deleteMessage" && failDelete {
			return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: message to delete not found"}`
		}
		return http.StatusOK, acknowledged
	})
	log := logged(c)
	c.Draft(t.Context(), "42", 7, channel.Draft{Compacting: true})
	// Switching directly to a new compacting draft ID replaces the previous sticker; "message to delete not found" logs no error.
	c.Draft(t.Context(), "42", 8, channel.Draft{Compacting: true})
	if strings.Contains(log.String(), notShown) {
		t.Errorf("already-deleted sticker logged %s; want no error", log.String())
	}

	// Cancelled Draft(Compacting: false) preserves sticker record so Send deletes it cleanly.
	failDelete = false
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	c.Draft(canceled, "42", 8, channel.Draft{})
	if _, err := c.Send(t.Context(), "42", "Hi", 0); err != nil {
		t.Fatalf("Send = %v; want nil", err)
	}
	calls := r.Calls()
	if calls[len(calls)-2].method != "deleteMessage" || calls[len(calls)-2].body["message_id"] != float64(102) {
		t.Errorf("Send after canceled Draft made %+v; want deleteMessage(102)", calls[len(calls)-2:])
	}
}

// elapse returns when d has passed on the clock of the test's bubble.
func elapse(d time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	<-ctx.Done()
}

// drafted reports whether a Draft to the chat of address reaches r now, the limits of validVariables in force.
func drafted(t *testing.T, c *Channel, r *recorder, address string) bool {
	t.Helper()
	before := len(r.Calls())
	c.Draft(t.Context(), address, 7, channel.Draft{Text: "Hi"})
	return len(r.Calls()) > before
}

// Pipeline: The short limit skips a draft.
func TestTheShortLimitSkipsADraft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, r := recording(t, func(string) (int, string) { return http.StatusOK, `{"ok":true,"result":true}` })
		for i := range 20 {
			if !drafted(t, c, r, "42") {
				t.Fatalf("Draft %d to 42 was skipped; want it made", i+1)
			}
			elapse(100 * time.Millisecond)
		}
		elapse(time.Second)
		if drafted(t, c, r, "42") {
			t.Errorf("the 21st Draft within 5 seconds was made; want it skipped")
		}
		if !drafted(t, c, r, "43") {
			t.Errorf("Draft to another chat was skipped; want it made")
		}
		elapse(2 * time.Second)
		if !drafted(t, c, r, "42") {
			t.Errorf("Draft once the oldest of the 20 was 5 seconds old was skipped; want it made")
		}
	})
}

// Pipeline: The long limit skips a draft.
func TestTheLongLimitSkipsADraft(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c, r := recording(t, func(string) (int, string) { return http.StatusOK, `{"ok":true,"result":true}` })
		for i := range 40 {
			if !drafted(t, c, r, "42") {
				t.Fatalf("Draft %d to 42 was skipped; want it made", i+1)
			}
			elapse(500 * time.Millisecond)
		}
		elapse(5 * time.Second)
		if drafted(t, c, r, "42") {
			t.Errorf("the 41st Draft within 30 seconds was made; want it skipped")
		}
	})
}

// logged makes c log in JSON and returns what it has logged so far.
func logged(c *Channel) *strings.Builder {
	var b strings.Builder
	c.log = slog.New(slog.NewJSONHandler(&b, nil))
	return &b
}

// notShown is the line of the log of a draft that was not shown.
const notShown = `"level":"ERROR","msg":"telegram draft not shown"`

// Pipeline: A 429 holds the drafts of the chat.
func TestA429HoldsTheDraftsOfTheChatWithoutACall(t *testing.T) {
	t.Parallel()
	c, r := recording(t, func(string) (int, string) {
		return http.StatusTooManyRequests, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 3","parameters":{"retry_after":3}}`
	})
	log := logged(c)
	for range 2 {
		c.Draft(t.Context(), "42", 7, channel.Draft{Text: "Hi"})
	}
	if calls := r.Calls(); len(calls) != 1 {
		t.Errorf("two Drafts within the 429's wait made %d calls; want 1", len(calls))
	}
	if got := log.String(); strings.Count(got, `"msg":"telegram draft held"`) != 1 || strings.Contains(got, notShown) {
		t.Errorf("the channel logged %s; want one telegram draft held and no error", got)
	}
}

// Pipeline: A draft Telegram refuses is logged, and the answer is sent.
func TestPipelineADraftTelegramRefusesIsLoggedAndTheAnswerIsSent(t *testing.T) {
	t.Parallel()
	c, r := recording(t, func(method string) (int, string) {
		if method == "sendRichMessageDraft" {
			return http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: RICH_MESSAGE_EMPTY"}`
		}
		return sentMessages()(method)
	})
	log := logged(c)
	c.Draft(t.Context(), "42", 7, channel.Draft{Text: "Hi"})
	if _, err := c.Send(t.Context(), "42", "Hi", 0); err != nil {
		t.Errorf("Send after a refused draft = %v; want nil", err)
	}
	if got := log.String(); strings.Count(got, notShown) != 1 || !strings.Contains(got, "RICH_MESSAGE_EMPTY") {
		t.Errorf("the channel logged %s; want one error telegram draft not shown with Telegram's answer", got)
	}
	if calls := r.Calls(); len(calls) != 2 || calls[1].method != "sendRichMessage" {
		t.Errorf("the channel made the calls %+v; want the draft and then sendRichMessage", calls)
	}
}

func TestADraftThatIsNotShownIsLoggedWithoutTheToken(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, address, holds string
	}{
		{name: "a_draft_that_cannot_reach_Telegram", address: "42", holds: "sendRichMessageDraft"},
		{name: "an_address_that_is_not_a_chat_identifier", address: "abc", holds: `\"abc\"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ch := unreachable(t)
			log := logged(ch)
			ch.Draft(t.Context(), c.address, 7, channel.Draft{Thinking: "Plan", Text: "Hi"})
			if got := log.String(); strings.Count(got, notShown) != 1 || !strings.Contains(got, c.holds) || strings.Contains(got, credential) {
				t.Errorf("the channel logged %s; want one error telegram draft not shown that holds %s, without the token", got, c.holds)
			}
		})
	}
}

// Pipeline: A draft cut short by the end of its call is not logged.
func TestPipelineADraftCutShortByTheEndOfItsCallIsNotLogged(t *testing.T) {
	t.Parallel()
	c := through(t, stalled{})
	log := logged(c)
	ctx, end := context.WithCancel(t.Context())
	end()
	c.Draft(ctx, "42", 7, channel.Draft{Text: "Hi"})
	if got := log.String(); got != "" {
		t.Errorf("the channel logged %s; want nothing of a draft its caller ended", got)
	}
}

// draftOf returns the Markdown of the rich draft Draft sends to Telegram for d.
func draftOf(t *testing.T, d channel.Draft) string {
	t.Helper()
	c, r := recording(t, func(string) (int, string) { return http.StatusOK, acknowledged })
	c.Draft(t.Context(), "42", 7, d)
	drafts := markdownOf(t, r.Calls())
	if len(drafts) != 1 {
		t.Fatalf("Draft of %+v sent the drafts %q; want one", d, drafts)
	}
	return drafts[0]
}

// Pipeline: A draft with a block being written fits in one message.
func TestPipelineADraftWithABlockBeingWrittenFitsInOneMessage(t *testing.T) {
	t.Parallel()
	answer := strings.Repeat("*", richLimit)
	if got := draftOf(t, channel.Draft{Text: answer}); len(units(got)) > richLimit {
		t.Errorf("Draft of an answer of %d marks sent %d units; want at most %d", richLimit, len(units(got)), richLimit)
	}
}

func TestADraftShowsItsFinishedBlocksAsMarkdownAndTheBlockBeingWrittenAsItsCharacters(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, answer, want string }{
		{name: "Pipeline_The_block_being_written_is_shown_as_its_characters", answer: "Here is **bold", want: `Here is \*\*bold`},
		{name: "Pipeline_A_finished_block_is_shown_as_its_Markdown", answer: "It is **bold**.\n\nAnd `co", want: "It is **bold**.\n\nAnd \\`co"},
		{name: "Pipeline_A_draft_that_names_a_price_shows_the_price", answer: "It costs $5", want: `It costs \$5`},
		{name: "Pipeline_A_character_that_writes_no_mark_is_shown_as_it_is", answer: `Well, "it's" 50% {a/b}; ok? @me ^ go: (now!`, want: `Well, "it's" 50% {a/b}; ok? @me ^ go: (now!`},
		{name: "a_list_being_written", answer: "1. **Apple**\n2. **", want: "1\\. \\*\\*Apple\\*\\*  \n2\\. \\*\\*"},
		{name: "a_finished_list", answer: "- a\n- **b**\n\nNext", want: "- a  \n- **b**\n\nNext"},
		{name: "a_code_block_being_written", answer: "Run:\n\n```go\n\tx := 1\n\nfmt", want: "Run:\n\n\\`\\`\\`go  \nx :\\= 1\n\nfmt"},
		{name: "a_finished_code_block", answer: "```go\nx := 1\n\ny\n```\n\nDone", want: "```go\nx := 1\n\ny\n```\n\nDone"},
		{name: "an_indented_line_being_written", answer: "Text\n\n    code", want: "Text\n\ncode"},
		{name: "a_tag_being_written", answer: "<details><summary>S", want: `&lt;details\>&lt;summary\>S`},
		{name: "a_marker_alone", answer: "- ", want: `\- `},
		{name: "a_code_block_of_tildes_being_written", answer: "~~~\nx\n\ny", want: "\\~\\~\\~  \nx\n\ny"},
		{name: "a_finished_code_block_of_four_backticks", answer: "````\n```\nx\n\ny\n````\n\nDone", want: "````\n```\nx\n\ny\n````\n\nDone"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := draftOf(t, channel.Draft{Text: c.answer}); got != c.want {
				t.Errorf("Draft of %q sent %q; want %q", c.answer, got, c.want)
			}
		})
	}
}

// escapes matches a backslash with the character it makes plain, and the entity of a character that opens HTML.
var escapes = regexp.MustCompile(`\\.|&(amp|lt);`)

// Pipeline: No prefix of an answer drafts an unfinished construct.
func TestPipelineNoPrefixOfAnAnswerDraftsAnUnfinishedConstruct(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{
		"1. **Apple**\n2. **Mango**\n\n3. __Fig__ costs $5 and $$x^2$$",
		"- [ ] buy ~~now~~\n- [x] ==sold==\n\n||secret|| and `code` and [a link](https://t.me/)",
		"# Fruits\n\n## Sweet\nApple\n\n---\n\n>Apple\n>\n>Mango",
		"Run:\n\n```go\nfmt.Println(1)\n\nfmt.Println(2)\n```\n\nDone",
		"| a | b |\n|:--|--:|\n| 1 | 2 |\n\n<details open><summary>S</summary>\n\nText[^1]\n\n</details>",
	} {
		final := sent(t, answer)[0]
		for end := 1; end <= len(answer); end++ {
			got := draftOf(t, channel.Draft{Text: answer[:end]})
			same := 0
			for same < len(got) && same < len(final) && got[same] == final[same] {
				same++
			}
			finished := ""
			if end := strings.LastIndex(got[:same], "\n\n"); end >= 0 {
				finished = got[:end+2]
			}
			if strings.Count("\n"+finished, "\n```")%2 != 0 {
				t.Errorf("Draft of %q sent %q, whose finished blocks %q end inside a code block; want whole blocks", answer[:end], got, finished)
			}
			if written := escapes.ReplaceAllString(got[len(finished):], "x"); channel.Plain(written) != written {
				t.Errorf("Draft of %q sent %q, whose block being written holds a mark that is not escaped", answer[:end], got)
			}
		}
	}
}
