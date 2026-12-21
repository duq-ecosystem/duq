package install

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// ErrInterrupted is returned by a question of a screen in which the owner pressed Ctrl-C.
var ErrInterrupted = errors.New("interrupted")

// ErrNoAnswer is returned by a question of a plain screen whose input ended before an answer.
var ErrNoAnswer = errors.New("no answer to the question")

// Screen is the terminal of the installer: its dialogue and its steps.
type Screen interface {
	Dialogue
	// Step runs run with the writers its output goes to, and shows that it runs and how it ended.
	Step(ctx context.Context, title string, run func(ctx context.Context, stdout, stderr io.Writer) error) error
}

// Dialogue is what the installer shows and asks.
type Dialogue interface {
	// Header shows what is being installed.
	Header() error
	// Choose asks the question until one of options is chosen, and returns its name.
	Choose(ctx context.Context, question string, options []Option) (string, error)
	// Ask asks the question until check accepts the answer, and returns the answer without the spaces around it.
	Ask(ctx context.Context, question Question, check Check) (string, error)
	// Line shows text as a line of its own.
	Line(text string) error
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

// Stack is the installation's stack on Docker Compose and the programs that set it up. A command runs in the install
// directory with the environment the stack was given; a failure names its command line.
type Stack interface {
	// Compose runs docker compose with args, the installer's input on its standard input and its output on stdout and
	// stderr.
	Compose(ctx context.Context, args []string, stdout, stderr io.Writer) error
	// InCore runs duq with args in a new container of the core, stdin on its standard input.
	InCore(ctx context.Context, stdin string, args ...string) error
	// Shell runs the shell command, the vendor's installer of a runtime, in the installing user's home directory.
	Shell(ctx context.Context, command string, stdout, stderr io.Writer) error
	// Program runs the program at path with args and the variables extra besides the stack's environment.
	Program(ctx context.Context, extra []string, stdout, stderr io.Writer, path string, args ...string) error
}

// Release is what a deployment needs: the image of a commit, its program, and the version the running programs report.
type Release interface {
	// Program runs the program at path with args and the variables extra besides the stack's environment.
	Program(ctx context.Context, extra []string, stdout, stderr io.Writer, path string, args ...string) error
	// Pull pulls image.
	Pull(ctx context.Context, image string) error
	// CopyProgram replaces the file at path with the program duq of image.
	CopyProgram(ctx context.Context, image, path string) error
	// Version returns the version of the JSON object that GET url answers with 200.
	Version(ctx context.Context, url string) (string, error)
}

// ExitError is the error of a command that ended with the status it holds, other than 0.
type ExitError int

func (e ExitError) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
