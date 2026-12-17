// Package screen is the terminal of the installer: its header, its questions, its steps and its closing. On a terminal
// it is styled; without one it prints plain lines.
package screen

import (
	"context"
	"errors"
	"io"
	"os"

	"golang.org/x/term"
)

// ErrInterrupted is returned by a method of a screen in which the owner pressed Ctrl-C.
var ErrInterrupted = errors.New("interrupted")

// Screen is the terminal of the installer: its dialogue and its steps.
type Screen interface {
	Dialogue
	// Step runs run with the writers its output goes to, and shows that it runs and how it ended.
	Step(ctx context.Context, title string, run func(ctx context.Context, stdout, stderr io.Writer) error) error
	// Follow shows the title while it waits for each line next returns, shows each line, and ends with the line next
	// returns as done, or with its error.
	Follow(ctx context.Context, title string, next func(ctx context.Context) (line string, done bool, err error)) error
}

// Dialogue is what the installer shows and asks.
type Dialogue interface {
	// Header shows what is being installed.
	Header() error
	// Choose asks the question until one of options is chosen, and returns its name.
	Choose(ctx context.Context, question string, options []Option) (string, error)
	// Ask asks the question until check accepts the answer, and returns the answer without the spaces around it.
	Ask(ctx context.Context, question Question, check Check) (string, error)
	// Done shows that the installation is over: the title, and the note where there is room for it.
	Done(title, note string) error
}

// Pairing is the terminal of the command that pairs the owner.
type Pairing interface {
	// Link shows the link the owner opens, after what the owner does with it.
	Link(prompt, link string) error
	// Wait runs run while it shows what is waited for, then shows the line run returned.
	Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error
}

// Option is one answer of a choice.
type Option struct {
	Name        string
	Description string
}

// Question is a question with an answer to type.
type Question struct {
	Title       string
	Description string
	// Prompt is the line a plain screen asks with.
	Prompt string
}

// Check checks an answer. A problem asks the question again and is shown with it; an error ends the question.
type Check func(ctx context.Context, answer string) (problem string, err error)

// For returns the styled screen when in and out are both terminals, and the plain one otherwise; errOut receives the
// standard error of the plain screen's steps.
func For(in, out, errOut *os.File) Screen {
	if styledFor(in, out) {
		return Styled(in, out, os.Environ())
	}
	return Plain(in, out, errOut)
}

// ForPairing returns the styled pairing when in and out are both terminals, and the plain one otherwise.
func ForPairing(in, out *os.File) Pairing {
	if styledFor(in, out) {
		return StyledPairing(in, out, os.Environ())
	}
	return &plain{out: out}
}

// styledFor reports whether in and out are both terminals.
func styledFor(in, out *os.File) bool {
	return term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(out.Fd()))
}
