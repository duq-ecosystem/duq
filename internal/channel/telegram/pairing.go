package telegram

import (
	"context"
	"slices"
	"strconv"

	"github.com/mymmrac/telego"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var _ channel.Pairing = (*Channel)(nil)

// Link asks Telegram for the bot's username and returns the link that opens the bot with Start, which sends the bot
// "/start <code>".
func (c *Channel) Link(ctx context.Context, code string) (string, error) {
	me, err := getMe(ctx, c.bot)
	if err != nil {
		return "", err
	}
	return "https://t.me/" + me.Username + "?start=" + code, nil
}

// Paired waits by long polling for the first message in a private chat that carries the code, as the command start
// of the start link or as its whole text, and returns its sender, with the chat as the address. It confirms that
// message, and every update before it, to Telegram, so that no later receiver gets them. A failed call ends it with
// the error.
func (c *Channel) Paired(ctx context.Context, code string) (channel.Peer, error) {
	offset := 0
	for {
		updates, err := c.poll(ctx, offset, "message")
		if err != nil {
			return channel.Peer{}, err
		}
		for _, u := range updates {
			offset = u.UpdateID + 1
			m := u.Message
			if !private(m) {
				continue
			}
			if name, words := command(m); (name == "start" && slices.Equal(words, []string{code})) || m.Text == code {
				if _, err := c.updates(ctx, &telego.GetUpdatesParams{Offset: offset, Limit: 1, AllowedUpdates: []string{"message"}}); err != nil {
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
