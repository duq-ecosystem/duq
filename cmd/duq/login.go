package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/duq-ecosystem/duq/internal/engine"
)

// loginCommand declares the flag --status of the command login.
func loginCommand(flags *flag.FlagSet) func() error {
	status := flags.Bool("status", false, "exit with 0 when the runtime is signed in and with 1 when it is not")
	return func() error {
		if *status {
			return LoginStatus()
		}
		return Login()
	}
}

// Login runs the sign-in of the configured engine's runtime on the terminal of the process, with what the core's
// engine later runs with.
func Login() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	adapter, engineCfg, err := runtimeAdapter()
	if err != nil {
		return err
	}
	err = adapter.Login(ctx, engineCfg, engine.Stdio{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
	return runtimeError(adapter, err)
}

// LoginStatus asks the configured engine whether its runtime is signed in, and returns errStatus when it is not.
func LoginStatus() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	adapter, engineCfg, err := runtimeAdapter()
	if err != nil {
		return err
	}
	signedIn, err := adapter.SignedIn(ctx, engineCfg)
	switch {
	case err != nil:
		return runtimeError(adapter, err)
	case !signedIn:
		return errStatus
	default:
		return nil
	}
}

// runtimeAdapter returns the adapter of the configured engine and the configuration of its runtime.
func runtimeAdapter() (engine.Adapter, engine.Config, error) {
	var cfg RuntimeConfig
	if err := parse(&cfg); err != nil {
		return engine.Adapter{}, engine.Config{}, err
	}
	return cfg.adapter("", slog.New(slog.NewJSONHandler(os.Stderr, nil)))
}

// runtimeError names the runtime's executable in an error of an adapter that has one, unless the runtime itself
// reported it by its exit status.
func runtimeError(adapter engine.Adapter, err error) error {
	var exitErr *exec.ExitError
	if err == nil || adapter.Setup.Executable == "" || errors.As(err, &exitErr) {
		return err
	}
	return fmt.Errorf("DUQ_ENGINE_COMMAND: %w", err)
}
