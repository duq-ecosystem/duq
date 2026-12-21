package telegram

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Pairing = (*Channel)(nil)

// Link asks Telegram for the bot's username and returns the start link of the bot for the code.
func (c *Channel) Link(ctx context.Context, code string) (string, error) {
	me, err := c.bot.GetMe(ctx)
	if err != nil {
		return "", fmt.Errorf("telegram getMe: %w", err)
	}
	return startLink(me.Username, code), nil
}

// startLink returns the link that opens the bot of username with Start, which sends the bot "/start <code>".
func startLink(username, code string) string {
	return "https://t.me/" + username + "?start=" + code
}

// carries reports whether the text of a message carries the code: it is the command Start of the start link, or
// exactly the code.
func carries(text, code string) bool {
	return text == "/start "+code || text == code
}

// Paired waits by long polling for the first message in a private chat that carries the code and returns its
// sender, with the chat as the address. It confirms that message, and every update before it, to Telegram, so that no
// later receiver gets them. A failed call ends it with the error.
func (c *Channel) Paired(ctx context.Context, code string) (channel.Peer, error) {
	offset := 0
	for {
		updates, err := c.poll(ctx, &telego.GetUpdatesParams{
			Offset:         offset,
			Timeout:        int(c.cfg.PollTimeout / time.Second),
			AllowedUpdates: []string{"message"},
		})
		if err != nil {
			return channel.Peer{}, err
		}
		for _, u := range updates {
			offset = u.UpdateID + 1
			if m := u.Message; private(m) && carries(m.Text, code) {
				if _, err := c.poll(ctx, &telego.GetUpdatesParams{Offset: offset, Limit: 1, AllowedUpdates: []string{"message"}}); err != nil {
					return channel.Peer{}, err
				}
				return channel.Peer{
					ExternalID: strconv.FormatInt(m.From.ID, 10),
					Address:    strconv.FormatInt(m.Chat.ID, 10),
					Name:       m.From.FirstName,
				}, nil
			}
		}
	}
}
