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
	code := run(ctx, program{revision: version.Revision, env: os.LookupEnv, out: os.Stdout, err: os.Stderr, open: outside{dial: dialCore, executable: os.Executable}}, os.Args[1:])
	stop()
	os.Exit(code)
}

// program is one run of the node: its build revision, its environment, its standard streams, and what it takes of
// the machine.
type program struct {
	revision string
	env      func(key string) (string, bool)
	out, err io.Writer
	open     outside
}

// run runs the command of args until ctx ends and returns the exit status; an error is printed to the standard error on one
// line.
func run(ctx context.Context, p program, args []string) int {
	if err := p.run(ctx, args); err != nil {
		programs.TellError(p.err, "duq-node", err)
		return 1
	}
	return 0
}

func (p program) run(ctx context.Context, args []string) error {
	if p.revision == "" {
		return errors.New("built without a revision")
	}
	// The path of the program is read once: the node switches the installation beside it, and the unit runs it.
	executable, err := p.open.executable()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return p.node(ctx, executable)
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
	return host.InstallUnit(ctx, *envFile, *unitDir, executable, p.err)
}
