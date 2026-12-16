package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/duq-ecosystem/duq/internal/install"
)

// installCommand declares the flag --dir of the command install.
func installCommand(flags *flag.FlagSet) func() error {
	dir := flags.String("dir", "", "absolute path of the install directory")
	return func() error { return Install(*dir) }
}

// Install installs Duq into dir, or upgrades the installation there, asking on the terminal of the process.
func Install(dir string) error {
	switch {
	case dir == "":
		return errors.New("--dir is required")
	case !filepath.IsAbs(dir):
		return fmt.Errorf("--dir must be an absolute path: %s", dir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return untilInterrupted(func(ctx context.Context) error {
		return install.Run(ctx, install.Options{
			Dir:  dir,
			In:   os.Stdin,
			Out:  os.Stdout,
			Err:  os.Stderr,
			Env:  os.LookupEnv,
			Home: home,
		})
	})
}
