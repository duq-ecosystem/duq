// Command duq-node is the Duq node's composition root: its configuration, its connection to the core, and the wiring
// of the node's application to its side of the machine, internal/node/host.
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

	"github.com/duq-ecosystem/duq/internal/node/host"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/version"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	code := run(ctx, program{revision: version.Revision, env: os.LookupEnv, out: os.Stdout, err: os.Stderr}, os.Args[1:])
	stop()
	os.Exit(code)
}

// program is one run of the node: its build revision, its environment, and its standard streams.
type program struct {
	revision string
	env      func(key string) (string, bool)
	out, err io.Writer
}

// run runs the command of args until ctx ends and returns the exit status; an error is printed to the standard error
// on one line.
func run(ctx context.Context, p program, args []string) int {
	if err := p.run(ctx, args); err != nil {
		fmt.Fprint(p.err, programs.ErrorLine("duq-node", err)) //nolint:errcheck // the standard error is the last place an error is told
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
	if args[0] != programs.Install {
		return fmt.Errorf("unknown command: %s", args[0])
	}
	flags := flag.NewFlagSet(programs.Install, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	envFile := flags.String(programs.EnvFileFlag, "", "absolute path of the environment file the service reads")
	unitDir := flags.String("unit-dir", "/etc/systemd/system", "directory the unit file is written to")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	return host.InstallUnit(ctx, *envFile, *unitDir, p.err)
}
