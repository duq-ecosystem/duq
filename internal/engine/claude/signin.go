package claude

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
)

// The form of the token "<CLI> setup-token" prints, as OpenClaw checks it: its prefix and its shortest length.
const (
	tokenPrefix = "sk-ant-oat01-" //nolint:gosec // G101: the prefix every such token shares, not a credential.
	tokenLength = 80
)

var (
	errNoTerminal  = errors.New("the Claude sign-in needs a terminal")
	errTokenPrefix = errors.New("the token does not start with " + tokenPrefix)
	errTokenLength = errors.New("the token is too short; paste the whole token")
)

// tokenQuestion is what the sign-in asks the owner once the CLI has printed the token, which the owner has copied.
const tokenQuestion = "Paste the token the Claude CLI printed above"

// runtimeSignInSteps returns what the owner does on the screen of "<CLI> setup-token" and with the token it prints.
// Nothing but these lines tells the owner that the token is to be copied.
func runtimeSignInSteps() []string {
	return []string{
		"The Claude CLI shows a link. Open it in a browser and sign in.",
		"Paste the code the browser shows into the CLI.",
		"The CLI prints a token that starts with " + tokenPrefix + ".",
		"Select the whole token, every row of it, and copy it.",
		"Duq asks for the token right after. Paste it there.",
	}
}

// RuntimeSignIn runs "<CLI> setup-token" with the engine's environment and directory on the owner's terminal t, where
// the CLI shows its link, asks for the code and prints the token on its own screen. Duq reads nothing of it. The CLI's
// sign-in is a dialogue of its own, so it needs a terminal.
func RuntimeSignIn(ctx context.Context, cfg adapter.Config, t adapter.Terminal) error {
	if !term.IsTerminal(int(t.In.Fd())) {
		return errNoTerminal
	}
	cmd, err := command(ctx, cfg, "", "setup-token")
	if err != nil {
		return err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = t.In, t.Out, t.Err
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the Claude sign-in failed: %w", err)
	}
	return nil
}

// Login asks the owner for the token the CLI printed, checks it by one step of the CLI and keeps it.
func Login(ctx context.Context, cfg adapter.Config, d adapter.Dialogue) error {
	return newEngine(cfg, mcpbridge.Loopback(cfg.Listen)).login(ctx, d)
}

// subscriptionToken returns the answer without its white space, which the rows of a token the terminal wrapped and
// the owner copied together bring, or the error of a result that does not have the form of a token.
func subscriptionToken(answer string) (string, error) {
	token := strings.Join(strings.Fields(answer), "")
	switch {
	case !strings.HasPrefix(token, tokenPrefix):
		return "", errTokenPrefix
	case len(token) < tokenLength:
		return "", errTokenLength
	}
	return token, nil
}

// login asks the owner for the token in the dialogue and, within the dialogue's check, makes one step of the CLI with
// it, the one-word prompt of a sign-in, and keeps a token the CLI accepts. A refused token ends the attempt with
// errTokenRefused as an adapter.RefusalError; an answer without the form of a token is refused before the CLI is
// asked. The engine is closed after its step.
func (e *Engine) login(ctx context.Context, d adapter.Dialogue) error {
	answer, err := d.Ask(ctx, tokenQuestion)
	if err != nil {
		return err
	}
	token, err := subscriptionToken(answer)
	if err != nil {
		return adapter.RefusalError{Err: err}
	}
	return d.Check(ctx, func(ctx context.Context) error {
		_, err := e.timed(ctx, engine.Request{
			System:   "Answer in one word.",
			Messages: []dialog.Message{dialog.TextMessage(dialog.User, "Hello")},
		}, token)
		err = errors.Join(err, e.Close())
		switch {
		case errors.Is(err, errTokenRefused):
			return adapter.RefusalError{Err: err}
		case err != nil:
			return err
		}
		return e.Config.Credentials.Save(ctx, token)
	})
}
