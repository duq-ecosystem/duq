package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel/telegram"
)

// ask prints the question and returns the next line of the answers without the spaces around it. A cancelled ctx
// ends the wait for the answer: a read of a terminal cannot be cancelled, so the read is left to end with the process.
func (c *config) ask(ctx context.Context, question string) (string, error) {
	if _, err := fmt.Fprint(c.o.Out, question); err != nil {
		return "", err
	}
	type answer struct {
		line string
		err  error
	}
	read := make(chan answer, 1)
	go func() {
		line, err := c.answers.ReadString('\n')
		read <- answer{line, err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case a := <-read:
		if errors.Is(a.err, io.EOF) && a.line == "" {
			return "", fmt.Errorf("no answer to the question %q", strings.TrimSpace(question))
		}
		if a.err != nil && !errors.Is(a.err, io.EOF) {
			return "", a.err
		}
		return strings.TrimSpace(a.line), nil
	}
}

// token asks for the bot token until Telegram accepts the answer.
func (c *config) token(ctx context.Context) (string, error) {
	apiURL, err := c.value(ctx, keyAPIURL)
	if err != nil {
		return "", err
	}
	for {
		token, err := c.ask(ctx, "Telegram bot token (create a bot with @BotFather): ")
		if err != nil {
			return "", err
		}
		_, err = telegram.Username(ctx, token, apiURL)
		switch {
		case errors.Is(err, telegram.ErrTokenRefused):
			if _, err := fmt.Fprintln(c.o.Out, "Telegram refused this token."); err != nil {
				return "", err
			}
		case err != nil:
			return "", err
		default:
			return token, nil
		}
	}
}
