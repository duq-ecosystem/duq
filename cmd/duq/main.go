// Command duq is the Duq core and its composition root: it reads the configuration, builds the adapters and hands
// them to the agent; it also serves the HTTP endpoints, checks the core's health, signs the engine in, keeps the
// channel's credential and the hash of a node's key, pairs the owner, installs Duq, switches its engine and deploys a
// commit.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/duq-ecosystem/duq/internal/install/screen"
	"github.com/duq-ecosystem/duq/internal/version"
)

func main() {
	os.Exit(run(program{
		revision: version.Revision, env: os.LookupEnv, environ: os.Environ(), in: os.Stdin, out: os.Stdout, err: os.Stderr,
		open: realOutside(),
	}, os.Args[1:]))
}

// program is one run of the core: its build revision, its environment, its standard streams, and what it opens
// outside its process.
type program struct {
	revision string
	env      func(key string) (string, bool)
	// environ is the same environment as KEY=value lines: what a program the command starts runs with.
	environ  []string
	in       *os.File
	out, err *os.File
	open     outside
}

// installDir returns the install directory: the directory of the running program, its links resolved.
func (p program) installDir() (string, error) {
	program, err := p.open.executable()
	if err != nil {
		return "", err
	}
	program, err = filepath.EvalSymlinks(program)
	return filepath.Dir(program), err
}

// line reads the standard input to its end and returns it without one trailing line break.
func (p program) line() (string, error) {
	input, err := io.ReadAll(p.in)
	return strings.TrimSuffix(string(input), "\n"), err
}

// home returns the home directory, $HOME; an absent or empty one is an error.
func (p program) home() (string, error) {
	home, ok := p.env("HOME")
	if !ok || home == "" {
		return "", errors.New("$HOME is not defined")
	}
	return home, nil
}

// run runs the command of args and returns the exit status; an error is printed to the standard error.
func run(p program, args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	err := p.run(ctx, args)
	if err != nil && !errors.Is(err, errStatus) && !errors.Is(err, errInterruptedShown) {
		// An error may span several lines, as the database driver's does; one line is printed.
		fmt.Fprintf(p.err, "duq: %s\n", strings.Join(strings.Fields(err.Error()), " ")) //nolint:errcheck // the standard error is the last place an error is told
	}
	var coded *codedError
	switch {
	case errors.As(err, &coded):
		return coded.code
	case err != nil:
		return 1
	}
	return 0
}

// errStatus is an answer that the exit status 1 gives alone: nothing is printed.
var errStatus = errors.New("exit status 1")

// exitStatus returns the end of a --status: an error that ends the program with the exit status 2 when err is not
// nil, so that it is told apart from errStatus, which ends it when ok is not set.
func exitStatus(ok bool, err error) error {
	switch {
	case err != nil:
		return &codedError{code: 2, err: err}
	case !ok:
		return errStatus
	}
	return nil
}

// codedError is an error that ends the program with its own exit status.
type codedError struct {
	code int
	err  error
}

func (e *codedError) Error() string { return e.err.Error() }

func (e *codedError) Unwrap() error { return e.err }

// errInterrupted ends a command that SIGINT or SIGTERM stopped with the conventional exit status of an interrupt.
var errInterrupted = &codedError{code: 130, err: errors.New("interrupted")}

// errInterruptedShown ends with the exit status of an interrupt a command whose dialogue in another process was
// stopped with Ctrl-C: that process has printed `duq: interrupted`, so nothing more is printed.
var errInterruptedShown = &codedError{code: 130, err: errors.New("interrupted")}

// interrupted returns the end of a command that waits for the owner, given the error it returned in ctx, which SIGINT
// and SIGTERM cancel. A command that failed once a signal had arrived was stopped by it, whatever the step it was at
// returned, and one whose question on Duq's screen the owner stopped with Ctrl-C was stopped by the owner: both end
// with errInterrupted.
func interrupted(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil || errors.Is(err, screen.ErrInterrupted) {
		return errInterrupted
	}
	return err
}

// commands returns the commands by name. Each declares its flags on the given set and returns the function that runs
// it once the flags are parsed, in the context of the run.
func (p program) commands() map[string]func(*flag.FlagSet) func(context.Context) error {
	return map[string]func(*flag.FlagSet) func(context.Context) error{
		"healthcheck": func(*flag.FlagSet) func(context.Context) error { return p.healthcheck },
		"login":       p.loginCommand,
		"install":     p.installCommand,
		"pair":        p.pairCommand,
		"credential":  p.credentialCommand,
		"node":        p.nodeCommand,
	}
}

func (p program) run(ctx context.Context, args []string) error {
	if p.revision == "" {
		return errors.New("built without a revision")
	}
	if len(args) == 0 {
		return p.core(ctx)
	}
	if args[0] == "deploy" {
		return p.deploy(ctx, args[1:])
	}
	if args[0] == "switch" {
		return p.switchEngine(ctx, args[1:])
	}
	if args[0] == "engine" {
		return p.engine(ctx, args[1:])
	}
	command, ok := p.commands()[args[0]]
	if !ok {
		return fmt.Errorf("unknown command: %s", args[0])
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	runCommand := command(flags)
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	return runCommand(ctx)
}
