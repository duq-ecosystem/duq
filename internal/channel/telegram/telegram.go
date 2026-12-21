// Package telegram is the Telegram channel adapter, one bot that receives messages and button presses by long polling,
// sends answers, drafts, approval cards and choices as rich messages, pairs the owner by its start link, and declares
// its question and texts to the installer.
package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"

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

// refused returns err, an error of the bot's token, naming the channel's kept credential and adapter.ErrRefused.
func refused(err error) error {
	return fmt.Errorf("the credential of the channel %s: %w: %w", Name, adapter.ErrRefused, err)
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
		return nil, refused(err)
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

// Check asks Telegram who the bot is. Any failure is an error: a token Telegram rejects is adapter.ErrRefused and names
// the channel's credential, any other failure names the call.
func (c *Channel) Check(ctx context.Context) error {
	_, err := c.bot.GetMe(ctx)
	switch {
	case err == nil:
		return nil
	case rejectsToken(err):
		return refused(err)
	default:
		return fmt.Errorf("telegram getMe: %w", err)
	}
}
