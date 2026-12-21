package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"path/filepath"

	"github.com/duq-ecosystem/duq/internal/install"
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
	home, err := p.home()
	if err != nil {
		return err
	}
	err = interrupted(ctx, install.Run(ctx, install.Options{
		Dir:       dir,
		In:        p.in,
		Out:       p.out,
		Err:       p.err,
		Env:       p.env,
		Environ:   p.environ,
		Transport: p.open.transport,
		Home:      home,
		Screen:    screen.For(p.in, p.out, p.err, p.environ),
	}))
	switch {
	case errors.Is(err, screen.ErrInterrupted):
		return errInterrupted
	case errors.Is(err, install.ErrDialogueInterrupted):
		return errInterruptedShown
	}
	return err
}
