package install

import (
	"context"
	"errors"
	"io"
)

// ErrInterrupted is returned by a question of a screen in which the owner pressed Ctrl-C.
var ErrInterrupted = errors.New("interrupted")

// ErrNoAnswer is returned by a question of a plain screen whose input ended before an answer.
var ErrNoAnswer = errors.New("no answer to the question")

// Screen is the terminal of the installer: its dialogue and its steps.
type Screen interface {
	Dialogue
	Steps
}

// Dialogue is what the installer shows and asks.
type Dialogue interface {
	// Header shows what is being installed.
	Header() error
	// Choose asks the question until one of options is chosen, and returns its name.
	Choose(ctx context.Context, question string, options []Option) (string, error)
	// Ask asks the question until check accepts the answer, and returns the answer without the spaces around it.
	Ask(ctx context.Context, question Question, check Check) (string, error)
	// Tell shows line as a line of its own.
	Tell(line string) error
	// Done shows that the installation is over: the title, and a note that is not empty where there is room for it.
	Done(title, note string) error
}

// Steps is what the installer runs on its terminal.
type Steps interface {
	// Step runs run with the writers its output goes to, and shows that it runs and how it ended.
	Step(ctx context.Context, title string, run func(ctx context.Context, stdout, stderr io.Writer) error) error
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

// Stack is the installation's stack on Docker Compose. A command runs in the install directory with the environment
// the stack was given; a failure names its command line.
type Stack interface {
	// Compose runs docker compose with args, the installer's input on its standard input and its output on stdout and
	// stderr.
	Compose(ctx context.Context, args []string, stdout, stderr io.Writer) error
	// InCore runs duq with args in a new container of the core, stdin on its standard input.
	InCore(ctx context.Context, stdin string, args ...string) error
	// Status runs duq <command> --status in a new container of the service, with its output on stdout and stderr, and
	// returns true for the exit status 0 and false for 1; any other end is an error that names the command.
	Status(ctx context.Context, service, command string, stdout, stderr io.Writer) (bool, error)
	// Dialogue runs duq <command> in a new container of the service on the installer's terminal; the exit status 130,
	// of a command the owner stopped with Ctrl-C, is ErrDialogueInterrupted.
	Dialogue(ctx context.Context, service, command string) error
}

// Machine is the host's programs and Docker's images.
type Machine interface {
	// Run starts program with args in the install directory, with the installer's environment and the variables env;
	// a failure names the command line.
	Run(ctx context.Context, env []string, stdout, stderr io.Writer, program string, args ...string) error
	// Pull pulls image.
	Pull(ctx context.Context, image string) error
	// CopyProgram puts /usr/local/bin/duq of image at path and leaves no container.
	CopyProgram(ctx context.Context, image, path string) error
}

// Core is the installed core.
type Core interface {
	// Version returns the version that GET of path at the port on 127.0.0.1 answers with the status 200, and an
	// error that names path otherwise.
	Version(ctx context.Context, port, path string) (string, error)
}
