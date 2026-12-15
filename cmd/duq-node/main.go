// Command duq-node is the Duq node and its composition root: its configuration, information responder, readiness
// notification, and installer.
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
		fmt.Fprintf(os.Stderr, "duq-node: %v\n", err)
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
	if args[0] != "install" {
		return fmt.Errorf("unknown command: %s", args[0])
	}
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	envFile := flags.String("env-file", "", "absolute path of the environment file the service reads")
	unitDir := flags.String("unit-dir", "/etc/systemd/system", "directory the unit file is written to")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	return Install(*envFile, *unitDir, os.Stderr)
}
