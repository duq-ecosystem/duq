package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/duq-ecosystem/duq/internal/credentials/file"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// loginCommand declares the flag --status of the command login.
func (p program) loginCommand(flags *flag.FlagSet) func() error {
	status := flags.Bool("status", false, "exit with 0 when the runtime is signed in, with 1 when it is not, and with 2 on an error")
	return func() error {
		if *status {
			return p.loginStatus()
		}
		return p.login()
	}
}

// login runs attempts of the sign-in of the configured engine's runtime, with what the core's engine later runs with,
// on the terminal of the process, until one is not refused: a runtime's own sign-in on its own screen there, and Duq's
// questions and checks on Duq's screen of a sign-in. Ctrl-C in a question of the sign-in ends it as an interrupt does.
func (p program) login() error {
	err := untilInterrupted(func(ctx context.Context) error {
		adapter, engineCfg, closeDatabase, err := p.runtimeAdapter(ctx)
		if err != nil {
			return err
		}
		defer closeDatabase()
		owner := engine.Terminal{In: p.in, Out: p.out, Err: p.err}
		err = signInUntilAccepted(ctx, screen.ForSignIn(p.in, p.out), func(ctx context.Context, d engine.Dialogue) error {
			return adapter.Login(ctx, engineCfg, d, owner)
		})
		return runtimeError(err)
	})
	if errors.Is(err, screen.ErrInterrupted) {
		return errInterrupted
	}
	return err
}

// loginStatus asks the configured engine whether its runtime is signed in. It returns errStatus when it is not, and
// an error that ends the program with the exit status 2 when it cannot tell, so that the two are told apart.
func (p program) loginStatus() error {
	signedIn, err := p.signedIn()
	switch {
	case err != nil:
		return &codedError{code: 2, err: err}
	case !signedIn:
		return errStatus
	default:
		return nil
	}
}

// signedIn reports whether the configured engine's runtime is signed in.
func (p program) signedIn() (bool, error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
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

// runtimeAdapter returns the adapter of the configured engine and the configuration of its runtime. An adapter with a
// runtime that keeps what its sign-in obtains keeps it in the file of the engine's directory. Any other adapter that
// keeps it does so in the store of secrets: the core's database is opened and its migrations applied, as the core does
// at its start; the returned function closes the database.
func (p program) runtimeAdapter(ctx context.Context) (engine.Adapter, engine.Config, func(), error) {
	var cfg RuntimeConfig
	if err := parse(p.env, &cfg); err != nil {
		return engine.Adapter{}, engine.Config{}, nil, err
	}
	adapter, engineCfg, err := cfg.adapter(slog.New(slog.NewJSONHandler(p.err, nil)), p.open.transport)
	if err != nil || !adapter.Credentials {
		return adapter, engineCfg, func() {}, err
	}
	if adapter.Runtime {
		engineCfg.Credentials = file.New(cfg.EngineDir)
		return adapter, engineCfg, func() {}, nil
	}
	var db databaseConfig
	if err := parse(p.env, &db); err != nil {
		return engine.Adapter{}, engine.Config{}, nil, err
	}
	sealer, err := p.sealer()
	if err != nil {
		return engine.Adapter{}, engine.Config{}, nil, err
	}
	opened, err := p.openDatabase(ctx, db)
	if err != nil {
		return engine.Adapter{}, engine.Config{}, nil, err
	}
	engineCfg.Credentials = engineCredentials(opened.secrets(sealer), cfg.Engine)
	return adapter, engineCfg, opened.close, nil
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
func signInUntilAccepted(ctx context.Context, s screen.SignIn, login func(context.Context, engine.Dialogue) error) error {
	for {
		err := login(ctx, s)
		var refusal engine.RefusalError
		if !errors.As(err, &refusal) {
			return err
		}
		if err := s.Refused(ctx, refusal.Error()); err != nil {
			return err
		}
	}
}
