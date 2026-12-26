package telegram

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/mymmrac/telego"
	initdata "github.com/telegram-mini-apps/init-data-golang"

	"github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/environment"
)

// Name is the name of the channel: in origins, accounts and the configuration.
const Name = "telegram"

// tokenRefused is the installer's line under a token Telegram does not know.
const tokenRefused = "Telegram refused this token."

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
	// VoiceMaxBytes bounds the size of an inbound voice attachment downloaded from Telegram.
	VoiceMaxBytes environment.Positive `env:"DUQ_VOICE_MAX_BYTES" envDefault:"10485760"`
	// MediaMaxBytes bounds the size of an inbound photo or file attachment downloaded from Telegram (Bot API ceiling: 20 MiB).
	MediaMaxBytes environment.Positive `env:"DUQ_MEDIA_MAX_BYTES" envDefault:"20971520"`
}

// API is the variables of the Bot API's address and of the time bound of a call, which the installer's check of a
// token reads too.
type API struct {
	APIURL url.URL `env:"DUQ_TELEGRAM_API_URL,required,notEmpty"`
	// CallTimeout is how long a call of the Bot API other than getUpdates may take.
	CallTimeout environment.Seconds `env:"DUQ_TELEGRAM_CALL_TIMEOUT,required,notEmpty"`
}

// Adapter returns the Telegram channel adapter: a bot, its token asked by the installer, its calls to Telegram
// through transport.
func Adapter(transport http.RoundTripper) adapter.Adapter {
	return adapter.Adapter{
		New: func(lookup func(string) (string, bool), credential string, log *slog.Logger) (adapter.Checked, error) {
			var v variables
			if err := environment.Parse(lookup, &v); err != nil {
				return nil, err
			}
			c, err := newChannel(v, credential, transport, log)
			if err != nil {
				return nil, err
			}
			return c, nil
		},
		Install: &adapter.Install{
			Description: "Telegram bot, a token from @BotFather",
			Credential: adapter.Credential{
				Variable:    "DUQ_TELEGRAM_BOT_TOKEN",
				Title:       "Telegram bot token",
				Description: "Create a bot with @BotFather and paste its token.",
				Prompt:      "Telegram bot token (create a bot with @BotFather): ",
				Check: func(ctx context.Context, token string, lookup func(string) (string, bool)) (string, error) {
					return checkToken(ctx, token, lookup, transport)
				},
			},
			Texts: adapter.Texts{
				Link:    "Open this link in Telegram",
				Waiting: "Waiting for you in Telegram",
				Written: "It has written to you in Telegram.",
			},
		},
		ValidateLaunch: validateLaunch,
	}
}

func validateLaunch(raw, credential string, maxAge time.Duration) (string, error) {
	if err := initdata.Validate(raw, credential, maxAge); err != nil {
		return "", err
	}
	parsed, err := initdata.Parse(raw)
	if err != nil {
		return "", err
	}
	if parsed.User.ID == 0 {
		return "", errors.New("launch data has no user")
	}
	return strconv.FormatInt(parsed.User.ID, 10), nil
}

// checkToken asks Telegram, at the Bot API address of the configuration lookup returns and through transport, whether
// it knows the bot of token. A token that Telegram rejects, or that does not have the form of a token, is refused.
func checkToken(ctx context.Context, token string, lookup func(string) (string, bool), transport http.RoundTripper) (string, error) {
	var a API
	if err := environment.Parse(lookup, &a); err != nil {
		return "", err
	}
	bot, err := newBot(token, a, transport)
	if errors.Is(err, telego.ErrInvalidToken) || errors.Is(err, telego.ErrEmptyToken) {
		return tokenRefused, nil
	}
	if err != nil {
		return "", err
	}
	_, err = getMe(ctx, bot)
	if errors.Is(err, errRefused) {
		return tokenRefused, nil
	}
	return "", err
}
