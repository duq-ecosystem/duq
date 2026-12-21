package telegram

import (
	"context"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Choices = (*Channel)(nil)

// choicePrefix begins the callback data of a choice button, followed by the choice's identifier.
const choicePrefix = "ch:"

// SendChoices sends text, Markdown, to the chat whose decimal identifier is address in one rich message, formatted as
// Send formats it, with one row of inline buttons, one per choice, each carrying the choice's identifier in its callback
// data.
func (c *Channel) SendChoices(ctx context.Context, address, text string, choices []channel.Choice) error {
	chatID, err := chat(address)
	if err != nil {
		return err
	}
	row := make([]telego.InlineKeyboardButton, 0, len(choices))
	for _, choice := range choices {
		row = append(row, telego.InlineKeyboardButton{Text: choice.Label, CallbackData: choicePrefix + choice.ID})
	}
	_, err = c.bot.SendRichMessage(ctx, &telego.SendRichMessageParams{
		ChatID:      telego.ChatID{ID: chatID},
		RichMessage: telego.InputRichMessage{Blocks: rich(format(text))},
		ReplyMarkup: &telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{row}},
	})
	return err
}
