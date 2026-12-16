// Command duq is the Duq core and its composition root: it reads the configuration, builds the adapters and hands
// them to the agent; it also serves the HTTP endpoints, checks the core's health, signs the engine in and installs
// Duq.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/duq-ecosystem/duq/internal/version"
)

func main() {
	err := run(os.Args[1:])
	if err != nil && !errors.Is(err, errStatus) {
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

// commands returns the commands by name. Each declares its flags on the given set and returns the function that runs
// it once the flags are parsed.
func commands() map[string]func(*flag.FlagSet) func() error {
	return map[string]func(*flag.FlagSet) func() error{
		"healthcheck": func(*flag.FlagSet) func() error { return Healthcheck },
		"login":       loginCommand,
		"install":     installCommand,
	}
}

func run(args []string) error {
	if version.Revision == "" {
		return errors.New("built without a revision")
	}
	if len(args) == 0 {
		return Run(os.Stdout)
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
