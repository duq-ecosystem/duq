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
	"github.com/duq-ecosystem/duq/internal/channel/adapter"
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
	API
	PollTimeout        environment.Positive `env:"DUQ_TELEGRAM_POLL_TIMEOUT,required,notEmpty"`
	PollGrace          environment.Positive `env:"DUQ_TELEGRAM_POLL_GRACE,required,notEmpty"`
	DraftsShort        environment.Positive `env:"DUQ_TELEGRAM_DRAFTS_SHORT,required,notEmpty"`
	DraftsShortSeconds environment.Positive `env:"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS,required,notEmpty"`
	DraftsLong         environment.Positive `env:"DUQ_TELEGRAM_DRAFTS_LONG,required,notEmpty"`
	DraftsLongSeconds  environment.Positive `env:"DUQ_TELEGRAM_DRAFTS_LONG_SECONDS,required,notEmpty"`
}

// API is the variable of the Bot API's address, which the installer's check of a token reads too.
type API struct {
	APIURL url.URL `env:"DUQ_TELEGRAM_API_URL,required,notEmpty"`
}

// readVariables reads the channel's variables from the environment lookup returns. An error names the variable.
func readVariables(lookup func(string) (string, bool)) (Config, error) {
	var v variables
	if err := environment.Parse(lookup, &v); err != nil {
		return Config{}, err
	}
	return Config{
		APIURL:      v.APIURL.String(),
		PollTimeout: time.Duration(v.PollTimeout) * time.Second,
		PollGrace:   time.Duration(v.PollGrace) * time.Second,
		DraftLimits: []Limit{
			{Calls: int(v.DraftsShort), Within: time.Duration(v.DraftsShortSeconds) * time.Second},
			{Calls: int(v.DraftsLong), Within: time.Duration(v.DraftsLongSeconds) * time.Second},
		},
	}, nil
}

// Name is the name of the channel: in origins, accounts and the configuration.
const Name = "telegram"

// credentialName names the channel's kept credential in an error.
const credentialName = "the credential of the channel " + Name

// tokenRefused is the installer's line under a token Telegram does not know.
const tokenRefused = "Telegram refused this token."

// Adapter returns the Telegram channel adapter: a bot, its token asked by the installer.
func Adapter() adapter.Adapter {
	return adapter.Adapter{
		New: func(lookup func(string) (string, bool), credential string, transport http.RoundTripper, log *slog.Logger) (channel.Channel, error) {
			cfg, err := readVariables(lookup)
			if err != nil {
				return nil, err
			}
			cfg.Token, cfg.Transport = credential, transport
			return New(cfg, log)
		},
		Install: &adapter.Install{
			Description: "Telegram bot, a token from @BotFather",
			Credential: adapter.Credential{
				Variable:    "DUQ_TELEGRAM_BOT_TOKEN",
				Title:       "Telegram bot token",
				Description: "Create a bot with @BotFather and paste its token.",
				Prompt:      "Telegram bot token (create a bot with @BotFather): ",
				Check:       checkToken,
			},
			Texts: adapter.Texts{
				Link:    "Open this link in Telegram",
				Waiting: "Waiting for you in Telegram",
				Written: "It has written to you in Telegram.",
			},
		},
	}
}

