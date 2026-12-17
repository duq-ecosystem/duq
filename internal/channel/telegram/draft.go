package telegram

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Drafts = (*Channel)(nil)

// Draft shows d in the private chat whose decimal identifier is address as the draft id: the answer's text as the
// first message of the final answer would show it; without text, the latest paragraph of the thinking in Telegram's
// thinking block, or Telegram's "Thinking…" placeholder while the thinking has no words. A draft Telegram's limits do
// not allow now, by the published limits of the chat or by the retry_after of a 429, is ErrDraftLater without a call.
func (c *Channel) Draft(ctx context.Context, address string, id int64, d channel.Draft) error {
	chatID, err := chat(address)
	if err != nil {
		return err
	}
	if !c.pace.allow(chatID, time.Now()) {
		return channel.ErrDraftLater
	}
	if line := thinkingLine(d.Thinking, c.cfg.ThinkingLength); d.Text == "" && line != "" {
		err = c.bot.SendRichMessageDraft(ctx, thinkingDraft(chatID, id, line))
	} else {
		answer := answerDraft(d.Text)
		err = c.bot.SendMessageDraft(ctx, &telego.SendMessageDraftParams{
			ChatID: chatID, DraftID: int(id), Text: answer.Text, Entities: answer.Entities,
		})
	}
	if wait, ok := retryAfter(err); ok {
		c.pace.hold(chatID, time.Now().Add(wait))
		c.log.Warn("telegram draft held", "retry_after", wait)
		return channel.ErrDraftLater
	}
	return err
}

// thinkingDraft returns the rich draft id of the chat that is Telegram's thinking block with the text line, given as a
// block so that Telegram parses nothing of it.
func thinkingDraft(chatID, id int64, line string) *telego.SendRichMessageDraftParams {
	text := telego.RichTextPlain(line)
	return &telego.SendRichMessageDraftParams{
		ChatID:  chatID,
		DraftID: int(id),
		RichMessage: telego.InputRichMessage{
			Blocks: []telego.InputRichBlock{&telego.InputRichBlockThinking{Type: telego.BlockTypeThinking, Text: &text}},
		},
	}
}

// answerDraft returns the text and entities of the first message of the final answer markdown.
func answerDraft(markdown string) formatted {
	return split(format(markdown), messageLimit)[0]
}

// thinkingLine returns the latest paragraph of the reasoning that has words, paragraphs being separated by an empty
// line, without the white space around it, cut to length characters, the last of them '…' when it was longer.
func thinkingLine(reasoning string, length int) string {
	paragraphs := strings.Split(reasoning, "\n\n")
	for i := len(paragraphs) - 1; i >= 0; i-- {
		line := strings.TrimSpace(paragraphs[i])
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) <= length {
			return line
		}
		return string([]rune(line)[:length-1]) + "…"
	}
	return ""
}

// retryAfter returns the wait a 429 of Telegram names.
func retryAfter(err error) (time.Duration, bool) {
	var apiErr *ta.Error
	if !errors.As(err, &apiErr) || apiErr.ErrorCode != http.StatusTooManyRequests || apiErr.Parameters == nil {
		return 0, false
	}
	return time.Duration(apiErr.Parameters.RetryAfter) * time.Second, true
}

// pace keeps, per chat and while the core runs, the times of the latest draft calls and the time before which a 429
// forbade calls.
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
	p := &pace{limits: limits, chats: map[int64]*chatPace{}}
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
