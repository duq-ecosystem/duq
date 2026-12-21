// Package screen is the terminal of the installer, of the pairing and of a sign-in: on a terminal the styled screen,
// without one the plain screen, which prints lines.
package screen

import (
	"context"
	"io"
	"os"

	"github.com/charmbracelet/colorprofile"
	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/internal/install"
)

// The texts of the check of a sign-in's answer: the same for every engine.
const (
	checking = "Checking the answer"
	signedIn = "Signed in"
)

// notEmpty refuses an empty answer: a sign-in has nothing to do with one.
func notEmpty(_ context.Context, answer string) (string, error) {
	if answer == "" {
		return "The answer is empty.", nil
	}
	return "", nil
}

// Display is what a screen is drawn on: whether it is a terminal, and the size and the colour profile of one.
type Display struct {
	Terminal   bool
	Cols, Rows int
	Profile    colorprofile.Profile
}

// Measure returns the display of in and out: a terminal when both are terminals, with the size of out and the colour
// profile out and environ give it.
func Measure(in, out *os.File, environ []string) (Display, error) {
	if !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return Display{}, nil
	}
	cols, rows, err := term.GetSize(int(out.Fd()))
	return Display{Terminal: true, Cols: cols, Rows: rows, Profile: colorprofile.Detect(out, environ)}, err
}

// For returns the installer's screen on in and out: the styled one, which runs with the environment environ, on a
// terminal, and the plain one otherwise; errOut receives the standard error of the plain screen's steps.
func For(d Display, in io.Reader, out, errOut io.Writer, environ []string) install.Screen {
	if d.Terminal {
		return newStyled(d, in, out, environ)
	}
	return NewPlain(in, out, errOut)
}

// ForPairing returns the screen of the pairing, as For chooses it.
func ForPairing(d Display, in io.Reader, out io.Writer, environ []string) interface {
	// Link shows the link the owner opens, after what the owner does with it.
	Link(ctx context.Context, prompt, link string) error
	// Wait runs run while it shows what is waited for, then shows the line run returned.
	Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error
} {
	if d.Terminal {
		return newStyled(d, in, out, environ)
	}
	return NewPlain(in, out, nil)
}

// ForSignIn returns Duq's screen of an engine's sign-in, as For chooses it.
func ForSignIn(d Display, in io.Reader, out io.Writer, environ []string) interface {
	// Ask asks the question until the answer is not empty, and returns it without the spaces around it.
	Ask(ctx context.Context, question string) (string, error)
	// Refused shows the text of an attempt the runtime or the provider refused, above the next attempt.
	Refused(ctx context.Context, text string) error
	// Check runs run while it shows that the answer is being checked, then shows the outcome; it returns run's error.
	Check(ctx context.Context, run func(ctx context.Context) error) error
} {
	if d.Terminal {
		return styledSignIn{newStyled(d, in, out, environ)}
	}
	return plainSignIn{NewPlain(in, out, nil)}
}
