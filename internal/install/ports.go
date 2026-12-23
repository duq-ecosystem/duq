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

// Screen is what the installer shows, asks and runs its steps on.
type Screen interface {
	// Header shows what is being installed.
	Header() error
	// Choose asks the question until one of options is chosen, and returns its name.
	Choose(ctx context.Context, question string, options []Option) (string, error)
	// Ask asks the question until check accepts the answer, and returns the answer without the spaces around it. A
	// problem of check is shown under the question, which stays for the next answer.
	Ask(ctx context.Context, question Question, check Check) (string, error)
	// Step runs run with the writers its output goes to, and shows that it runs and how it ended.
	Step(ctx context.Context, title string, run func(ctx context.Context, stdout, stderr io.Writer) error) error
	// Done shows that the installation is over: the title, and a note that is not empty where there is room for it.
	Done(title, note string) error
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
	// Accepted is the line a terminal shows after a check mark once the answer is accepted.
	Accepted string
}

// Check checks an answer. A problem is shown under the question, which stays; an error ends the question.
type Check func(ctx context.Context, answer string) (problem string, err error)

// Stack is the installation's stack on Docker Compose. A command runs in the install directory with the environment
// the stack was given and, but for a dialogue, reads nothing of the installer's input; a failure names its command
// line.
type Stack interface {
	// Compose runs docker compose with envFile (when non-empty) and args, its output on stdout and stderr.
	Compose(ctx context.Context, envFile string, args []string, stdout, stderr io.Writer) error
	// InCore runs duq with args in a new container of the core, stdin on its standard input, returning its trimmed stdout.
	InCore(ctx context.Context, stdin string, args ...string) (string, error)
	// Status runs duq <command> --<flag> in a new container of the service, with its output on stdout and stderr, and
	// returns true for the exit status 0 and false for programs.StatusNo; any other end is an error that names the
	// command. The flag is programs.StatusFlag, which asks a fact Duq keeps, or programs.AcceptedFlag, which asks a
	// system outside Duq.
	Status(ctx context.Context, service, command, flag string, stdout, stderr io.Writer) (bool, error)
	// Dialogue runs duq <command> in a new container of the service on the installer's input and output, a terminal
	// when terminal; the exit status programs.StatusInterrupted, of a command the owner stopped with Ctrl-C, is
	// ErrDialogueInterrupted.
	Dialogue(ctx context.Context, terminal bool, service, command string) error
}

// Machine is the host's programs, Docker's images and the installed core.
type Machine interface {
	// Run starts program with args in the install directory, with the machine's variables and the variables env and
	// with an empty standard input; a failure names the command line.
	Run(ctx context.Context, env []string, stdout, stderr io.Writer, program string, args ...string) error
	// Pull pulls image.
	Pull(ctx context.Context, image string) error
	// CopyProgram puts the program name of ProgramDir in image at path, renamed over it, and leaves no container; the
	// standard error of its commands goes to stderr.
	CopyProgram(ctx context.Context, stderr io.Writer, image, name, path string) error
	// Version returns the version that GET of path at the port on 127.0.0.1 answers with the status 200, and an
	// error that names path otherwise.
	Version(ctx context.Context, port, path string) (version string, err error)
}
