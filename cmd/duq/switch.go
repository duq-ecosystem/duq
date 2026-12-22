package main

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/compose"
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
	home, err := p.home()
	if err != nil {
		return err
	}
	return interrupted(ctx, install.Switch(ctx, install.SwitchOptions{
		Dir: dir, Out: p.out, Err: p.err, Home: home, Stack: compose.Stack{Host: p.host(dir)},
		Engines: registry.Adapters(),
	}, args[0]))
}
