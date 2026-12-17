// Command duq is the Duq core and its composition root: it reads the configuration, builds the adapters and hands
// them to the agent; it also serves the HTTP endpoints, checks the core's health, signs the engine in, pairs the owner,
// installs Duq and deploys a commit.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/duq-ecosystem/duq/internal/version"
)

func main() {
	err := run(os.Args[1:])
	if err != nil && !errors.Is(err, errStatus) && !errors.Is(err, errInterruptedShown) {
		fmt.Fprintf(os.Stderr, "duq: %v\n", err)
	}
	var coded *codedError
	switch {
	case errors.As(err, &coded):
		os.Exit(coded.code)
	case err != nil:
		os.Exit(1)
	}
}

// errStatus is an answer that the exit status 1 gives alone: nothing is printed.
var errStatus = errors.New("exit status 1")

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

// untilInterrupted runs a command that waits for the owner with a context that SIGINT and SIGTERM cancel. A command
// that fails once a signal has arrived was stopped by it, whatever the step it was at returned: it ends with
// errInterrupted.
func untilInterrupted(command func(context.Context) error) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	err := command(ctx)
	if err != nil && ctx.Err() != nil {
		return errInterrupted
	}
	return err
}

// commands returns the commands by name. Each declares its flags on the given set and returns the function that runs
// it once the flags are parsed.
func commands() map[string]func(*flag.FlagSet) func() error {
	return map[string]func(*flag.FlagSet) func() error{
		"healthcheck": func(*flag.FlagSet) func() error { return Healthcheck },
		"login":       loginCommand,
		"install":     installCommand,
		"pair":        pairCommand,
	}
}

func run(args []string) error {
	if version.Revision == "" {
		return errors.New("built without a revision")
	}
	if len(args) == 0 {
		return Run(os.Stdout)
	}
	if args[0] == "deploy" {
		return Deploy(args[1:])
	}
	command, ok := commands()[args[0]]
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
	return runCommand()
}
