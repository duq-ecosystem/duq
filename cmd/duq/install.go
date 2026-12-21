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

// stack returns the stack on Docker Compose of the install directory dir, run with the streams of the process.
func (p program) stack(dir string) (compose.Stack, error) {
	home, err := p.home()
	if err != nil {
		return compose.Stack{}, err
	}
	return compose.Stack{Dir: dir, Environ: p.environ, Home: home, In: p.in, Out: p.out, Err: p.err, Transport: p.open.transport}, nil
}

// installation returns the options of the installer and of a switch in the install directory dir, on the terminal of
// the process, with the stack of dir.
func (p program) installation(dir string) (install.Options, error) {
	stack, err := p.stack(dir)
	if err != nil {
		return install.Options{}, err
	}
	terminal := screen.Terminal(p.in, p.out)
	return install.Options{
		Dir: dir, Out: p.out, Err: p.err, Env: p.env, Home: stack.Home, Terminal: terminal,
		Screen:   screen.For(terminal, p.in, p.out, p.err, p.environ),
		Stack:    stack,
		Engines:  registry.Adapters(),
		Channels: channelregistry.Adapters(),
		Check:    p.check,
	}, nil
}
