package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// Login runs the sign-in of the configured engine's runtime on the terminal of the process, with what the core's
// engine later runs with.
func Login() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	var cfg RuntimeConfig
	if err := parse(&cfg); err != nil {
		return err
	}
	adapter, engineCfg, err := cfg.adapter("", slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err != nil {
		return err
	}
	err = adapter.Login(ctx, engineCfg, engine.Stdio{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return fmt.Errorf("DUQ_ENGINE_COMMAND: %w", err)
	}
	return err
}
