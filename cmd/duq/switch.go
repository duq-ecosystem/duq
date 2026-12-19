package main

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/duq-ecosystem/duq/internal/install"
)

// errSwitchUsage ends duq switch whose arguments are not one engine.
var errSwitchUsage = &codedError{code: 2, err: errors.New("usage: duq switch <engine>")}

// switchEngine switches the installation in the install directory, the directory of the running program, to the engine
// of the one argument.
func (p program) switchEngine(args []string) error {
	if len(args) != 1 {
		return errSwitchUsage
	}
	program, err := p.open.executable()
	if err != nil {
		return err
	}
	program, err = filepath.EvalSymlinks(program)
	if err != nil {
		return err
	}
	home, ok := p.env("HOME")
	if !ok || home == "" {
		return errors.New("$HOME is not defined")
	}
	return untilInterrupted(func(ctx context.Context) error {
		return install.Switch(ctx, install.SwitchOptions{
			Dir:    filepath.Dir(program),
			Engine: args[0],
			Home:   home,
			Out:    p.out,
			Err:    p.err,
		})
	})
}
