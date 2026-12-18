// Command duq-node is the Duq node and its composition root: its configuration, its link to the gateway, readiness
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
	os.Exit(run(os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr))
}

// run runs the program with args, the environment read through lookup, and the standard streams, and returns its exit
// code.
func run(args []string, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	err := command(args, lookup, stdout, stderr)
	if err == nil {
		return 0
	}
	if _, err := fmt.Fprintf(stderr, "duq-node: %v\n", err); err != nil {
		return 1
	}
	return 1
}

func command(args []string, lookup func(string) (string, bool), stdout, stderr io.Writer) error {
	if version.Revision == "" {
		return errors.New("built without a revision")
	}
	if len(args) == 0 {
		return Run(lookup, stdout)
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
	return Install(*envFile, *unitDir, stderr)
}
