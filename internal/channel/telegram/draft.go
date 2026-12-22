package telegram

import (
	"context"
	"html"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Drafts = (*Channel)(nil)

// Draft shows d in the private chat whose decimal identifier is address as the draft id: one rich draft of the latest
// paragraph of the thinking in Telegram's thinking element, followed by the answer as the first message of the final
// answer would show it; Telegram's "Thinking…" placeholder while there is nothing to show. A draft the published
// limits of the chat or the retry_after of an earlier 429 do not allow now is ErrDraftLater without a call; a draft
// Telegram refuses with a 429 is ErrDraftLater.
func (c *Channel) Draft(ctx context.Context, address string, id int64, d channel.Draft) error {
	chatID, err := chat(address)
	if err != nil {
		return err
	}
	if !c.pace.allow(chatID, time.Now()) {
		return channel.ErrDraftLater
	}
	if text := richDraft(d); text == "" {
		err = c.bot.SendMessageDraft(ctx, &telego.SendMessageDraftParams{ChatID: chatID, DraftID: int(id)})
	} else {
		err = c.bot.SendRichMessageDraft(ctx, &telego.SendRichMessageDraftParams{
			ChatID: chatID, DraftID: int(id), RichMessage: telego.InputRichMessage{Markdown: text},
		})
	}
	if wait, ok := retryAfter(err); ok {
		c.pace.hold(chatID, time.Now().Add(wait))
		c.log.Warn("telegram draft held", "retry_after", wait)
		return channel.ErrDraftLater
	}
	return err
}

// The tags of Telegram's thinking element.
const (
	thinkingOpen  = "<tg-thinking>"
	thinkingClose = "</tg-thinking>"
)

// richDraft returns the Markdown of the rich draft that shows d: Telegram's thinking element with the latest paragraph
// of the thinking, its &, <, >, ' and " written as entities, then the first message of the answer so far with its open
// marks closed, the cut made after the closing so that the marks count in the limit; nothing when there is nothing to
// show. The paragraph is cut so that the whole draft, the tags and the empty line counted, fits in one rich message.
func richDraft(d channel.Draft) string {
	answer := cutMarkdown(closeMarks(hardBreaks(d.Text)))[0]
	room := richLimit - len(units(answer)) - len(thinkingOpen+thinkingClose+"\n\n")
	thinking := escapedWithin(thinkingParagraph(d.Thinking), room)
	if thinking == "" && strings.TrimSpace(answer) == "" {
		return ""
	}
	if thinking == "" {
		return answer
	}
	element := thinkingOpen + thinking + thinkingClose
	if answer == "" {
		return element
	}
	return element + "\n\n" + answer
}

// closeMarks returns answer, the Markdown of a draft, as Telegram can draw it while it is written: without the white
// space it ends with and its last lines that only open blocks, and with the marks its last paragraph opened and has
// not closed closed at its end, the latest first: Telegram refuses a block that holds nothing, and shows an open mark
// as its characters, or an open formula as an empty place. A mark that ends the answer is left out instead. Inside a
// fenced code block no mark and no line is changed.
func closeMarks(answer string) string {
	text := withoutOpeners(answer)
	for _, mark := range slices.Backward(openMarks(answer)) {
		if opened, ok := strings.CutSuffix(text, mark); ok {
			text = withoutOpeners(opened)
		} else {
			text += mark
		}
	}
	return text
}

// blockOpeners matches a line made only of the block openers of Telegram's rich Markdown
// (https://core.telegram.org/bots/api#rich-markdown-style), nested in any order, with white space: the marker of a
// list item, with a task box, a heading's #, a quotation's >, and last an opening code fence with its language.
var blockOpeners = regexp.MustCompile(`^(?:[ \t]*(?:(?:[-*+]|[0-9]{1,9}\.)(?:[ \t]+\[[ xX]\])?(?:[ \t]|$)|#{1,6}(?:[ \t]|$)|>))*[ \t]*(?:` +
	fence + "[^`" + `\s]*)?$`)

// withoutOpeners returns text without the white space it ends with and, outside a fenced code block, without its
// last lines that only open blocks.
func withoutOpeners(text string) string {
	text = strings.TrimRightFunc(text, unicode.IsSpace)
	for text != "" {
		cut := strings.LastIndex(text, "\n") + 1
		if strings.Count("\n"+text[:cut], "\n"+fence)%2 == 1 || !blockOpeners.MatchString(text[cut:]) {
			return text
		}
		text = strings.TrimRightFunc(text[:cut], unicode.IsSpace)
	}
	return text
}

// openMarks returns the marks the last paragraph of answer opened and has not closed, in the order they were opened;
// none when answer ends inside a fenced code block.
func openMarks(answer string) []string {
	var open []string
	inside := false
	lines := strings.Split(answer, "\n")
	for n, line := range lines {
		switch {
		case strings.HasPrefix(line, fence):
			inside, open = !inside, nil
		case inside || strings.TrimSpace(line) == "":
			open = nil
		default:
			open = lineMarks(line, open, n == len(lines)-1)
		}
	}
	return open
}

// lineMarks returns open, the marks open before line, after line, the last of the answer when last. A mark opens
// before a character that is not white space, or at the end of the answer, and closes after one; inside a code span
// only a backtick counts, and closes it; outside one a mark after a backslash is a character. A single *, _ or $ is
// no mark: it is also a bullet, a character of a name and the sign of a price.
func lineMarks(line string, open []string, last bool) []string {
	for i := 0; ; {
		span := len(open) > 0 && open[len(open)-1] == "`"
		at, mark := nextMark(line, i, span)
		if mark == "" {
			return open
		}
		after := at + len(mark)
		closes := span || (at > 0 && line[at-1] != ' ')
		if j := slices.Index(open, mark); j >= 0 && closes {
			open = open[:j]
		} else if !span && opens(line, after, last) {
			open = append(open, mark)
		}
		i = after
	}
}

// opens reports whether a mark of line that ends at after opens a run: before a character that is not white space,
// or at the end of the answer, line being its last when last.
func opens(line string, after int, last bool) bool {
	if after == len(line) {
		return last
	}
	return line[after] != ' '
}

// nextMark returns where the first mark of line from i is, and the mark; no mark when line has none from i.
func nextMark(line string, i int, span bool) (int, string) {
	for ; i < len(line); i++ {
		if line[i] == '\\' && !span {
			i++
			continue
		}
		if mark := markAt(line[i:], span); mark != "" {
			return i, mark
		}
	}
	return len(line), ""
}

// markAt returns the mark of Telegram's Markdown that opens and closes a run inside a paragraph which s begins with
// (https://core.telegram.org/bots/api#rich-markdown-style), only a backtick inside a code span; empty when it begins
// with none.
func markAt(s string, span bool) string {
	for _, mark := range []string{"$$", "**", "__", "~~", "==", "||", "`"} {
		if (!span || mark == "`") && strings.HasPrefix(s, mark) {
			return mark
		}
	}
	return ""
}

// thinkingParagraph returns the latest paragraph of the reasoning that has words, paragraphs being separated by an
// empty line, without the white space around it.
func thinkingParagraph(reasoning string) string {
	paragraphs := strings.Split(reasoning, "\n\n")
	for i := len(paragraphs) - 1; i >= 0; i-- {
		if paragraph := strings.TrimSpace(paragraphs[i]); paragraph != "" {
			return paragraph
		}
	}
	return ""
}

// escapedWithin returns text with its &, <, >, ' and " written as entities when that fits in room UTF-16 code units;
// else its first whole characters, each written as it is in that form, as many as fit beside a closing '…', and the
// '…'; nothing when not even the '…' fits.
func escapedWithin(text string, room int) string {
	if escaped := html.EscapeString(text); len(units(escaped)) <= room {
		return escaped
	}
	if room < 1 {
		return ""
	}
	var b strings.Builder
	used := len(units("…"))
	for _, r := range text {
		e := html.EscapeString(string(r))
		if used += len(units(e)); used > room {
			break
		}
		b.WriteString(e)
	}
	return b.String() + "…"
}

// retryAfter returns the wait a 429 of Telegram names.
func retryAfter(err error) (time.Duration, bool) {
	apiErr := apiError(err)
	if apiErr.ErrorCode != http.StatusTooManyRequests || apiErr.Parameters == nil {
		return 0, false
	}
	return time.Duration(apiErr.Parameters.RetryAfter) * time.Second, true
}

// pace keeps, per chat and while the core runs, the times of the latest draft calls and the time before which a 429
// forbade calls. It counts the calls of each window exactly: a token bucket would allow a burst above Telegram's limit.
type pace struct {
	limits []limit
	// longest is the longest window of the limits: an older call counts for none.
	longest time.Duration
	mu      sync.Mutex
	chats   map[int64]*chatPace
}

type chatPace struct {
	calls []time.Time
	until time.Time
}

// limit is at most calls draft calls to one chat within any within.
type limit struct {
	calls  int
	within time.Duration
}

func newPace(limits []limit) *pace {
	p := &pace{limits: limits, chats: map[int64]*chatPace{}}
	for _, l := range limits {
		p.longest = max(p.longest, l.within)
	}
	return p
}

// allow reports whether a draft call to the chat may be made at now, and records it when it may: not before a 429's
// wait has passed, and not when any limit already has its calls within its window before now.
func (p *pace) allow(chatID int64, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	c := p.chat(chatID)
	if now.Before(c.until) {
		return false
	}
	recent := c.calls[:0]
	for _, at := range c.calls {
		if now.Sub(at) < p.longest {
			recent = append(recent, at)
		}
	}
	c.calls = recent
	for _, l := range p.limits {
		within := 0
		for _, at := range c.calls {
			if now.Sub(at) < l.within {
				within++
			}
		}
		if within >= l.calls {
			return false
		}
	}
	c.calls = append(c.calls, now)
	return true
}

// hold makes no draft call to the chat allowed before until.
func (p *pace) hold(chatID int64, until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.chat(chatID).until = until
}

// chat returns the record of the chat, a new one for a chat without one; p.mu is held.
func (p *pace) chat(chatID int64) *chatPace {
	c := p.chats[chatID]
	if c == nil {
		c = &chatPace{}
		p.chats[chatID] = c
	}
	return c
}
