package telegram

import (
	"context"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Clients = (*Channel)(nil)

// SendClient sends text, Markdown, to the chat or forum topic identified by address with one inline web_app button.
func (c *Channel) SendClient(ctx context.Context, address, text, label, url string) error {
	chatID, threadID, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	shown, cut := fit(hardBreaks(text), richLimit, textCut)
	btn := telego.InlineKeyboardButton{
		Text:   label,
		WebApp: &telego.WebAppInfo{URL: url},
	}
	_, err = c.send(ctx, chatID, threadID, telego.InputRichMessage{Markdown: shown + cut},
		&telego.InlineKeyboardMarkup{InlineKeyboard: [][]telego.InlineKeyboardButton{{btn}}})
	return classifySendErr(err)
}

// SetClient sets the chat's menu button to open url in the Mini App under label.
func (c *Channel) SetClient(ctx context.Context, address, label, url string) error {
	chatID, _, err := parseChatAddress(address)
	if err != nil {
		return forGood(err)
	}
	return c.bot.SetChatMenuButton(ctx, &telego.SetChatMenuButtonParams{
		ChatID: chatID,
		MenuButton: &telego.MenuButtonWebApp{
			Type:   telego.ButtonTypeWebApp,
			Text:   label,
			WebApp: telego.WebAppInfo{URL: url},
		},
	})
}
