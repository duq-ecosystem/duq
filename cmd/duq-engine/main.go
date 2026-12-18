// Command duq-engine is the service engine and its composition root: it runs the engine adapter of a vendor's runtime
// and serves the engine port over gRPC to the gateway; it also checks its own health and signs its runtime in.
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
	os.Exit(run(os.Args[1:], os.LookupEnv, os.Stdin, os.Stdout, os.Stderr))
}

// lookup returns the value of an environment variable and whether it is set.
type lookup func(key string) (string, bool)

// streams are the standard streams of the program.
type streams struct {
	in, out *os.File
	err     io.Writer
}

// run runs the command of args in the environment env with the standard streams in, out and errOut, and returns the
// exit code. A failure is one line `duq-engine: <error>` on errOut.
func run(args []string, env lookup, in, out *os.File, errOut io.Writer) int {
	err := command(args, env, streams{in: in, out: out, err: errOut})
	if err != nil && !errors.Is(err, errStatus) {
		if _, printErr := fmt.Fprintf(errOut, "duq-engine: %v\n", err); printErr != nil {
			err = errors.Join(err, printErr)
		}
	}
	var coded *codedError
	switch {
	case errors.As(err, &coded):
		return coded.code
	case err != nil:
		return 1
	default:
		return 0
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

// untilSignalled runs command with a context that SIGINT and SIGTERM cancel.
func untilSignalled(command func(context.Context) error) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	return command(ctx)
}

// command runs the command of args.
func command(args []string, env lookup, s streams) error {
	if version.Revision == "" {
		return errors.New("built without a revision")
	}
	if len(args) == 0 {
		return untilSignalled(func(ctx context.Context) error { return serve(ctx, env, s.out) })
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var runCommand func() error
	switch args[0] {
	case "healthcheck":
		runCommand = func() error { return untilSignalled(func(ctx context.Context) error { return healthcheck(ctx, env) }) }
	case "login":
		status := flags.Bool("status", false, "exit with 0 when the runtime is signed in, with 1 when it is not, and with 2 on an error")
		runCommand = func() error {
			if *status {
				return loginStatus(env, s)
			}
			return login(env, s)
		}
	default:
		return fmt.Errorf("unknown command: %s", args[0])
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
	}
	return runCommand()
}
