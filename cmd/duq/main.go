// Command duq is the Duq core.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/duq-ecosystem/duq/internal/core"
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
		return core.Run(os.Stdout)
	}
	if args[0] != "healthcheck" {
		return fmt.Errorf("unknown command: %s", args[0])
	}
	flags := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	return core.Healthcheck()
}
