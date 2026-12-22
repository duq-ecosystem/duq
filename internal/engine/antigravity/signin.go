package antigravity

import (
	"context"
	"errors"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// errNotSignedIn is the outcome of a sign-in the CLI ended well whose status is signed out.
var errNotSignedIn = errors.New("the Antigravity CLI ended its sign-in, but its status is signed out")

// runtimeSignInSteps returns what the owner does on the screen of "<runtime> login --no-browser", which shows a link
// and asks for the authorization code, and what Duq does after it.
func runtimeSignInSteps() []string {
	return []string{
		"The Antigravity CLI shows a link. Open it in a browser and sign in.",
		"Paste the authorization code the page gives into the CLI.",
		"Duq checks the sign-in right after.",
	}
}

// RuntimeSignIn runs "<runtime> login --no-browser" with the engine's environment and directory on the owner's
// terminal t, where it shows its link and asks for the code on its own. Duq reads nothing of it.
func RuntimeSignIn(ctx context.Context, cfg adapter.Config, t adapter.Terminal) error {
	cmd := command(ctx, cfg, "login", "--no-browser")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = t.In, t.Out, t.Err
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the Antigravity sign-in failed: %w", err)
	}
	return nil
}

// Login decides, within the dialogue's check, the outcome of a sign-in the CLI ended well by the runtime's status.
func Login(ctx context.Context, cfg adapter.Config, d adapter.Dialogue) error {
	return d.Check(ctx, func(ctx context.Context) error {
		signedIn, err := SignedIn(ctx, cfg)
		if err != nil {
			return err
		}
		if !signedIn {
			return errNotSignedIn
		}
		return nil
	})
}