// checkToken asks Telegram, at the Bot API address of the configuration and through transport, whether it knows the
// bot of token. A token that Telegram rejects, or that does not have the form of a token, is refused.
func checkToken(ctx context.Context, token string, value func(context.Context, string) (string, error), transport http.RoundTripper) (string, bool, error) {
	var asked error
	var a API
	if err := environment.Parse(func(key string) (string, bool) {
		v, err := value(ctx, key)
		asked = err
		return v, err == nil
	}, &a); err != nil {
		return "", false, errors.Join(asked, err)
	}
	bot, err := newBot(token, a.APIURL.String(), transport)
	if err != nil {
		return tokenRefused, true, nil //nolint:nilerr // a token without the form of a token is refused.
	}
	_, err = bot.GetMe(ctx)
	if rejectsToken(err) {
		return tokenRefused, true, nil
	}
	return "", false, err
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

func (c caller) Call(ctx context.Context, address string, data *ta.RequestData) (*ta.Response, error) {
	resp, err := c.inner.Call(ctx, address, data)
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

// poll asks Telegram for the updates params name, the call bounded by the long poll and its grace.
func (c *Channel) poll(ctx context.Context, params *telego.GetUpdatesParams) ([]telego.Update, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.cfg.PollTimeout+c.cfg.PollGrace)
	defer cancel()
	return c.bot.GetUpdates(callCtx, params)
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

// badRequest reports whether err is Telegram's 400 whose description holds text: the Bot API tells such errors apart
// by their description alone.
func badRequest(err error, text string) bool {
	apiErr := apiError(err)
	return apiErr.ErrorCode == http.StatusBadRequest && strings.Contains(strings.ToLower(apiErr.Description), text)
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

// Receive receives updates by long polling until ctx ends, and hands every private message and private approval
// or choice callback query to accept. An update is confirmed to Telegram, by the offset of the next call, only after accept
// returned nil (and, for a callback query, after answerCallbackQuery succeeded). A failed call is repeated with the
// same offset after a growing pause; a call whose token Telegram rejects ends Receive with an error.
func (c *Channel) Receive(ctx context.Context, accept func(context.Context, channel.Inbound) error) error {
	offset := 0
	for {
		updates, err := backoff.Retry(ctx, func() ([]telego.Update, error) {
			updates, err := c.poll(ctx, &telego.GetUpdatesParams{
				Offset:         offset,
				Timeout:        int(c.cfg.PollTimeout / time.Second),
				AllowedUpdates: []string{"message", "callback_query"},
			})
			if rejectsToken(err) {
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

// take acts on one update: a private approval or choice callback query or a message in a private chat, with its text or
// with an empty one, goes to accept with its sender, and every other update is ignored.
func (c *Channel) take(ctx context.Context, u telego.Update, accept func(context.Context, channel.Inbound) error) error {
	if cq := u.CallbackQuery; cq != nil {
		return c.takeCallback(ctx, u.UpdateID, cq, accept)
	}
	m := u.Message
	if !private(m) {
		c.log.Info("update ignored", "update_id", u.UpdateID)
		return nil
	}
	name, words := command(m)
	return accept(ctx, channel.Inbound{
		ID:      strconv.Itoa(u.UpdateID),
		Sender:  strconv.FormatInt(m.From.ID, 10),
		Address: strconv.FormatInt(m.Chat.ID, 10),
		Text:    m.Text,
		Command: name,
		Words:   words,
	})
}

// takeCallback handles one callback query update: valid approval button presses and choice button presses in private
// chats are handed to accept and acknowledged only after accept returns nil, a refusal of the acknowledgement as too
// old counting as success; all other callback queries are ignored.
func (c *Channel) takeCallback(ctx context.Context, updateID int, cq *telego.CallbackQuery, accept func(context.Context, channel.Inbound) error) error {
	if cq.Message == nil || cq.From.ID == 0 || cq.Message.GetChat().Type != telego.ChatTypePrivate {
		c.log.Info("update ignored", "update_id", updateID)
		return nil
	}
	in := channel.Inbound{
		ID:      strconv.Itoa(updateID),
		Sender:  strconv.FormatInt(cq.From.ID, 10),
		Address: strconv.FormatInt(cq.Message.GetChat().ID, 10),
	}
	if choice, ok := strings.CutPrefix(cq.Data, choicePrefix); ok {
		in.Choice = &channel.ChoicePress{ID: choice}
	} else {
		id, approved, ok := parseApprovalData(cq.Data)
		if !ok {
			c.log.Info("update ignored", "update_id", updateID)
			return nil
		}
		in.Approval = &channel.ApprovalPress{ID: id, Approved: approved}
	}
	if err := accept(ctx, in); err != nil {
		return err
	}
	err := c.bot.AnswerCallbackQuery(ctx, &telego.AnswerCallbackQueryParams{CallbackQueryID: cq.ID})
	if err == nil || badRequest(err, "query is too old") {
		return nil
	}
	return err
}

// command returns the name of the command m begins with and the words of its text after the command: Telegram marks
// a command by a bot_command entity, and m begins with one when that entity is at offset 0
// (https://core.telegram.org/bots/api#messageentity). The name is the entity's text, measured in UTF-16 code units,
// after the slash and without the bot's username after an "@". A message without that entity, or whose entity does not lie inside its text, begins with no command, and its name and
// words are empty.
func command(m *telego.Message) (string, []string) {
	units := utf16.Encode([]rune(m.Text))
	for _, e := range m.Entities {
		if e.Type == telego.EntityTypeBotCommand && e.Offset == 0 && 1 <= e.Length && e.Length <= len(units) {
			marked := string(utf16.Decode(units[:e.Length]))
			name, _, _ := strings.Cut(marked[1:], "@")
			return name, strings.Fields(string(utf16.Decode(units[e.Length:])))
		}
	}
	return "", nil
}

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
	parts := cut(text, richLimit, true)
	messages := make([]telego.InputRichMessage, len(parts))
	for i, part := range parts {
		messages[i] = telego.InputRichMessage{Markdown: part}
	}
	return messages
}
