package telegram

import (
	"context"
	"sync"
	"time"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.ProgressReporter = (*Channel)(nil)

// progressThrottle bounds how often a live progress message is edited to stay clear of Bot API 429 limits.
const progressThrottle = 2500 * time.Millisecond

type progressHandle struct {
	c         *Channel
	chatID    int64
	messageID int
	title     string

	mu        sync.Mutex
	pinned    bool
	closed    bool
	lastText  string
	lastEdit  time.Time
	holdUntil time.Time
}

// StartProgress sends one silent rich message with the initial progress text, best-effort pins it silently, and
// returns a handle that edits that message in place.
func (c *Channel) StartProgress(ctx context.Context, address, title string) (channel.ProgressHandle, error) {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return nil, forGood(err)
	}
	markdown := progressMarkdown(channel.FormatProgress(title, channel.Progress{}))
	c.clearCompaction(ctx, chatID)
	sent, err := c.bot.SendRichMessage(ctx, &telego.SendRichMessageParams{
		ChatID:              telego.ChatID{ID: chatID},
		MessageThreadID:     threadID,
		RichMessage:         telego.InputRichMessage{Markdown: markdown},
		DisableNotification: true,
	})
	if err != nil {
		return nil, classifySendErr(err)
	}
	pinned := c.pinProgress(ctx, chatID, sent.MessageID)
	return &progressHandle{
		c:         c,
		chatID:    chatID,
		messageID: sent.MessageID,
		title:     title,
		pinned:    pinned,
		lastText:  markdown,
		lastEdit:  time.Now(),
	}, nil
}

func (h *progressHandle) Update(ctx context.Context, p channel.Progress) error {
	markdown := progressMarkdown(channel.FormatProgress(h.title, p))
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || markdown == h.lastText {
		return nil
	}
	now := time.Now()
	if now.Before(h.holdUntil) || now.Sub(h.lastEdit) < progressThrottle {
		return nil
	}
	return h.edit(ctx, markdown)
}

func (h *progressHandle) Done(ctx context.Context, summary string) error {
	return h.finish(ctx, channel.FormatProgressDone(h.title, summary))
}

func (h *progressHandle) Fail(ctx context.Context, reason string) error {
	return h.finish(ctx, channel.FormatProgressFail(h.title, reason))
}

func (h *progressHandle) finish(ctx context.Context, plain string) error {
	markdown := progressMarkdown(plain)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil
	}
	var err error
	if markdown != h.lastText {
		err = h.edit(ctx, markdown)
	}
	h.closed = true
	if h.pinned {
		h.c.unpinProgress(ctx, h.chatID, h.messageID)
		h.pinned = false
	}
	return err
}

func (h *progressHandle) edit(ctx context.Context, markdown string) error {
	_, err := h.c.bot.EditMessageText(ctx, &telego.EditMessageTextParams{
		ChatID:      telego.ChatID{ID: h.chatID},
		MessageID:   h.messageID,
		RichMessage: &telego.InputRichMessage{Markdown: markdown},
	})
	if err == nil || badRequest(err, "message is not modified") {
		h.lastText = markdown
		h.lastEdit = time.Now()
		return nil
	}
	if wait, ok := retryAfter(err); ok {
		h.holdUntil = time.Now().Add(wait)
		h.c.log.Warn("telegram progress held", "chat_id", h.chatID, "message_id", h.messageID, "retry_after", wait)
		return err
	}
	return classifySendErr(err)
}

func (c *Channel) pinProgress(ctx context.Context, chatID int64, messageID int) bool {
	err := c.bot.PinChatMessage(ctx, &telego.PinChatMessageParams{
		ChatID:              telego.ChatID{ID: chatID},
		MessageID:           messageID,
		DisableNotification: true,
	})
	if err != nil {
		c.log.Warn("telegram progress pin failed", "chat_id", chatID, "message_id", messageID, "error", err)
		return false
	}
	return true
}

func (c *Channel) unpinProgress(ctx context.Context, chatID int64, messageID int) {
	err := c.bot.UnpinChatMessage(ctx, &telego.UnpinChatMessageParams{
		ChatID:    telego.ChatID{ID: chatID},
		MessageID: messageID,
	})
	if err != nil {
		c.log.Warn("telegram progress unpin failed", "chat_id", chatID, "message_id", messageID, "error", err)
	}
}

func progressMarkdown(plain string) string {
	shown, cut := fit(hardBreaks(channel.Plain(plain)), richLimit, textCut)
	return shown + cut
}
