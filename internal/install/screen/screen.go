// Package screen is the terminal of the installer, of the pairing and of a sign-in: on a terminal the styled screen,
// without one the plain screen, which prints lines.
package screen

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/colorprofile"
	"golang.org/x/term"

	"github.com/duq-ecosystem/duq/internal/install"
)

// The texts of the check of an answer and of a sign-in: the same for every question and every engine.
const (
	checking    = "Checking the answer"
	signedIn    = "Signed in"
	emptyAnswer = "The answer is empty."
)

// stepsHeading is the line above the steps of a runtime's sign-in: the same for every engine.
const stepsHeading = "The steps of this sign-in:"

// numbered returns the heading, the steps under it, each on a line after its number, and an empty line; nothing when
// there are no steps.
func numbered(heading string, steps []string) string {
	if len(steps) == 0 {
		return ""
	}
	var text strings.Builder
	text.WriteString(heading + "\n")
	for n, step := range steps {
		fmt.Fprintf(&text, "%d. %s\n", n+1, step)
	}
	return text.String() + "\n"
}

// Display is what a screen is drawn on: whether it is a terminal, and the colour profile of one. A program of the
// styled screen learns the size of a terminal from Bubble Tea's window-size messages alone: Bubble Tea reads the size
// of a terminal when the program starts and at every change, and takes COLUMNS and LINES, or 80 by 24, for a
// dimension the terminal reports as zero.
type Display struct {
	Terminal bool
	// Cols and Rows are the size of the first window-size message where the output is no terminal, as a test's
	// screen in memory; Measure leaves them zero, for Bubble Tea ignores them on a terminal.
	Cols, Rows int
	Profile    colorprofile.Profile
}

// Measure returns the display of in and out: a terminal when both are terminals, with the colour profile out and
// environ give it.
func Measure(in, out *os.File, environ []string) Display {
	if !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return Display{}
	}
	return Display{Terminal: true, Profile: colorprofile.Detect(out, environ)}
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
	// Pair shows the link the owner opens, after what the owner does with it, then runs run while it shows what is
	// waited for, and then the line run returned.
	Pair(ctx context.Context, prompt, link, title string, run func(ctx context.Context) (string, error)) error
} {
	if d.Terminal {
		return newStyled(d, in, out, environ)
	}
	return NewPlain(in, out, nil)
}

// ForSignIn returns Duq's screen of an engine's sign-in, as For chooses it.
func ForSignIn(d Display, in io.Reader, out io.Writer, environ []string) interface {
	// Ask asks the question until check accepts the answer, which it is given without the spaces around it and never
	// empty: a refusal of check is shown under the question, which stays for the next answer, and an error of check
	// ends the question. While check runs it shows that the answer is being checked.
	Ask(ctx context.Context, question string, check func(ctx context.Context, answer string) (refusal string, err error)) error
	// Check runs run while it shows that the sign-in is being checked, then shows the outcome; it returns run's error.
	Check(ctx context.Context, run func(ctx context.Context) error) error
	// Steps shows, before a runtime's own sign-in, what its screen asks of the owner: the steps numbered under a
	// heading, then an empty line; nothing when there are no steps.
	Steps(steps []string) error
} {
	if d.Terminal {
		return signIn{newStyled(d, in, out, environ)}
	}
	return signIn{NewPlain(in, out, nil)}
}

// signIn is Duq's screen of an engine's sign-in: a question and a wait of the installer's screen it is shown on.
type signIn struct {
	on interface {
		Ask(ctx context.Context, question install.Question, check install.Check) (string, error)
		Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error
		Steps(steps []string) error
	}
}

// Ask asks the question of the screen, with the plain prompt "<question>: ", whose check refuses an empty answer
// before check is asked.
func (s signIn) Ask(ctx context.Context, question string, check func(ctx context.Context, answer string) (string, error)) error {
	_, err := s.on.Ask(ctx, install.Question{Title: question, Prompt: question + ": ", Accepted: signedIn},
		func(ctx context.Context, answer string) (string, error) {
			if answer == "" {
				return emptyAnswer, nil
			}
			return check(ctx, answer)
		})
	return err
}

// Check waits for run beside "Checking the answer", then shows "Signed in".
func (s signIn) Check(ctx context.Context, run func(ctx context.Context) error) error {
	return s.on.Wait(ctx, checking, func(ctx context.Context) (string, error) {
		return signedIn, run(ctx)
	})
}

// Steps shows the steps on the screen.
func (s signIn) Steps(steps []string) error { return s.on.Steps(steps) }
