package claude

import (
	"context"
	"errors"
	"strings"

	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
)

var errNoTerminal = errors.New("the Claude sign-in needs a terminal")

// tokenQuestion is what the sign-in asks the owner once the CLI has printed the token, which the owner has copied.
const tokenQuestion = "Paste the token the Claude CLI printed above"

// runtimeSignInSteps returns what the owner does on the screen of "<CLI> setup-token" and with the token it prints.
// Nothing but these lines tells the owner that the token is to be copied.
func runtimeSignInSteps() []string {
	return []string{
		"The Claude CLI shows a link. Open it in a browser and sign in.",
		"Paste the code the browser shows into the CLI.",
		"The CLI prints a token that starts with sk-ant-oat01-.",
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
	return process.SignIn(cmd, t, "Claude")
}

// Login asks the owner for the token the CLI printed until one is accepted, and keeps it. Each token is checked by
// one step of the CLI on an engine of its own.
func Login(ctx context.Context, cfg adapter.Config, d adapter.Dialogue) error {
	return login(ctx, cfg, d, func() *Engine { return newEngine(cfg, mcpbridge.Loopback(cfg.Listen)) })
}

// login is the sign-in by the token: the token is checked on the engine build returns.
func login(ctx context.Context, cfg adapter.Config, d adapter.Dialogue, build func() *Engine) error {
	return adapter.Secret{Question: tokenQuestion, Form: withoutSpace, Check: func(ctx context.Context, token string) error {
		return build().accepts(ctx, token)
	}}.Login(ctx, cfg, d)
}

// withoutSpace returns the answer without its white space, which the rows of a token the terminal wrapped and the
// owner copied together bring.
func withoutSpace(answer string) string { return strings.Join(strings.Fields(answer), "") }

// accepts checks the token by one step of the CLI with it, the one-word prompt of a sign-in, and closes the engine
// after the step. A token the CLI refuses is errTokenRefused as an adapter.RefusalError.
func (e *Engine) accepts(ctx context.Context, token string) error {
	_, err := e.timed(ctx, engine.Request{
		System:   "Answer in one word.",
		Messages: []dialog.Message{dialog.TextMessage(dialog.User, "Hello")},
	}, token)
	if err = errors.Join(err, e.Close()); errors.Is(err, errTokenRefused) {
		return adapter.RefusalError{Err: err}
	}
	return err
}
