package telegram

import (
	"context"
	"html"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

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
	if markdown := richDraft(d); markdown == "" {
		err = c.bot.SendMessageDraft(ctx, &telego.SendMessageDraftParams{ChatID: chatID, DraftID: int(id)})
	} else {
		err = c.bot.SendRichMessageDraft(ctx, &telego.SendRichMessageDraftParams{
			ChatID: chatID, DraftID: int(id), RichMessage: telego.InputRichMessage{Markdown: markdown},
		})
	}
	if wait, ok := retryAfter(err); ok {
		c.pace.hold(chatID, time.Now().Add(wait))
		c.log.Warn("telegram draft held", "retry_after", wait)
		return channel.ErrDraftLater
	}
	return err
}

// richDraft returns the Markdown of the rich draft that shows d: Telegram's thinking element with the latest paragraph
// of the thinking, its &, < and > written as entities, then the first message of the final answer; nothing when there
// is nothing to show. The paragraph is cut so that it and the answer's first message fit in one rich message.
func richDraft(d channel.Draft) string {
	answer := cut(d.Text, richLimit, true)[0]
	thinking := shorten(thinkingLine(d.Thinking), richLimit-len(utf16.Encode([]rune(answer))))
	if thinking == "" && strings.TrimSpace(answer) == "" {
		return ""
	}
	if thinking == "" {
		return answer
	}
	element := "<tg-thinking>" + html.EscapeString(thinking) + "</tg-thinking>"
	if answer == "" {
		return element
	}
	return element + "\n\n" + answer
}

// thinkingLine returns the latest paragraph of the reasoning that has words, paragraphs being separated by an empty
// line, without the white space around it.
func thinkingLine(reasoning string) string {
	paragraphs := strings.Split(reasoning, "\n\n")
	for i := len(paragraphs) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(paragraphs[i]); line != "" {
			return line
		}
	}
	return ""
}

// shorten returns line cut to length UTF-16 code units, the last of them '…' when it was longer; nothing when length
// is none.
func shorten(line string, length int) string {
	units := utf16.Encode([]rune(line))
	if len(units) <= length {
		return line
	}
	if length < 1 {
		return ""
	}
	return string(utf16.Decode(units[:whole(units, length-1)])) + "…"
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
	limits []Limit
	// longest is the longest window of the limits: an older call counts for none.
	longest time.Duration
	mu      sync.Mutex
	chats   map[int64]*chatPace
}

type chatPace struct {
	calls []time.Time
	until time.Time
}

func newPace(limits []Limit) *pace {
	p := &pace{limits: slices.Clone(limits), chats: map[int64]*chatPace{}}
	for _, l := range limits {
		p.longest = max(p.longest, l.Within)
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
			if now.Sub(at) < l.Within {
				within++
			}
		}
		if within >= l.Calls {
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
