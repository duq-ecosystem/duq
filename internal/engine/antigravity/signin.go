package antigravity

import (
	"context"
	"errors"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// errNotSignedIn is the outcome of a sign-in the CLI ended well whose status is signed out.
var errNotSignedIn = errors.New("the Antigravity CLI ended its sign-in, but its status is signed out")

// Login runs "<runtime> login --no-browser" with the engine's environment and directory on the owner's terminal t,
// where it shows its link and asks for the code on its own. Duq reads nothing of it: within the dialogue's check, the
// runtime's status decides the outcome of a sign-in the CLI ended well.
func Login(ctx context.Context, cfg adapter.Config, d adapter.Dialogue, t adapter.Terminal) error {
	cmd := command(ctx, cfg, "login", "--no-browser")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = t.In, t.Out, t.Err
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("the Antigravity sign-in failed: %w", err)
	}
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
