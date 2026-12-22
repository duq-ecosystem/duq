package claude

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
)

var errNoTerminal = errors.New("the Claude sign-in needs a terminal")

// tokenQuestion is what the sign-in asks the owner once the CLI has printed the token.
const tokenQuestion = "Token the Claude CLI printed above"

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
	return newEngine(cfg, mcpbridge.Loopback).login(ctx, d)
}

// login asks the owner for the token in the dialogue and, within the dialogue's check, makes one step of the CLI with
// it, the one-word prompt of a sign-in, and keeps a token the CLI accepts. A refused token ends the attempt with
// errTokenRefused as an adapter.RefusalError. The engine is closed after its step.
func (e *Engine) login(ctx context.Context, d adapter.Dialogue) error {
	token, err := d.Ask(ctx, tokenQuestion)
	if err != nil {
		return err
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
		return e.cfg.Credentials.Save(ctx, token)
	})
}
