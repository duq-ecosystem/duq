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

	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"

	"github.com/duq-ecosystem/duq/internal/environment"
)

// variables are the channel's variables of the environment.
type variables struct {
	API
	// PollTimeout is how long Telegram holds a getUpdates call open when there is nothing to deliver.
	PollTimeout environment.Seconds `env:"DUQ_TELEGRAM_POLL_TIMEOUT,required,notEmpty"`
	// PollGrace is how much longer than PollTimeout the channel waits for Telegram's answer to a getUpdates call.
	PollGrace environment.Seconds `env:"DUQ_TELEGRAM_POLL_GRACE,required,notEmpty"`
	// The drafts are Telegram's two limits of draft calls to one chat: at most so many calls within so many seconds.
	DraftsShort        environment.Positive `env:"DUQ_TELEGRAM_DRAFTS_SHORT,required,notEmpty"`
	DraftsShortSeconds environment.Seconds  `env:"DUQ_TELEGRAM_DRAFTS_SHORT_SECONDS,required,notEmpty"`
	DraftsLong         environment.Positive `env:"DUQ_TELEGRAM_DRAFTS_LONG,required,notEmpty"`
	DraftsLongSeconds  environment.Seconds  `env:"DUQ_TELEGRAM_DRAFTS_LONG_SECONDS,required,notEmpty"`
}

// API is the variable of the Bot API's address, which the installer's check of a token reads too.
type API struct {
	APIURL url.URL `env:"DUQ_TELEGRAM_API_URL,required,notEmpty"`
}

// errRefused is the error of a token Telegram rejects.
var errRefused = errors.New("the platform refuses the credential")

// refused returns err, an error of the bot's token, naming the channel's kept credential and errRefused.
func refused(err error) error {
	return fmt.Errorf("the credential of the channel %s: %w: %w", Name, errRefused, err)
}

// Channel talks to the Telegram Bot API as one bot.
type Channel struct {
	vars variables
	bot  *telego.Bot
	log  *slog.Logger
	pace *pace
}

// newChannel returns the channel of the bot of token configured by vars, its calls going through transport.
func newChannel(vars variables, token string, transport http.RoundTripper, log *slog.Logger) (*Channel, error) {
	bot, err := newBot(token, vars.APIURL.String(), transport)
	if err != nil {
		return nil, fmt.Errorf("the credential of the channel %s: %w", Name, err)
	}
	limits := []limit{
		{calls: int(vars.DraftsShort), within: vars.DraftsShortSeconds.Duration()},
		{calls: int(vars.DraftsLong), within: vars.DraftsLongSeconds.Duration()},
	}
	return &Channel{vars: vars, bot: bot, log: log, pace: newPace(limits)}, nil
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

// Check asks Telegram who the bot is, as getMe does.
func (c *Channel) Check(ctx context.Context) error {
	_, err := getMe(ctx, c.bot)
	return err
}

// getMe asks Telegram who bot is. Any failure is an error: a token Telegram rejects is errRefused and names
// the channel's credential, any other failure names the call.
func getMe(ctx context.Context, bot *telego.Bot) (*telego.BotFullInfo, error) {
	me, err := bot.GetMe(ctx)
	switch {
	case err == nil:
		return me, nil
	case rejectsToken(err):
		return nil, refused(err)
	default:
		return nil, fmt.Errorf("telegram getMe: %w", err)
	}
}
