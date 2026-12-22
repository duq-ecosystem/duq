package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"path/filepath"

	channelregistry "github.com/duq-ecosystem/duq/internal/channel/registry"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/compose"
	"github.com/duq-ecosystem/duq/internal/install/screen"
	secretspg "github.com/duq-ecosystem/duq/internal/secrets/postgres"
)

// installCommand declares the flag --dir of the command install.
func (p program) installCommand(flags *flag.FlagSet) func(context.Context) error {
	dir := flags.String("dir", "", "absolute path of the install directory")
	return func(ctx context.Context) error { return p.install(ctx, *dir) }
}

// install installs Duq into dir, or upgrades the installation there, asking on the terminal of the process.
func (p program) install(ctx context.Context, dir string) error {
	switch {
	case dir == "":
		return errors.New("--dir is required")
	case !filepath.IsAbs(dir):
		return fmt.Errorf("--dir must be an absolute path: %s", dir)
	}
	o, err := p.installation(dir)
	if err != nil {
		return err
	}
	err = interrupted(ctx, install.Run(ctx, o))
	if errors.Is(err, install.ErrDialogueInterrupted) {
		return errInterruptedShown
	}
	return err
}

// host returns the programs of the install directory dir, run with the streams of the process.
func (p program) host(dir string) compose.Host {
	return compose.Host{Dir: dir, Environ: p.environ, In: p.in, Out: p.out, Err: p.err}
}

// installation returns the options of the installer and of a switch in the install directory dir, on the terminal of
// the process, with the stack and the machine of dir.
func (p program) installation(dir string) (install.Options, error) {
	home, err := p.home()
	if err != nil {
		return install.Options{}, err
	}
	display, err := screen.Measure(p.in, p.out, p.environ)
	if err != nil {
		return install.Options{}, err
	}
	return install.Options{
		Dir: dir, Env: p.env, Home: home,
		Screen:       screen.For(display, p.in, p.out, p.err, p.environ),
		Stack:        compose.Stack{Host: p.host(dir), Terminal: display.Terminal},
		Machine:      compose.Machine{Host: p.host(dir)},
		Engines:      registry.Adapters(),
		Channels:     channelregistry.Adapters(p.open.transport),
		StoreKeySize: secretspg.KeySize,
	}, nil
}
