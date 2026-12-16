package install

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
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

// confirm asks the question until the answer is y or n, and reports whether it is y.
func (c *config) confirm(ctx context.Context, question string) (bool, error) {
	for {
		answer, err := c.ask(ctx, question)
		switch {
		case err != nil:
			return false, err
		case answer == "y":
			return true, nil
		case answer == "n":
			return false, nil
		}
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

// owner waits for the first private message to the bot and asks whether its sender is the owner, until the answer is
// yes, and returns the sender's identifier.
func (c *config) owner(ctx context.Context) (string, error) {
	token, apiURL, pollTimeout, err := c.bot(ctx)
	if err != nil {
		return "", err
	}
	username, err := telegram.Username(ctx, token, apiURL)
	if err != nil {
		return "", fmt.Errorf("%s: %w", keyToken, err)
	}
	if _, err := fmt.Fprintf(c.o.Out, "Open https://t.me/%s and press Start, or send any message.\n", username); err != nil {
		return "", err
	}
	for {
		id, firstName, err := telegram.FirstSender(ctx, token, apiURL, pollTimeout)
		if err != nil {
			return "", err
		}
		if _, err := fmt.Fprintf(c.o.Out, "Owner: %s (%d)\n", firstName, id); err != nil {
			return "", err
		}
		yes, err := c.confirm(ctx, "Is this you? [y/n]: ")
		if err != nil || yes {
			return strconv.FormatInt(id, 10), err
		}
	}
}

// bot returns the token, the address of the Bot API server and the polling timeout the installation uses.
func (c *config) bot(ctx context.Context) (token, apiURL string, pollTimeout int, err error) {
	if token, err = c.value(ctx, keyToken); err != nil {
		return "", "", 0, err
	}
	if apiURL, err = c.value(ctx, keyAPIURL); err != nil {
		return "", "", 0, err
	}
	timeout, err := c.value(ctx, keyPollTimeout)
	if err != nil {
		return "", "", 0, err
	}
	if pollTimeout, err = strconv.Atoi(timeout); err != nil {
		return "", "", 0, fmt.Errorf("%s: %w", keyPollTimeout, err)
	}
	return token, apiURL, pollTimeout, nil
}
