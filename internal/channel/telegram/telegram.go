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
	"strings"
	"sync"
	"time"

	"github.com/mymmrac/telego"
	ta "github.com/mymmrac/telego/telegoapi"
)

// errRefused is the error of a token Telegram rejects.
var errRefused = errors.New("the platform refuses the credential")

// refused returns err, an error of the bot's token, naming the channel's kept credential and errRefused.
func refused(err error) error {
	return fmt.Errorf("the credential of the channel %s: %w: %w", Name, errRefused, err)
}

// Channel talks to the Telegram Bot API as one bot.
type Channel struct {
	vars       variables
	bot        *telego.Bot
	transport  http.RoundTripper
	log        *slog.Logger
	pace       *pace
	compacting *compactionDrafts
	recovered  chan struct{}

	meMu        sync.Mutex
	botID       int64
	botUsername string
	meKnown     bool

	groups *groupMetaCache
}

// newChannel returns the channel of the bot of token configured by vars, its calls going through transport.
func newChannel(vars variables, token string, transport http.RoundTripper, log *slog.Logger) (*Channel, error) {
	bot, err := newBot(token, vars.API, transport)
	if err != nil {
		return nil, fmt.Errorf("the credential of the channel %s: %w", Name, err)
	}
	limits := []limit{
		{calls: int(vars.DraftsShort), within: vars.DraftsShortSeconds.Duration()},
		{calls: int(vars.DraftsLong), within: vars.DraftsLongSeconds.Duration()},
	}
	return &Channel{
		vars: vars, bot: bot, transport: transport, log: log,
		pace: newPace(limits), compacting: newCompactionDrafts(), recovered: make(chan struct{}, 1),
		groups: newGroupMetaCache(),
	}, nil
}

// Recovered returns a channel that receives once each time a poll succeeds after a prior poll failed.
func (c *Channel) Recovered() <-chan struct{} { return c.recovered }

// newBot returns the client of the bot of token at the Bot API server of api, whose calls go through transport. It
// uses the standard HTTP client, so that a cancelled context ends a call at once, and no error of a call holds the
// token. It refuses a nil transport.
func newBot(token string, api API, transport http.RoundTripper) (*telego.Bot, error) {
	if transport == nil {
		return nil, errors.New("the bot has no transport")
	}
	return telego.NewBot(token,
		telego.WithAPIServer(api.APIURL.String()),
		telego.WithAPICaller(caller{
			inner: ta.HTTPCaller{Client: &http.Client{Transport: transport}}, token: token, timeout: api.CallTimeout.Duration(),
		}),
		telego.WithDiscardLogger(),
	)
}

// caller makes the calls of a bot. A call whose context has no deadline, every call but getUpdates, which has its own,
// is bounded by timeout. The address of a call holds the token, and the error of a failed call quotes the address:
// caller replaces the token in it.
type caller struct {
	inner   ta.HTTPCaller
	token   string
	timeout time.Duration
}

func (c caller) Call(ctx context.Context, address string, data *ta.RequestData) (*ta.Response, error) {
	if _, bounded := ctx.Deadline(); !bounded {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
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
	return apiErr.ErrorCode == http.StatusBadRequest && strings.Contains(strings.ToLower(apiErr.Description), strings.ToLower(text))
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
