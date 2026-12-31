// Command duq-node is the Duq node's composition root: its configuration, its connection to the core, and the wiring
// of the node's application to its side of the machine, internal/node/host.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/duq-ecosystem/duq/internal/node/host"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/version"
	"github.com/duq-ecosystem/duq/pkg/node/local"
)

func main() {
	host.AttachParentConsole()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	open := defaultOutside()
	open.executable = os.Executable
	code := run(ctx, program{
		revision: version.Revision,
		env:      os.LookupEnv,
		in:       os.Stdin,
		out:      os.Stdout,
		err:      os.Stderr,
		open:     open,
	}, os.Args[1:])
	stop()
	os.Exit(code)
}

// program is one run of the node: its build revision, its environment, its standard streams, and what it takes of
// the machine.
type program struct {
	revision string
	env      func(key string) (string, bool)
	in       io.Reader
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
	if strings.HasPrefix(args[0], "-") {
		return p.runFlags(ctx, executable, args)
	}
	switch args[0] {
	case programs.Install:
		return p.runInstall(ctx, executable, args[1:])
	case programs.Upgrade:
		return p.runUpgrade(ctx, executable, args[1:])
	case programs.Uninstall:
		return p.runUninstall(ctx, args[1:])
	case local.BrowserBridgeCommand:
		return p.runBrowserBridge(ctx)
	default:
		return fmt.Errorf("unknown command: %s", args[0])
	}
}
