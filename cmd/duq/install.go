package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"path/filepath"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"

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
	o, _, err := p.installation(dir)
	if err != nil {
		return err
	}
	err = interrupted(ctx, install.Run(ctx, o))
	if errors.Is(err, install.ErrDialogueInterrupted) {
		return errInterruptedShown
	}
	return err
}

// installation returns the options of the installer, a switch and a deployment in the install directory dir, on the
// terminal of the process, and the stack on Docker Compose they run with.
func (p program) installation(dir string) (install.Options, compose.Stack, error) {
	home, err := p.home()
	if err != nil {
		return install.Options{}, compose.Stack{}, err
	}
	terminal := screen.Terminal(p.in, p.out)
	stack := compose.Stack{Dir: dir, Environ: p.environ, Home: home, In: p.in, Out: p.out, Err: p.err, Transport: p.open.transport}
	return install.Options{
		Dir: dir, Out: p.out, Err: p.err, Env: p.env, Home: home, Terminal: terminal,
		Screen:   screen.For(terminal, p.in, p.out, p.err, p.environ),
		Stack:    stack,
		Engines:  registry.Adapters(),
		Channels: channelregistry.Adapters(),
		Check: func(ctx context.Context, c channeladapter.Credential, answer string, value func(context.Context, string) (string, error)) (string, error) {
			reason, refused, err := c.Check(ctx, answer, value, p.open.transport)
			if !refused {
				return "", err
			}
			return reason, err
		},
	}, stack, nil
}
