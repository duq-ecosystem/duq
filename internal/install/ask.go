package install

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/internal/channel/telegram"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// tokenQuestion is the question of the bot token.
func tokenQuestion() screen.Question {
	return screen.Question{
		Title:       "Telegram bot token",
		Description: "Create a bot with @BotFather and paste its token.",
		Prompt:      "Telegram bot token (create a bot with @BotFather): ",
	}
}

// token asks for the bot token until Telegram accepts the answer.
func (c *config) token(ctx context.Context) (string, error) {
	apiURL, err := c.value(ctx, keyAPIURL)
	if err != nil {
		return "", err
	}
	return c.o.Screen.Ask(ctx, tokenQuestion(), func(ctx context.Context, token string) (string, error) {
		_, err := telegram.Username(ctx, token, apiURL)
		if errors.Is(err, telegram.ErrTokenRefused) {
			return "Telegram refused this token.", nil
		}
		return "", err
	})
}
