// Package telegram is the Telegram channel: its variables, the check of the token, the polling loop, sending, and
// pairing by the start link of the bot; and, for the installer, its question, its check of a token and its texts.
package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/cenkalti/backoff/v5"
	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/environment"
)

// Config is what the channel needs to talk to Telegram as the bot.
type Config struct {
	// Token is the token of the bot.
	Token string
	// APIURL is the address of the Bot API server.
	APIURL string
	// PollTimeout is how long Telegram holds a getUpdates call open when there is nothing to deliver, in whole seconds.
	PollTimeout time.Duration
	// PollGrace is how much longer than PollTimeout the channel waits for Telegram's answer to a getUpdates call.
	PollGrace time.Duration
	// DraftLimits are Telegram's limits of draft calls to one chat.
	DraftLimits []Limit
	// Transport carries the calls of the bot.
	Transport http.RoundTripper
}

// Limit is at most Calls draft calls to one chat within any Within.
type Limit struct {
	Calls  int
	Within time.Duration
}

// variables are the channel's variables of the environment.
type variables struct {
	APIURL             url.URL `env:"DUQ_TELEGRAM_API_URL,required,notEmpty"`
	PollTimeout        int     `env:"DUQ_TELEGRAM_POLL_TIMEOUT,required,notEmpty"`
	PollGrace          int     `env:"DUQ_TELEGRAM_POLL_GRACE,required,notEmpty"`
	DraftsShort        int     `env:"DUQ_TELEGRAM_DRAFTS_SHORT,required,notEmpty"`
	DraftsShortSeconds int     `env:"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS,required,notEmpty"`
	DraftsLong         int     `env:"DUQ_TELEGRAM_DRAFTS_LONG,required,notEmpty"`
	DraftsLongSeconds  int     `env:"DUQ_TELEGRAM_DRAFTS_LONG_SECONDS,required,notEmpty"`
}

// readVariables reads the channel's variables from the environment lookup returns. An error names the variable.
func readVariables(lookup func(string) (string, bool)) (Config, error) {
	var v variables
	if err := environment.Parse(lookup, &v); err != nil {
		return Config{}, err
	}
	for _, n := range []struct {
		name  string
		value int
	}{
		{"DUQ_TELEGRAM_POLL_GRACE", v.PollGrace},
		{"DUQ_TELEGRAM_DRAFTS_SHORT", v.DraftsShort},
		{"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS", v.DraftsShortSeconds},
		{"DUQ_TELEGRAM_DRAFTS_LONG", v.DraftsLong},
		{"DUQ_TELEGRAM_DRAFTS_LONG_SECONDS", v.DraftsLongSeconds},
	} {
		if n.value <= 0 {
			return Config{}, fmt.Errorf("%s: not above zero: %d", n.name, n.value)
		}
	}
	return Config{
		APIURL:      v.APIURL.String(),
		PollTimeout: time.Duration(v.PollTimeout) * time.Second,
		PollGrace:   time.Duration(v.PollGrace) * time.Second,
		DraftLimits: []Limit{
			{Calls: v.DraftsShort, Within: time.Duration(v.DraftsShortSeconds) * time.Second},
			{Calls: v.DraftsLong, Within: time.Duration(v.DraftsLongSeconds) * time.Second},
		},
	}, nil
}

// Name is the name of the channel: in origins, accounts and the configuration.
const Name = "telegram"

// credentialName names the channel's kept credential in an error.
const credentialName = "the credential of the channel " + Name

// tokenRefused is the installer's line under a token Telegram does not know.
const tokenRefused = "Telegram refused this token."

// keyAPIURL is the variable of the Bot API's address, which the installer's check of a token asks for.
const keyAPIURL = "DUQ_TELEGRAM_API_URL"

// Adapter returns the Telegram channel adapter: a bot, its token asked by the installer.
func Adapter() channel.Adapter {
	return channel.Adapter{
		New: func(lookup func(string) (string, bool), credential string, transport http.RoundTripper, log *slog.Logger) (channel.Channel, error) {
			cfg, err := readVariables(lookup)
			if err != nil {
				return nil, err
			}
			cfg.Token, cfg.Transport = credential, transport
			return New(cfg, log)
		},
		Pairing: &channel.Install{
			Description: "Telegram bot, a token from @BotFather",
			Credential: channel.Credential{
				Variable:    "DUQ_TELEGRAM_BOT_TOKEN",
				Title:       "Telegram bot token",
				Description: "Create a bot with @BotFather and paste its token.",
				Prompt:      "Telegram bot token (create a bot with @BotFather): ",
				Check:       checkToken,
			},
			Texts: channel.Texts{
				Link:    "Open this link in Telegram",
				Waiting: "Waiting for you in Telegram",
				Written: "It has written to you in Telegram.",
			},
			OldOwner: "DUQ_TELEGRAM_OWNER_ID",
		},
	}
}

