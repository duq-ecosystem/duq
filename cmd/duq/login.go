package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/credentials/file"
	credentialsstore "github.com/duq-ecosystem/duq/internal/credentials/store"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/install/screen"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/provision"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// loginCommand declares the flags --status and --accepted of the command login.
func (p program) loginCommand(flags *flag.FlagSet) func(context.Context) error {
	status := flags.Bool(programs.StatusFlag, false, "exit with 0 when the engine's sign-in is kept, with 3 when it is not, and with 2 on an error or for an engine that keeps none")
	accepted := flags.Bool(programs.AcceptedFlag, false, "exit with 0 when the engine's runtime or provider answers that it is signed in, with 3 when it is not, and with 2 on an error")
	return func(ctx context.Context) error {
		switch {
		case *status:
			return exitStatus(p.signInKept(ctx))
		case *accepted:
			return exitStatus(p.signedIn(ctx))
		}
		return p.login(ctx)
	}
}

// login runs the sign-in of the configured engine's runtime, with what the core's engine later runs with, on the
// terminal of the process: the steps the adapter declares of its runtime's own sign-in on Duq's screen of a sign-in,
// that sign-in once on its own screen there, then attempts of Duq's questions and checks on Duq's screen until one is
// not refused. Ctrl-C in a question of the sign-in ends it as an
// interrupt does.
func (p program) login(ctx context.Context) error {
	adapter, engineCfg, closeDatabase, err := p.configuredEngine(ctx)
	if err != nil {
		return err
	}
	defer closeDatabase()
	owner := engineadapter.Terminal{In: p.in, Out: p.out, Err: p.err}
	signIn := screen.ForSignIn(screen.Measure(p.in, p.out, p.environ), p.in, p.out, p.environ)
	if adapter.RuntimeSignIn != nil {
		if err := signIn.Steps(adapter.RuntimeSignInSteps); err != nil {
			return err
		}
		if err := adapter.RuntimeSignIn(ctx, engineCfg, owner); err != nil {
			return runtimeError(err, engineCfg.Place)
		}
	}
	return runtimeError(provision.SignIn(ctx, signIn, func(ctx context.Context, d engineadapter.Dialogue) error {
		return adapter.Login(ctx, engineCfg, d)
	}), engineCfg.Place)
}

// signInKept reports whether the sign-in of the configured engine is kept. It asks neither a runtime nor a provider,
// and an engine whose adapter keeps nothing of its sign-in is an error.
func (p program) signInKept(ctx context.Context) (bool, error) {
	adapter, engineCfg, closeDatabase, err := p.configuredEngine(ctx)
	if err != nil {
		return false, err
	}
	defer closeDatabase()
	if !adapter.Credentials {
		return false, fmt.Errorf("%s: the engine keeps no sign-in", environment.Name(func(c *EngineName) *string { return &c.Engine }))
	}
	_, kept, err := engineCfg.Credentials.Load(ctx)
	return kept, runtimeError(err, engineCfg.Place)
}

// signedIn asks the adapter of the configured engine whether its runtime or its provider takes it as signed in.
func (p program) signedIn(ctx context.Context) (bool, error) {
	adapter, engineCfg, closeDatabase, err := p.configuredEngine(ctx)
	if err != nil {
		return false, err
	}
	defer closeDatabase()
	signedIn, err := adapter.SignedIn(ctx, engineCfg)
	return signedIn, runtimeError(err, engineCfg.Place)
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
	db := database{close: func() {}}
	if keptInStore(adapter) {
		if db, err = p.openStore(ctx); err != nil {
			return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
		}
	}
	engineCfg.Credentials = credentials(adapter, cfg.Engine, engineCfg.Place.Dir, db.secrets)
	return adapter, engineCfg, db.close, nil
}

// runtimeError names the variable of the runtime's place in the error of a runtime: DUQ_ENGINE_COMMAND when its
// executable could not be started, DUQ_ENGINE_DIR for a path below the engine's directory.
func runtimeError(err error, place engineadapter.Place) error {
	var startErr *exec.Error
	var pathErr *fs.PathError
	switch {
	case errors.As(err, &startErr) || errors.As(err, &pathErr) && pathErr.Path == place.Command:
		return fmt.Errorf("%s: %w", environment.Name(func(c *RuntimePlace) *environment.AbsolutePath { return &c.EngineCommand }), err)
	case pathErr != nil && strings.HasPrefix(pathErr.Path, place.Dir+string(filepath.Separator)):
		return fmt.Errorf("%s: %w", environment.Name(func(c *RuntimePlace) *environment.AbsolutePath { return &c.EngineDir }), err)
	}
	return err
}

// keptInStore reports whether the sign-in of adapter is kept in the store of secrets: it keeps one and has no runtime.
func keptInStore(adapter engineadapter.Adapter) bool { return adapter.Credentials && !adapter.Runtime }

// credentials returns the sign-in of adapter for the engine named name: the row of the engine in store for one kept in
// the store, which no other reads; the file of the engine's directory dir for any other adapter that keeps one;
// nothing for an adapter that keeps nothing.
func credentials(adapter engineadapter.Adapter, name, dir string, store secrets.Store) engineadapter.Credentials {
	switch {
	case keptInStore(adapter):
		return credentialsstore.New(store, name)
	case adapter.Credentials:
		return file.New(dir)
	}
	return nil
}
