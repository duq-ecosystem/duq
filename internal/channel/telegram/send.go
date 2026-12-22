package telegram

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"
)

// richLimit is the most characters the Bot API accepts in the text of one rich message, the first of its rich message
// limits (https://core.telegram.org/bots/api#rich-message-limits), counted in UTF-16 code units, which are never fewer
// than the characters.
const richLimit = 32768

// Send posts the message part of text, Markdown, to the chat whose decimal identifier is address, as Telegram renders
// it, and reports whether text has a later message. The text is cut anew on every call: the cut is a function of the
// text alone. A part that is not a message of the text is an error, and nothing is posted.
func (c *Channel) Send(ctx context.Context, address, text string, part int) (bool, error) {
	chatID, err := chat(address)
	if err != nil {
		return false, err
	}
	messages := markdown(text)
	if part < 0 || part >= len(messages) {
		return false, fmt.Errorf("part %d is not a message of a text of %d", part, len(messages))
	}
	_, err = c.send(ctx, chatID, messages[part:part+1], nil)
	return part+1 < len(messages), err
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

// markdown returns the rich messages of text, Markdown that Telegram renders: its line breaks made hard, then cut.
func markdown(text string) []telego.InputRichMessage {
	parts := cutMarkdown(hardBreaks(text))
	messages := make([]telego.InputRichMessage, len(parts))
	for i, part := range parts {
		messages[i] = telego.InputRichMessage{Markdown: part}
	}
	return messages
}

// hardBreaks returns text, Markdown, with two spaces before each line break that ends a line of words outside a
// fenced code block and is followed by another line of words. Telegram's Markdown, compatible with GitHub Flavored
// Markdown, joins the lines of a paragraph by a space (a soft break); two spaces make the break a hard one, a line
// break, and at the end of any other block they are nothing.
func hardBreaks(text string) string {
	lines := strings.Split(text, "\n")
	inside := false
	for i, line := range lines[:len(lines)-1] {
		if strings.HasPrefix(line, fence) {
			inside = !inside
			continue
		}
		if !inside && strings.TrimSpace(line) != "" && strings.TrimSpace(lines[i+1]) != "" {
			lines[i] = line + "  "
		}
	}
	return strings.Join(lines, "\n")
}
