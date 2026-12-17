package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	credentials "github.com/duq-ecosystem/duq/internal/credentials/postgres"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// loginCommand declares the flag --status of the command login.
func loginCommand(flags *flag.FlagSet) func() error {
	status := flags.Bool("status", false, "exit with 0 when the runtime is signed in, with 1 when it is not, and with 2 on an error")
	return func() error {
		if *status {
			return LoginStatus()
		}
		return Login()
	}
}

// Login runs attempts of the sign-in of the configured engine's runtime, with what the core's engine later runs with,
// through Duq's screen of a sign-in on the terminal of the process, until one is not refused: every engine's link and
// question are shown there. Ctrl-C in a question of the sign-in ends it as an interrupt does.
func Login() error {
	var limits signInConfig
	if err := parse(&limits); err != nil {
		return err
	}
	if err := limits.check(); err != nil {
		return err
	}
	err := untilInterrupted(func(ctx context.Context) error {
		adapter, engineCfg, closeDatabase, err := runtimeAdapter(ctx)
		if err != nil {
			return err
		}
		defer closeDatabase()
		engineCfg.SignInLinkTimeout = time.Duration(limits.LinkTimeout) * time.Second
		engineCfg.SignInOutcomeTimeout = time.Duration(limits.OutcomeTimeout) * time.Second
		err = signInUntilAccepted(ctx, screen.ForSignIn(os.Stdin, os.Stdout), func(ctx context.Context, d engine.Dialogue) error {
			return adapter.Login(ctx, engineCfg, d)
		})
		return runtimeError(err)
	})
	if errors.Is(err, screen.ErrInterrupted) {
		return errInterrupted
	}
	return err
}

// signInConfig holds the time limits of a sign-in that reads its runtime's screen, in seconds.
type signInConfig struct {
	LinkTimeout    int `env:"DUQ_ENGINE_SIGNIN_LINK_TIMEOUT,required,notEmpty"`
	OutcomeTimeout int `env:"DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT,required,notEmpty"`
}

// check refuses a limit that is not above zero.
func (c signInConfig) check() error {
	if c.LinkTimeout <= 0 {
		return fmt.Errorf("DUQ_ENGINE_SIGNIN_LINK_TIMEOUT: not above zero: %d", c.LinkTimeout)
	}
	if c.OutcomeTimeout <= 0 {
		return fmt.Errorf("DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT: not above zero: %d", c.OutcomeTimeout)
	}
	return nil
}

// LoginStatus asks the configured engine whether its runtime is signed in. It returns errStatus when it is not, and
// an error that ends the program with the exit status 2 when it cannot tell, so that the two are told apart.
func LoginStatus() error {
	signedIn, err := loginStatus()
	switch {
	case err != nil:
		return &codedError{code: 2, err: err}
	case !signedIn:
		return errStatus
	default:
		return nil
	}
}

// loginStatus reports whether the configured engine's runtime is signed in.
func loginStatus() (bool, error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	adapter, engineCfg, closeDatabase, err := runtimeAdapter(ctx)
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

// runtimeAdapter returns the adapter of the configured engine and the configuration of its runtime. For an adapter
// that keeps what its sign-in obtains, it opens the core's database and applies its migrations, as the core does at
// its start; the returned function closes the database.
func runtimeAdapter(ctx context.Context) (engine.Adapter, engine.Config, func(), error) {
	var cfg RuntimeConfig
	if err := parse(&cfg); err != nil {
		return engine.Adapter{}, engine.Config{}, nil, err
	}
	adapter, engineCfg, err := cfg.adapter(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err != nil || !adapter.Credentials {
		return adapter, engineCfg, func() {}, err
	}
	var db databaseConfig
	if err := parse(&db); err != nil {
		return engine.Adapter{}, engine.Config{}, nil, err
	}
	pool, err := openDatabase(ctx, db)
	if err != nil {
		return engine.Adapter{}, engine.Config{}, nil, err
	}
	engineCfg.Credentials = credentials.New(pool, cfg.Engine)
	return adapter, engineCfg, pool.Close, nil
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
// attempt is shown on s, and the next attempt starts: a runtime with a link shows a new one, its code being spent.
// Each attempt has the time limits of the sign-in.
func signInUntilAccepted(ctx context.Context, s screen.SignIn, login func(context.Context, engine.Dialogue) error) error {
	for {
		err := login(ctx, s)
		var refusal engine.Refusal
		if !errors.As(err, &refusal) {
			return err
		}
		if err := s.Refused(ctx, refusal.Error()); err != nil {
			return err
		}
	}
}
