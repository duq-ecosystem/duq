package telegram

import (
	"context"
	"fmt"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Choices = (*Channel)(nil)

// choicePrefix begins the callback data of a choice button, followed by the choice's identifier.
const choicePrefix = "ch:"

// textCut is the last paragraph of a text with buttons that does not fit its message: how many of its characters the
// message leaves out.
const textCut = "\n\nText" + cutMark

// SendChoices sends text, Markdown, to the chat or forum topic identified by address as one rich message, with one row
// of inline buttons under it, one per choice, each carrying the choice's identifier in its callback data. A text that
// does not fit the message is shown as fit cuts it to richLimit, and ends with the mark of the cut.
func (c *Channel) SendChoices(ctx context.Context, address, text string, choices []channel.Choice) error {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	row := make([]telego.InlineKeyboardButton, 0, len(choices))
	for _, choice := range choices {
		data := choicePrefix + choice.ID
		if len(data) > callbackMaxBytes {
			return forGood(fmt.Errorf("choice id %q exceeds %d bytes", choice.ID, callbackMaxBytes))
		}
		row = append(row, telego.InlineKeyboardButton{Text: choice.Label, CallbackData: data})
	}
	shown, cut := fit(hardBreaks(text), richLimit, textCut)
	_, err = c.send(ctx, chatID, threadID, telego.InputRichMessage{Markdown: shown + cut}, &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{row}})
	return classifySendErr(err)
}
