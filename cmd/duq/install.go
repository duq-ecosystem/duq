package main

import (
	"context"
	"errors"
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
	err = install.Run(ctx, o)
	if errors.Is(err, install.ErrDialogueInterrupted) {
		return errInterruptedShown
	}
	return err
}

// host returns the programs of the install directory dir, run with the standard output and error of the process and
// with the machine's variables: the lines of the environment whose name starts with neither DUQ_ nor COMPOSE_, for
// Docker Compose reads every variable of the stack from .env alone.
func (p program) host(dir string) compose.Host {
	machine := slices.DeleteFunc(slices.Clone(p.environ), func(line string) bool {
		return strings.HasPrefix(line, "DUQ_") || strings.HasPrefix(line, "COMPOSE_")
	})
	return compose.Host{Dir: dir, Environ: machine, Out: p.out, Err: p.err}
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
		Dir: dir, Env: p.env, Home: home, Terminal: display.Terminal,
		Screen:       screen.For(display, p.in, p.out, p.err, p.environ),
		Stack:        p.open.stack(compose.Stack{Host: p.host(dir), In: p.in, Terminal: display.Terminal}),
		Machine:      p.open.machine(compose.Machine{Host: p.host(dir)}),
		Engines:      registry.Adapters(),
		Channels:     channelregistry.Adapters(p.open.transport),
		StoreKeySize: secretspg.KeySize,
	}, nil
}
