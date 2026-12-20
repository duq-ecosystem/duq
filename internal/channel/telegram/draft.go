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

// Draft shows d in the private chat whose decimal identifier is address as the draft id: one rich draft of the latest
// paragraph of the thinking in Telegram's thinking block, followed by the answer as the first message of the final
// answer would show it; Telegram's "Thinking…" placeholder while there is nothing to show. A draft Telegram's limits do
// not allow now, by the published limits of the chat or by the retry_after of a 429, is ErrDraftLater without a call.
func (c *Channel) Draft(ctx context.Context, address string, id int64, d channel.Draft) error {
	chatID, err := chat(address)
	if err != nil {
		return err
	}
	params, err := richDraft(chatID, id, d)
	if err != nil {
		return err
	}
	if !c.pace.allow(chatID, time.Now()) {
		return channel.ErrDraftLater
	}
	if params == nil {
		err = c.bot.SendMessageDraft(ctx, &telego.SendMessageDraftParams{ChatID: chatID, DraftID: int(id)})
	} else {
		err = c.bot.SendRichMessageDraft(ctx, params)
	}
	if wait, ok := retryAfter(err); ok {
		c.pace.hold(chatID, time.Now().Add(wait))
		c.log.Warn("telegram draft held", "retry_after", wait)
		return channel.ErrDraftLater
	}
	return err
}

// richDraft returns the rich draft id of the chat that shows d: Telegram's thinking block with the latest paragraph of
// the thinking, given as a block so that Telegram parses nothing of it, then the rich form of the first message of the
// final answer. It returns nil when there is nothing to show.
func richDraft(chatID, id int64, d channel.Draft) (*telego.SendRichMessageDraftParams, error) {
	var answer formatted
	var blocks []telego.InputRichBlock
	if d.Text != "" {
		answer = split(format(d.Text), richLimit)[0]
		var err error
		if blocks, err = rich(answer); err != nil {
			return nil, err
		}
	}
	if line := cut(thinkingLine(d.Thinking), richLimit-utf8.RuneCountInString(answer.Text)); line != "" {
		text := telego.RichTextPlain(line)
		thinking := &telego.InputRichBlockThinking{Type: telego.BlockTypeThinking, Text: &text}
		blocks = append([]telego.InputRichBlock{thinking}, blocks...)
	}
	if len(blocks) == 0 {
		return nil, nil //nolint:nilnil // a draft without blocks is nothing to show, not a failure.
	}
	return &telego.SendRichMessageDraftParams{
		ChatID: chatID, DraftID: int(id), RichMessage: telego.InputRichMessage{Blocks: blocks},
	}, nil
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

// cut returns line cut to length characters, the last of them '…' when it was longer; nothing when length is none.
func cut(line string, length int) string {
	if utf8.RuneCountInString(line) <= length {
		return line
	}
	if length < 1 {
		return ""
	}
	return string([]rune(line)[:length-1]) + "…"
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
