package telegram

import (
	"context"
	"fmt"
	"strconv"

	"github.com/mymmrac/telego"
)

// richLimit is the most characters the Bot API accepts in the text of one rich message, the first of its rich message
// limits (https://core.telegram.org/bots/api#rich-message-limits), counted in UTF-16 code units, which are never fewer
// than the characters.
const richLimit = 32768

// Send sends text, Markdown, to the chat whose decimal identifier is address, as Telegram renders it.
func (c *Channel) Send(ctx context.Context, address, text string) error {
	chatID, err := chat(address)
	if err != nil {
		return err
	}
	_, err = c.send(ctx, chatID, markdown(text), nil)
	return err
}

// chat returns the chat whose decimal identifier is address.
func chat(address string) (int64, error) {
	chatID, err := strconv.ParseInt(address, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("address %q is not a chat identifier: %w", address, err)
	}
	return chatID, nil
}

// send sends messages to the chat one after another, with markup under the last, and returns the last. A rich message
// is what completes a rich draft (https://core.telegram.org/bots/api#sendrichmessagedraft), so the last draft of a turn
// gives way to them.
func (c *Channel) send(ctx context.Context, chatID int64, messages []telego.InputRichMessage, markup telego.ReplyMarkup) (*telego.Message, error) {
	var sent *telego.Message
	for i, message := range messages {
		params := &telego.SendRichMessageParams{ChatID: telego.ChatID{ID: chatID}, RichMessage: message}
		if i == len(messages)-1 {
			params.ReplyMarkup = markup
		}
		var err error
		if sent, err = c.bot.SendRichMessage(ctx, params); err != nil {
			return nil, err
		}
	}
	return sent, nil
}

// markdown returns the rich messages of text, Markdown that Telegram renders: one for each part of its cut.
func markdown(text string) []telego.InputRichMessage {
	parts := cutMarkdown(text)
	messages := make([]telego.InputRichMessage, len(parts))
	for i, part := range parts {
		messages[i] = telego.InputRichMessage{Markdown: part}
	}
	return messages
}
