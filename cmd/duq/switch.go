package main

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/internal/install"
)

// errSwitchUsage ends duq switch whose arguments are not one engine.
var errSwitchUsage = &codedError{code: 2, err: errors.New("usage: duq switch <engine>")}

// switchEngine switches the installation in the install directory, the directory of the running program, to the engine
// of the one argument.
func (p program) switchEngine(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errSwitchUsage
	}
	dir, err := p.installDir()
	if err != nil {
		return err
	}
	o, _, err := p.installation(dir)
	if err != nil {
		return err
	}
	return interrupted(ctx, install.Switch(ctx, install.SwitchOptions{
		Dir: o.Dir, Out: o.Out, Err: o.Err, Home: o.Home, Stack: o.Stack, Engines: o.Engines, Channels: o.Channels,
	}, args[0]))
}
