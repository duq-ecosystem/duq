// Command duq-node is the Duq node and its composition root: its configuration, information responder, switch of the
// engine, readiness notification, and installer.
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

	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/version"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	code := run(ctx, program{
		revision: version.Revision, env: os.LookupEnv, out: os.Stdout, err: os.Stderr,
		switchEngine: func(ctx context.Context, engine string) error { return runSwitch(ctx, os.LookupEnv, engine) },
	}, os.Args[1:])
	stop()
	os.Exit(code)
}

// program is one run of the node: its build revision, its environment, its standard streams, and the options of its
// connection to the core beside the node's own.
type program struct {
	revision string
	env      func(key string) (string, bool)
	out, err io.Writer
	dial     []grpc.DialOption
	// switchEngine switches the engine of the node's installation to engine.
	switchEngine func(ctx context.Context, engine string) error
}

// run runs the command of args until ctx ends and returns the exit status; an error is printed to the standard error.
func run(ctx context.Context, p program, args []string) int {
	if err := p.run(ctx, args); err != nil {
		fmt.Fprintf(p.err, "duq-node: %v\n", err) //nolint:errcheck // the standard error is the last place an error is told
		return 1
	}
	return 0
}

func (p program) run(ctx context.Context, args []string) error {
	if p.revision == "" {
		return errors.New("built without a revision")
	}
	if len(args) == 0 {
		return p.node(ctx)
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
	return Install(ctx, *envFile, *unitDir, p.err)
}
