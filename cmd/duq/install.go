package main

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	channelregistry "github.com/duq-ecosystem/duq/internal/channel/registry"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/compose"
	"github.com/duq-ecosystem/duq/internal/install/screen"
	secretspg "github.com/duq-ecosystem/duq/internal/secrets/postgres"
)

// install installs Duq into the install directory, the directory of the running program, or upgrades the installation
// there, asking on the terminal of the process.
func (p program) install(ctx context.Context) error {
	dir, err := p.installDir()
	if err != nil {
		return err
	}
	o, err := p.installation(dir)
	if err != nil {
		return err
	}
	if err := install.Run(ctx, o); !errors.Is(err, install.ErrDialogueInterrupted) {
		return err
	}
	return errInterruptedShown
}

// host returns the programs of the install directory dir, run with the machine's variables, the standard input in
// and the standard output and error of the process.
func (p program) host(dir string, in io.Reader) compose.Host {
	return compose.Host{Dir: dir, Environ: machineEnvironment(p.environ), In: in, Out: p.out, Err: p.err}
}

// machineEnvironment returns the lines of environ whose name starts with neither DUQ_ nor COMPOSE_: Docker Compose
// reads every variable of the stack from .env alone.
func machineEnvironment(environ []string) []string {
	return slices.DeleteFunc(slices.Clone(environ), func(line string) bool {
		return strings.HasPrefix(line, "DUQ_") || strings.HasPrefix(line, "COMPOSE_")
	})
}

// installation returns the options of the installer in the install directory dir, on the terminal of
// the process, with the stack and the machine of dir.
func (p program) installation(dir string) (install.Options, error) {
	home, err := p.home()
	if err != nil {
		return install.Options{}, err
	}
	display := screen.Measure(p.in, p.out, p.environ)
	return install.Options{
		Dir: dir, Env: p.env, Home: home,
		Screen:       screen.For(display, p.in, p.out, p.err, p.environ),
		Stack:        compose.Stack{Host: p.host(dir, p.in), Terminal: display.Terminal},
		Machine:      compose.Machine{Host: p.host(dir, p.in)},
		Engines:      registry.Adapters(),
		Channels:     channelregistry.Adapters(p.open.transport),
		StoreKeySize: secretspg.KeySize,
	}, nil
}
