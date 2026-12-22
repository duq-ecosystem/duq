package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os/exec"

	"github.com/duq-ecosystem/duq/internal/credentials/file"
	credentialsstore "github.com/duq-ecosystem/duq/internal/credentials/store"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/install/screen"
	"github.com/duq-ecosystem/duq/internal/provision"
	"github.com/duq-ecosystem/duq/internal/secrets"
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

// login runs the sign-in of the configured engine's runtime, with what the core's engine later runs with, on the
// terminal of the process: a runtime's own sign-in once on its own screen there, then attempts of Duq's questions and
// checks on Duq's screen of a sign-in until one is not refused. Ctrl-C in a question of the sign-in ends it as an
// interrupt does.
func (p program) login(ctx context.Context) error {
	adapter, engineCfg, closeDatabase, err := p.configuredEngine(ctx)
	if err != nil {
		return interrupted(ctx, err)
	}
	defer closeDatabase()
	owner := engineadapter.Terminal{In: p.in, Out: p.out, Err: p.err}
	display, err := screen.Measure(p.in, p.out, p.environ)
	if err != nil {
		return err
	}
	if adapter.RuntimeSignIn != nil {
		if err := adapter.RuntimeSignIn(ctx, engineCfg, owner); err != nil {
			return interrupted(ctx, runtimeError(err, engineCfg.Place.Command))
		}
	}
	return interrupted(ctx, runtimeError(provision.SignIn(ctx, screen.ForSignIn(display, p.in, p.out, p.environ),
		func(ctx context.Context, d engineadapter.Dialogue) error {
			return adapter.Login(ctx, engineCfg, d)
		}), engineCfg.Place.Command))
}

// signedIn reports whether the configured engine's runtime is signed in.
func (p program) signedIn(ctx context.Context) (bool, error) {
	adapter, engineCfg, closeDatabase, err := p.configuredEngine(ctx)
	if err != nil {
		return false, err
	}
	defer closeDatabase()
	signedIn, err := adapter.SignedIn(ctx, engineCfg)
	return signedIn, runtimeError(err, engineCfg.Place.Command)
}

// configuredEngine returns the adapter of the configured engine and the configuration of its runtime, with the place
// of its sign-in, and the function that closes the core's database. When that place is the store of secrets, the
// database is opened and its migrations applied, as the core does at its start.
func (p program) configuredEngine(ctx context.Context) (engineadapter.Adapter, engineadapter.Config, func(), error) {
	var cfg NamedRuntimeConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	adapter, err := engineAdapter(cfg.Engine)
	if err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	engineCfg, err := p.engineConfig(cfg.Engine, cfg.RuntimeConfig, adapter, slog.New(slog.NewJSONHandler(p.err, nil)))
	if err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	place := credentials(adapter)
	if place != keptInStore {
		engineCfg.Credentials = place.at(cfg.Engine, engineCfg.Place.Dir, nil)
		return adapter, engineCfg, func() {}, nil
	}
	db, err := p.openStore(ctx)
	if err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	engineCfg.Credentials = place.at(cfg.Engine, engineCfg.Place.Dir, db.secrets)
	return adapter, engineCfg, db.close, nil
}

// runtimeError names the variable of the runtime's executable in the error of a runtime whose executable, command,
// could not be started.
func runtimeError(err error, command string) error {
	var startErr *exec.Error
	var pathErr *fs.PathError
	if errors.As(err, &startErr) || errors.As(err, &pathErr) && pathErr.Path == command {
		return fmt.Errorf("%s: %w", environment.Name(func(c *RuntimePlace) any { return &c.EngineCommand }), err)
	}
	return err
}

// signInPlace is where the sign-in of an engine is kept.
type signInPlace int

const (
	// keptNowhere is the place of an adapter that keeps nothing of its sign-in.
	keptNowhere signInPlace = iota
	// keptInDir is the file of the engine's directory.
	keptInDir
	// keptInStore is the row of the engine in the store of secrets.
	keptInStore
)

// credentials returns where the sign-in of adapter is kept: nowhere for an adapter that keeps nothing, the file of the
// engine's directory for an adapter with a runtime, the store of secrets for any other.
func credentials(adapter engineadapter.Adapter) signInPlace {
	switch {
	case !adapter.Credentials:
		return keptNowhere
	case adapter.Runtime:
		return keptInDir
	}
	return keptInStore
}

// at returns the sign-in kept at the place for the engine named name: in the directory dir, or in store.
func (place signInPlace) at(name, dir string, store secrets.Store) engineadapter.Credentials {
	switch place {
	case keptInDir:
		return dirCredentials{file.New(dir)}
	case keptInStore:
		return credentialsstore.New(store, name)
	case keptNowhere:
	}
	return nil
}

// dirCredentials is the sign-in kept in the file of the engine's directory, whose errors name DUQ_ENGINE_DIR.
type dirCredentials struct{ file *file.Credentials }

func (c dirCredentials) Load(ctx context.Context) (string, bool, error) {
	secret, ok, err := c.file.Load(ctx)
	return secret, ok, dirError(err)
}

func (c dirCredentials) Save(ctx context.Context, secret string) error {
	return dirError(c.file.Save(ctx, secret))
}

func (c dirCredentials) Remove(ctx context.Context) error { return dirError(c.file.Remove(ctx)) }

// dirError names DUQ_ENGINE_DIR in err, an error of the engine's directory.
func dirError(err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", environment.Name(func(c *RuntimePlace) any { return &c.EngineDir }), err)
	}
	return nil
}