// checkToken asks Telegram, at the Bot API address of the configuration and through transport, whether it knows the
// bot of token.
func checkToken(ctx context.Context, token string, value func(context.Context, string) (string, error), transport http.RoundTripper) (string, error) {
	apiURL, err := value(ctx, keyAPIURL)
	if err != nil {
		return "", err
	}
	_, err = Username(ctx, token, apiURL, transport)
	if errors.Is(err, ErrTokenRefused) {
		return tokenRefused, nil
	}
	return "", err
}

// Channel talks to the Telegram Bot API as one bot.
type Channel struct {
	cfg  Config
	bot  *telego.Bot
	log  *slog.Logger
	pace *pace
}

// New returns the channel of the bot.
func New(cfg Config, log *slog.Logger) (*Channel, error) {
	bot, err := newBot(cfg.Token, cfg.APIURL, cfg.Transport)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", credentialName, err)
	}
	return &Channel{cfg: cfg, bot: bot, log: log, pace: newPace(cfg.DraftLimits)}, nil
}

// newBot returns the client of the bot of token at the Bot API server apiURL, whose calls go through transport. It
// uses the standard HTTP client, so that a cancelled context ends a call at once, and no error of a call holds the
// token.
func newBot(token, apiURL string, transport http.RoundTripper) (*telego.Bot, error) {
	return telego.NewBot(token,
		telego.WithAPIServer(apiURL),
		telego.WithAPICaller(caller{inner: ta.HTTPCaller{Client: &http.Client{Transport: transport}}, token: token}),
		telego.WithDiscardLogger(),
	)
}

// caller makes the calls of a bot. The address of a call holds the token, and the error of a failed call quotes the
// address: caller replaces the token in it.
type caller struct {
	inner ta.HTTPCaller
	token string
}

func (c caller) Call(ctx context.Context, url string, data *ta.RequestData) (*ta.Response, error) {
	resp, err := c.inner.Call(ctx, url, data)
	if err != nil {
		return nil, &callError{text: strings.ReplaceAll(err.Error(), c.token, "<token>"), cause: err}
	}
	return resp, nil
}

// callError is the error of a failed call with the token replaced in its text.
type callError struct {
	text  string
	cause error
}

func (e *callError) Error() string { return e.text }

func (e *callError) Unwrap() error { return e.cause }

// ErrTokenRefused is the error of Username for a token that Telegram does not accept.
var ErrTokenRefused = errors.New("telegram refused the token")

