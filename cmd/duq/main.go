// Command duq is the Duq core and its composition root: it reads the configuration, builds the adapters and hands
// them to the agent; it also serves the HTTP endpoints, runs the MCP servers published as packages, checks the core's health, signs the engine in, keeps the
// channel's credential and the hash of a node's key, pairs the owner, installs Duq, switches its engine and deploys a
// commit.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	_ "time/tzdata"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/version"
)

func main() {
	os.Exit(run(program{
		revision: version.Revision, environ: os.Environ(), in: os.Stdin, out: os.Stdout, err: os.Stderr,
		open: realOutside(),
	}, os.Args[1:]))
}

// coreConfig holds telemetry settings read from the environment in main.go alone (A-10).
type coreConfig struct {
	TelemetryRetentionDays environment.Positive `env:"DUQ_TELEMETRY_RETENTION_DAYS" envDefault:"14"`
	OTLPEndpoint           string               `env:"OTEL_EXPORTER_OTLP_ENDPOINT"`
}

func parseCoreConfig(env func(string) (string, bool)) (coreConfig, error) {
	var cfg coreConfig
	if err := environment.Parse(env, &cfg); err != nil {
		return coreConfig{}, err
	}
	return cfg, nil
}

// program is one run of the core: its build revision, its environment, its standard streams, and what it opens
// outside its process.
type program struct {
	revision string
	// environ is the environment as KEY=value lines, what a program the command starts runs with.
	environ  []string
	in       *os.File
	out, err *os.File
	open     outside
}

// env returns the variable key of the program's environment.
func (p program) env(key string) (string, bool) { return environment.Lookup(p.environ)(key) }

// installDir returns the install directory: the directory of the running program, its links resolved.
func (p program) installDir() (string, error) {
	program, err := p.open.executable()
	if err != nil {
		return "", err
	}
	program, err = filepath.EvalSymlinks(program)
	return filepath.Dir(program), err
}

// line reads the standard input to its end and returns it without one trailing line break.
func (p program) line() (string, error) {
	input, err := io.ReadAll(p.in)
	return strings.TrimSuffix(string(input), "\n"), err
}

// home returns the home directory, $HOME; an absent or empty one is an error.
func (p program) home() (string, error) {
	home, ok := p.env("HOME")
	if !ok || home == "" {
		return "", errors.New("$HOME is not defined")
	}
	return home, nil
}

// run runs the command of args and returns the exit status; an error is printed to the standard error on one line
// unless it is silent.
func run(p program, args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	err := p.run(ctx, args)
	if err == nil {
		return 0
	}
	coded := &codedError{code: 1, err: err}
	errors.As(err, &coded)
	if !coded.silent {
		programs.TellError(p.err, "duq", err)
	}
	return coded.code
}

// codedError is an error that ends the program with its own exit status, and that is not printed when it is silent.
type codedError struct {
	code   int
	silent bool
	err    error
}

func (e *codedError) Error() string { return e.err.Error() }

func (e *codedError) Unwrap() error { return e.err }

// errStatus is the answer no of a --status, which the exit status programs.StatusNo gives alone: nothing is printed.
var errStatus = &codedError{code: programs.StatusNo, silent: true, err: errors.New("no")}

// exitStatus returns the end of a --status: an error that ends the program with the exit status 2 when err is not
// nil, so that it is told apart from errStatus, which ends it when ok is not set.
func exitStatus(ok bool, err error) error {
	switch {
	case err != nil:
		return &codedError{code: 2, err: err}
	case !ok:
		return errStatus
	}
	return nil
}

// errInterrupted ends a command that SIGINT or SIGTERM stopped with the conventional exit status of an interrupt.
var errInterrupted = &codedError{code: programs.StatusInterrupted, err: errors.New("interrupted")}

// errInterruptedShown ends with the exit status of an interrupt a command whose dialogue in another process was
// stopped with Ctrl-C: that process has printed `duq: interrupted`, so nothing more is printed.
var errInterruptedShown = &codedError{code: programs.StatusInterrupted, silent: true, err: errors.New("interrupted")}

// forOwner returns the command that waits for the owner, run in a context that SIGINT and SIGTERM cancel. A command
// that failed once a signal had arrived was stopped by it, whatever the step it was at returned; one whose question
// on Duq's screen the owner stopped with Ctrl-C, or whose program the owner's Ctrl-C ended, was stopped by the
// owner: all end with errInterrupted.
func forOwner(command func(context.Context, []string) error) func(context.Context, []string) error {
	return func(ctx context.Context, args []string) error {
		err := command(ctx, args)
		if err != nil && ctx.Err() != nil || errors.Is(err, install.ErrInterrupted) || programInterrupted(err) {
			return errInterrupted
		}
		return err
	}
}

// programInterrupted reports whether err holds the end of a program, as *exec.ExitError tells it, that the owner's
// Ctrl-C ended: SIGINT ended it, the signal a terminal sends its foreground programs, which may end one before the
// signal is known here; or it exited with the status of an interrupt, as a runtime's own sign-in does, which reads
// the terminal's bytes itself.
func programInterrupted(err error) bool {
	var program interface{ Sys() any }
	if !errors.As(err, &program) {
		return false
	}
	status, waited := program.Sys().(syscall.WaitStatus)
	return waited && (status.Signal() == syscall.SIGINT || status.ExitStatus() == programs.StatusInterrupted)
}

// commands returns the commands by name, each run with the arguments that follow its name.
func (p program) commands() map[string]func(ctx context.Context, args []string) error {
	return map[string]func(context.Context, []string) error{
		"healthcheck":       flagged(func(*flag.FlagSet) func(context.Context) error { return p.healthcheck }),
		programs.Login:      forOwner(flagged(p.loginCommand)),
		programs.Install:    forOwner(flagged(func(*flag.FlagSet) func(context.Context) error { return p.install })),
		programs.Pair:       forOwner(flagged(p.pairCommand)),
		programs.Credential: forOwner(flagged(p.credentialCommand)),
		programs.Node:       forOwner(flagged(p.nodeCommand)),
		programs.Nest:       p.nest,
		"deploy":            forOwner(p.deploy),
		programs.Switch:     forOwner(p.switchEngine),
		programs.Eval:       forOwner(flagged(p.evalCommand)),
		"engine":            p.engine,
		"packages":          p.packages,
	}
}

// flagged returns the command that declares its flags on a set, parses its arguments as those flags alone, and runs
// the function declare returned.
func flagged(declare func(*flag.FlagSet) func(context.Context) error) func(context.Context, []string) error {
	return func(ctx context.Context, args []string) error {
		flags := flag.NewFlagSet("", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		runCommand := declare(flags)
		if err := flags.Parse(args); err != nil {
			return err
		}
		if flags.NArg() > 0 {
			return fmt.Errorf("unexpected argument: %s", flags.Arg(0))
		}
		return runCommand(ctx)
	}
}

func (p program) run(ctx context.Context, args []string) error {
	if p.revision == "" {
		return errors.New("built without a revision")
	}
	if len(args) == 0 {
		return p.core(ctx)
	}
	command, ok := p.commands()[args[0]]
	if !ok {
		return fmt.Errorf("unknown command: %s", args[0])
	}
	return command(ctx, args[1:])
}
