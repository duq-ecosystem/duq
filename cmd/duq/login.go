package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os/exec"

	credentialsstore "github.com/duq-ecosystem/duq/internal/credentials/store"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/install/screen"
	"github.com/duq-ecosystem/duq/internal/provision"
)

// loginCommand declares the flag --status of the command login.
func (p program) loginCommand(flags *flag.FlagSet) func(context.Context) error {
	status := flags.Bool("status", false, "exit with 0 when the runtime is signed in, with 1 when it is not, and with 2 on an error")
	return func(ctx context.Context) error {
		if *status {
			return interrupted(ctx, exitStatus(p.signedIn(ctx)))
		}
		return p.login(ctx)
	}
}

// login runs attempts of the sign-in of the configured engine's runtime, with what the core's engine later runs with,
// on the terminal of the process, until one is not refused: a runtime's own sign-in on its own screen there, and Duq's
// questions and checks on Duq's screen of a sign-in. Ctrl-C in a question of the sign-in ends it as an interrupt does.
func (p program) login(ctx context.Context) error {
	adapter, engineCfg, closeDatabase, err := p.configuredEngine(ctx)
	if err != nil {
		return interrupted(ctx, err)
	}
	defer closeDatabase()
	owner := engineadapter.Terminal{In: p.in, Out: p.out, Err: p.err}
	return interrupted(ctx, runtimeError(provision.SignIn(ctx, screen.ForSignIn(screen.Terminal(p.in, p.out), p.in, p.out, p.environ),
		func(ctx context.Context, d engineadapter.Dialogue) error {
			return adapter.Login(ctx, engineCfg, d, owner)
		})))
}

// signedIn reports whether the configured engine's runtime is signed in.
func (p program) signedIn(ctx context.Context) (bool, error) {
	adapter, engineCfg, closeDatabase, err := p.configuredEngine(ctx)
	if err != nil {
		return false, err
	}
	defer closeDatabase()
	signedIn, err := adapter.SignedIn(ctx, engineCfg)
	return signedIn, runtimeError(err)
}

// configuredEngine returns the adapter of the configured engine and the configuration of its runtime, with the place
// of its sign-in, and the function that closes the core's database. When that place is the store of secrets, the
// database is opened and its migrations applied, as the core does at its start.
func (p program) configuredEngine(ctx context.Context) (engineadapter.Adapter, engineadapter.Config, func(), error) {
	var cfg RuntimeConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	adapter, err := engineAdapter(cfg.Engine)
	if err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	engineCfg, err := p.engineConfig(cfg, adapter, slog.New(slog.NewJSONHandler(p.err, nil)))
	if err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	if credentials(adapter) != keptInStore {
		return adapter, engineCfg, func() {}, nil
	}
	db, store, err := p.openStore(ctx)
	if err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	engineCfg.Credentials = credentialsstore.New(store, cfg.Engine)
	return adapter, engineCfg, db.close, nil
}

// runtimeError names the variable of the runtime's executable in the error of a runtime that could not be started.
func runtimeError(err error) error {
	var startErr *exec.Error
	var pathErr *fs.PathError
	if errors.As(err, &startErr) || errors.As(err, &pathErr) {
		return fmt.Errorf("DUQ_ENGINE_COMMAND: %w", err)
	}
	return err
}
