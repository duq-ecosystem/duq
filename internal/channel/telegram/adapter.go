package telegram

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/environment"
)

// Name is the name of the channel: in origins, accounts and the configuration.
const Name = "telegram"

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
