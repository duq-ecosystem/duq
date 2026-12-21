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

// ErrInterrupted is returned by a question of a screen in which the owner pressed Ctrl-C.
var ErrInterrupted = errors.New("interrupted")

// ErrNoAnswer is returned by a question of a plain screen whose input ended before an answer.
var ErrNoAnswer = errors.New("no answer to the question")

// Screen is the terminal of the installer: its dialogue and its steps.
type Screen interface {
	dialogue
	// Step runs run with the writers its output goes to, and shows that it runs and how it ended.
	Step(ctx context.Context, title string, run func(ctx context.Context, stdout, stderr io.Writer) error) error
}

// dialogue is what the installer shows and asks.
type dialogue interface {
	// Header shows what is being installed.
	Header() error
	// Choose asks the question until one of options is chosen, and returns its name.
	Choose(ctx context.Context, question string, options []Option) (string, error)
	// Ask asks the question until check accepts the answer, and returns the answer without the spaces around it.
	Ask(ctx context.Context, question Question, check Check) (string, error)
	// Done shows that the installation is over: the title, and a note that is not empty where there is room for it.
	Done(title, note string) error
}

// Pairing is the terminal of the command that pairs the owner.
type Pairing interface {
	// Link shows the link the owner opens, after what the owner does with it.
	Link(ctx context.Context, prompt, link string) error
	// Wait runs run while it shows what is waited for, then shows the line run returned.
	Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error
}

// SignIn is Duq's screen of an engine's sign-in: each value Duq asks for and the check of its outcome. A runtime's own
// sign-in draws its own screen.
type SignIn interface {
	// Ask asks the question until the answer is not empty, and returns it without the spaces around it.
	Ask(ctx context.Context, question string) (string, error)
	// Refused shows the text of an attempt the runtime or the provider refused, above the next attempt.
	Refused(ctx context.Context, text string) error
	// Check runs run, which works on the owner's last answer, while it shows that the answer is being checked, then
	// shows the outcome; it returns run's error.
	Check(ctx context.Context, run func(ctx context.Context) error) error
}

// The texts of the check of a sign-in's answer: the same for every engine.
const (
	checking = "Checking the answer"
	signedIn = "Signed in"
)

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

// notEmpty refuses an empty answer: a sign-in has nothing to do with one.
func notEmpty(_ context.Context, answer string) (string, error) {
	if answer == "" {
		return "The answer is empty.", nil
	}
	return "", nil
}

// For returns the styled screen, which runs with the environment environ, when in and out are both terminals, and the
// plain one otherwise; errOut receives the standard error of the plain screen's steps.
func For(in, out, errOut *os.File, environ []string) Screen {
	if styledFor(in, out) {
		return newStyled(in, out, environ)
	}
	return Plain(in, out, errOut)
}

// ForPairing returns the styled pairing, which runs with the environment environ, when in and out are both
// terminals, and the plain one otherwise.
func ForPairing(in, out *os.File, environ []string) Pairing {
	if styledFor(in, out) {
		return newStyled(in, out, environ)
	}
	return &plain{out: out}
}

// ForSignIn returns the styled sign-in, which runs with the environment environ, when in and out are both terminals,
// and the plain one otherwise.
func ForSignIn(in, out *os.File, environ []string) SignIn {
	if styledFor(in, out) {
		return styledSignIn{newStyled(in, out, environ)}
	}
	return plainSignIn{newPlain(in, out, nil)}
}

// styledFor reports whether in and out are both terminals.
func styledFor(in, out *os.File) bool {
	return term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(out.Fd()))
}