// Username asks Telegram, through transport, who the bot of token is and returns its username. A token that Telegram
// rejects, or that does not have the form of a token, is ErrTokenRefused.
func Username(ctx context.Context, token, apiURL string, transport http.RoundTripper) (string, error) {
	bot, err := newBot(token, apiURL, transport)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrTokenRefused, err)
	}
	me, err := bot.GetMe(ctx)
	switch {
	case rejectsToken(err):
		return "", fmt.Errorf("%w: %w", ErrTokenRefused, err)
	case err != nil:
		return "", err
	}
	return me.Username, nil
}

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
		updates, err := c.bot.GetUpdates(ctx, &telego.GetUpdatesParams{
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
				if _, err := c.bot.GetUpdates(ctx, &telego.GetUpdatesParams{Offset: offset, AllowedUpdates: []string{"message"}}); err != nil {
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

// private reports whether m is a message of a user in a private chat.
func private(m *telego.Message) bool {
	return m != nil && m.From != nil && m.Chat.Type == telego.ChatTypePrivate
}

// Name is the name of the channel in origins, inputs and accounts.
func (c *Channel) Name() string {
	return Name
}

// rejectsToken reports whether err is Telegram's answer for a token it does not know.
func rejectsToken(err error) bool {
	code := apiError(err).ErrorCode
	return code == http.StatusUnauthorized || code == http.StatusNotFound
}

// apiError returns the error Telegram answered a call with; the zero error for any other failure.
func apiError(err error) ta.Error {
	if apiErr, ok := errors.AsType[*ta.Error](err); ok {
		return *apiErr
	}
	return ta.Error{}
}

// Check asks Telegram who the bot is. Any failure is an error: a token Telegram rejects names the channel's
// credential, any other failure names the call.
func (c *Channel) Check(ctx context.Context) error {
	_, err := c.bot.GetMe(ctx)
	switch {
	case err == nil:
		return nil
	case rejectsToken(err):
		return fmt.Errorf("%s: %w", credentialName, err)
	default:
		return fmt.Errorf("telegram getMe: %w", err)
	}
}

// onlyText is the reply to a message in a private chat that has no text.
const onlyText = "Only text messages are supported."

// Receive receives updates by long polling until ctx ends, and hands every private text message and private approval
// or choice callback query to accept. An update is confirmed to Telegram, by the offset of the next call, only after accept
// returned nil (and, for a callback query, after answerCallbackQuery succeeded). A failed call is repeated with the
// same offset after a growing pause; a call that Telegram answers with 401 ends Receive with an error.
func (c *Channel) Receive(ctx context.Context, accept func(context.Context, channel.Inbound) error) error {
	offset := 0
	for {
		updates, err := backoff.Retry(ctx, func() ([]telego.Update, error) {
			callCtx, cancel := context.WithTimeout(ctx, c.cfg.PollTimeout+c.cfg.PollGrace)
			defer cancel()
			updates, err := c.bot.GetUpdates(callCtx, &telego.GetUpdatesParams{
				Offset:         offset,
				Timeout:        int(c.cfg.PollTimeout / time.Second),
				AllowedUpdates: []string{"message", "callback_query"},
			})
			if apiError(err).ErrorCode == http.StatusUnauthorized {
				return nil, backoff.Permanent(err)
			}
			return updates, err
		},
			backoff.WithBackOff(backoff.NewExponentialBackOff()),
			backoff.WithMaxElapsedTime(0),
			backoff.WithNotify(func(err error, _ time.Duration) { c.log.Warn("telegram poll failed", "error", err) }),
		)
		if ctx.Err() != nil {
			return nil //nolint:nilerr // the context ended: the core is stopping.
		}
		if err != nil {
			return fmt.Errorf("%s: %w", credentialName, err)
		}
		for _, u := range updates {
			if err := c.take(ctx, u, accept); err != nil {
				return err
			}
			offset = u.UpdateID + 1
		}
	}
}

// take acts on one update: a private approval or choice callback query or a text in a private chat goes to accept with its
// sender, a private message without text gets the fixed reply, and every other update is ignored. A fixed reply that
// could not be sent is an error, so that the update is not confirmed.
func (c *Channel) take(ctx context.Context, u telego.Update, accept func(context.Context, channel.Inbound) error) error {
	if cq := u.CallbackQuery; cq != nil {
		return c.takeCallback(ctx, u.UpdateID, cq, accept)
	}
	m := u.Message
	if !private(m) {
		c.log.Info("update ignored", "update_id", u.UpdateID)
		return nil
	}
	if m.Text == "" {
		if err := c.send(ctx, m.Chat.ID, onlyText); err != nil {
			return fmt.Errorf("update %d: send the fixed reply: %w", u.UpdateID, err)
		}
		return nil
	}
	return accept(ctx, channel.Inbound{
		ID:      strconv.Itoa(u.UpdateID),
		Sender:  strconv.FormatInt(m.From.ID, 10),
		Address: strconv.FormatInt(m.Chat.ID, 10),
		Text:    m.Text,
		Command: command(m),
	})
}

// command returns the name of the command m begins with: Telegram marks a command by a bot_command entity, and m begins
// with one when that entity is at offset 0 (https://core.telegram.org/bots/api#messageentity). The name is the
// entity's text, measured in UTF-16 code units, after the slash and without the bot's username after an "@". A
// message without that entity, or whose entity does not lie inside its text, begins with no command, and its name is
// empty.
func command(m *telego.Message) string {
	units := utf16.Encode([]rune(m.Text))
	for _, e := range m.Entities {
		if e.Type == telego.EntityTypeBotCommand && e.Offset == 0 && 1 <= e.Length && e.Length <= len(units) {
			marked := string(utf16.Decode(units[:e.Length]))
			name, _, _ := strings.Cut(marked[1:], "@")
			return name
		}
	}
	return ""
}

// richLimit is the most characters the Bot API accepts in the text of one rich message, the first of its rich message
// limits (https://core.telegram.org/bots/api#rich-message-limits).
const richLimit = 32768

// messageLimit is the most characters the Bot API accepts in the text of one message
// (https://core.telegram.org/bots/api#sendmessage).
const messageLimit = 4096

// Send sends text, Markdown, to the chat whose decimal identifier is address, its formatting shown as Telegram shows it.
func (c *Channel) Send(ctx context.Context, address, text string) error {
	chatID, err := chat(address)
	if err != nil {
		return err
	}
	return c.send(ctx, chatID, text)
}

// chat returns the chat whose decimal identifier is address.
func chat(address string) (int64, error) {
	chatID, err := strconv.ParseInt(address, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("address %q is not a chat identifier: %w", address, err)
	}
	return chatID, nil
}

// send sends text, Markdown, to the chat as the rich messages of messages, one after another.
func (c *Channel) send(ctx context.Context, chatID int64, text string) error {
	final, err := messages(chatID, text)
	if err != nil {
		return err
	}
	for _, params := range final {
		if _, err := c.bot.SendRichMessage(ctx, params); err != nil {
			return err
		}
	}
	return nil
}

// messages returns the rich messages that show text, Markdown, in the chat: for each part of split of the text and
// entities of format, the blocks of rich over it. A rich message is what completes a rich draft
// (https://core.telegram.org/bots/api#sendrichmessagedraft), so the last draft of a turn gives way to them.
func messages(chatID int64, text string) ([]*telego.SendRichMessageParams, error) {
	var final []*telego.SendRichMessageParams
	for _, part := range split(format(text), richLimit) {
		blocks, err := rich(part)
		if err != nil {
			return nil, err
		}
		final = append(final, &telego.SendRichMessageParams{
			ChatID: telego.ChatID{ID: chatID}, RichMessage: telego.InputRichMessage{Blocks: blocks},
		})
	}
	return final, nil
}
