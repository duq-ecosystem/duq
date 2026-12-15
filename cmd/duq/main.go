// Command duq is the Duq core and its composition root: it reads the configuration, builds the adapters and hands
// them to the agent; it also serves the HTTP endpoints, checks the core's health and signs the engine in.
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
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "duq: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if version.Revision == "" {
		return errors.New("built without a revision")
	}
	if len(args) == 0 {
		return Run(os.Stdout)
	}
	commands := map[string]func() error{"healthcheck": Healthcheck, "login": Login}
	command, ok := commands[args[0]]
	if !ok {
		return fmt.Errorf("unknown command: %s", args[0])
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	return command()
}
