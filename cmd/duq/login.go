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
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// loginCommand declares the flag --status of the command login.
func (p program) loginCommand(flags *flag.FlagSet) func(context.Context) error {
	status := flags.Bool("status", false, "exit with 0 when the runtime is signed in, with 1 when it is not, and with 2 on an error")
	return func(ctx context.Context) error {
		if *status {
			return exitStatus(p.signedIn(ctx))
		}
		return p.login(ctx)
	}
}

// login runs attempts of the sign-in of the configured engine's runtime, with what the core's engine later runs with,
// on the terminal of the process, until one is not refused: a runtime's own sign-in on its own screen there, and Duq's
// questions and checks on Duq's screen of a sign-in. Ctrl-C in a question of the sign-in ends it as an interrupt does.
func (p program) login(ctx context.Context) error {
	adapter, engineCfg, closeDatabase, err := p.runtimeAdapter(ctx)
	if err != nil {
		return interrupted(ctx, err)
	}
	defer closeDatabase()
	owner := engineadapter.Terminal{In: p.in, Out: p.out, Err: p.err}
	return interrupted(ctx, runtimeError(signInUntilAccepted(ctx, screen.ForSignIn(p.in, p.out, p.environ),
		func(ctx context.Context, d engineadapter.Dialogue) error {
			return adapter.Login(ctx, engineCfg, d, owner)
		})))
}

// signedIn reports whether the configured engine's runtime is signed in.
func (p program) signedIn(ctx context.Context) (bool, error) {
	adapter, engineCfg, closeDatabase, err := p.runtimeAdapter(ctx)
	if err != nil {
		return false, err
	}
	defer closeDatabase()
	signedIn, err := adapter.SignedIn(ctx, engineCfg)
	return signedIn, runtimeError(err)
}

// databaseConfig names the core's database, for a sign-in that keeps what it obtains there.
type databaseConfig struct {
	PostgresDSN string `env:"DUQ_POSTGRES_DSN,required,notEmpty"`
}

// runtimeAdapter returns the adapter of the configured engine and the configuration of its runtime, with the place of
// its sign-in. When that place is the store of secrets, the core's database is opened and its migrations applied, as
// the core does at its start; the returned function closes the database.
func (p program) runtimeAdapter(ctx context.Context) (engineadapter.Adapter, engineadapter.Config, func(), error) {
	var cfg RuntimeConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	adapter, err := engineAdapter(cfg.Engine)
	if err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	engineCfg, err := cfg.engineConfig(adapter, slog.New(slog.NewJSONHandler(p.err, nil)), p.open.transport)
	if err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	closeDatabase := func() {}
	engineCfg.Credentials, err = cfg.credentials(adapter, func() (secrets.Store, error) {
		db, store, err := p.openStore(ctx)
		if err != nil {
			return nil, err
		}
		closeDatabase = db.close
		return store, nil
	})
	if err != nil {
		return engineadapter.Adapter{}, engineadapter.Config{}, nil, err
	}
	return adapter, engineCfg, closeDatabase, nil
}

// credentials returns where the sign-in of the configured engine, of adapter, is kept: nowhere for an adapter that
// keeps nothing, the file of the engine's directory for an adapter with a runtime, and the store of secrets that store
// returns otherwise; store is called only in the last case.
func (c RuntimeConfig) credentials(adapter engineadapter.Adapter, store func() (secrets.Store, error)) (engineadapter.Credentials, error) {
	switch {
	case !adapter.Credentials:
		return nil, nil //nolint:nilnil // an adapter that keeps nothing has no place of its sign-in: its configuration holds no Credentials.
	case adapter.Runtime:
		return file.New(c.EngineDir), nil
	}
	kept, err := store()
	if err != nil {
		return nil, err
	}
	return credentialsstore.New(kept, c.Engine), nil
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

// signInUntilAccepted runs attempts of login through s until one ends otherwise than refused. The text of a refused
// attempt is shown on s, and the next attempt starts.
func signInUntilAccepted(ctx context.Context, s screen.SignIn, login func(context.Context, engineadapter.Dialogue) error) error {
	for {
		err := login(ctx, s)
		var refusal engineadapter.RefusalError
		if !errors.As(err, &refusal) {
			return err
		}
		if err := s.Refused(ctx, refusal.Error()); err != nil {
			return err
		}
	}
}
