// Package telegram is the Telegram channel: the check of the token, the polling loop, and sending.
package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"
	"unicode/utf16"

	"github.com/cenkalti/backoff/v5"
	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Config is what the channel needs to serve its owner.
type Config struct {
	// Token is the token of the bot.
	Token string
	// APIURL is the address of the Bot API server.
	APIURL string
	// Owner is the Telegram user served; the owner's private chat has the same identifier.
	Owner int64
	// PollTimeout is the number of seconds Telegram holds a getUpdates call open when there is nothing to deliver.
	PollTimeout int
}

// Channel talks to the Telegram Bot API as one bot.
type Channel struct {
	cfg Config
	bot *telego.Bot
	log *slog.Logger
}

// New returns the channel of the bot. It uses the standard HTTP client, so that a cancelled context ends a call at
// once.
func New(cfg Config, log *slog.Logger) (*Channel, error) {
	bot, err := telego.NewBot(cfg.Token,
		telego.WithAPIServer(cfg.APIURL),
		telego.WithHTTPClient(&http.Client{}),
		telego.WithDiscardLogger(),
	)
	if err != nil {
		return nil, fmt.Errorf("DUQ_TELEGRAM_BOT_TOKEN: %w", err)
	}
	return &Channel{cfg: cfg, bot: bot, log: log}, nil
}

// Name is the name of the channel in origins and inputs.
func (c *Channel) Name() string {
	return "telegram"
}

// rejectsToken reports whether err is Telegram's answer for a token it does not know.
func rejectsToken(err error) bool {
	var apiErr *ta.Error
	return errors.As(err, &apiErr) && (apiErr.ErrorCode == http.StatusUnauthorized || apiErr.ErrorCode == http.StatusNotFound)
}

// CheckToken asks Telegram who the bot is. It returns an error only when Telegram rejects the token; any other
// failure is logged and left to the polling loop, so that a Telegram outage does not stop the core.
func (c *Channel) CheckToken(ctx context.Context) error {
	_, err := c.bot.GetMe(ctx)
	switch {
	case err == nil:
		return nil
	case rejectsToken(err):
		return fmt.Errorf("DUQ_TELEGRAM_BOT_TOKEN: %w", err)
	default:
		c.log.Warn("telegram check failed", "error", err)
		return nil
	}
}

// onlyText is the reply to a message of the owner that has no text.
const onlyText = "Only text messages are supported."

// Receive receives updates by long polling until ctx ends, and hands every text message of the owner in the owner's
// private chat to accept. An update is confirmed to Telegram, by the offset of the next call, only after accept
// returned nil. A failed call is repeated with the same offset after a growing pause; a call that Telegram answers
// with 401 ends Receive with an error.
func (c *Channel) Receive(ctx context.Context, accept func(context.Context, channel.Inbound) error) error {
	offset := 0
	for {
		updates, err := backoff.Retry(ctx, func() ([]telego.Update, error) {
			callCtx, cancel := context.WithTimeout(ctx, time.Duration(c.cfg.PollTimeout+10)*time.Second)
			defer cancel()
			updates, err := c.bot.GetUpdates(callCtx, &telego.GetUpdatesParams{
				Offset:         offset,
				Timeout:        c.cfg.PollTimeout,
				AllowedUpdates: []string{"message"},
			})
			var apiErr *ta.Error
			if errors.As(err, &apiErr) && apiErr.ErrorCode == http.StatusUnauthorized {
				return nil, backoff.Permanent(err)
			}
			return updates, err
		},
			backoff.WithBackOff(backoff.NewExponentialBackOff()),
			backoff.WithMaxElapsedTime(0),
			backoff.WithNotify(func(err error, _ time.Duration) { c.log.Warn("telegram poll failed", "error", err) }),
		)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return fmt.Errorf("DUQ_TELEGRAM_BOT_TOKEN: %w", err)
		}
		for _, u := range updates {
			if err := c.take(ctx, u, accept); err != nil {
				return err
			}
			offset = u.UpdateID + 1
		}
	}
}

// take acts on one update: a text of the owner in the private chat goes to accept, a message of the owner there
// without text gets the fixed reply, and every other update is ignored.
func (c *Channel) take(ctx context.Context, u telego.Update, accept func(context.Context, channel.Inbound) error) error {
	m := u.Message
	if m == nil || m.From == nil || m.From.ID != c.cfg.Owner || m.Chat.Type != telego.ChatTypePrivate {
		c.log.Info("update ignored", "update_id", u.UpdateID)
		return nil
	}
	if m.Text == "" {
		if err := c.send(ctx, m.Chat.ID, onlyText); err != nil {
			c.log.Error("telegram send failed", "update_id", u.UpdateID, "error", err)
		}
		return nil
	}
	return accept(ctx, channel.Inbound{
		ID:      strconv.Itoa(u.UpdateID),
		Address: strconv.FormatInt(m.Chat.ID, 10),
		Text:    m.Text,
	})
}

// messageLimit is the most UTF-16 code units the Bot API accepts in the text of one message.
const messageLimit = 4096

// Send sends text to the chat whose decimal identifier is address.
func (c *Channel) Send(ctx context.Context, address, text string) error {
	chatID, err := strconv.ParseInt(address, 10, 64)
	if err != nil {
		return fmt.Errorf("address %q is not a chat identifier: %w", address, err)
	}
	return c.send(ctx, chatID, text)
}

// send sends text to the chat as plain text, in consecutive messages of the pieces of Split.
func (c *Channel) send(ctx context.Context, chatID int64, text string) error {
	for _, piece := range Split(text, messageLimit) {
		_, err := c.bot.SendMessage(ctx, &telego.SendMessageParams{ChatID: telego.ChatID{ID: chatID}, Text: piece})
		if err != nil {
			return err
		}
	}
	return nil
}

// Split cuts text into pieces of at most limit UTF-16 code units. A cut falls after the last line break inside the
// limit; when there is none, at the limit, one unit earlier when it would fall inside a surrogate pair.
func Split(text string, limit int) []string {
	units := utf16.Encode([]rune(text))
	var pieces []string
	for len(units) > limit {
		cut := limit
		for cut > 0 && units[cut-1] != '\n' {
			cut--
		}
		if cut == 0 {
			cut = limit
			if highSurrogate(units[cut-1]) {
				cut--
			}
		}
		pieces = append(pieces, string(utf16.Decode(units[:cut])))
		units = units[cut:]
	}
	return append(pieces, string(utf16.Decode(units)))
}

// highSurrogate reports whether unit is the first unit of a surrogate pair.
func highSurrogate(unit uint16) bool {
	return unit >= 0xd800 && unit < 0xdc00
}
