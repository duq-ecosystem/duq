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

	"github.com/jackc/pgx/v5/pgxpool"

	credentials "github.com/duq-ecosystem/duq/internal/credentials/postgres"
	"github.com/duq-ecosystem/duq/internal/engine"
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

// Login runs the sign-in of the configured engine's runtime on the terminal of the process, with what the core's
// engine later runs with.
func Login() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	adapter, engineCfg, closeDatabase, err := runtimeAdapter(ctx)
	if err != nil {
		return err
	}
	defer closeDatabase()
	err = adapter.Login(ctx, engineCfg, engine.Stdio{In: os.Stdin, Out: os.Stdout, Err: os.Stderr})
	return runtimeError(err)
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
	pgConfig, err := pgxpool.ParseConfig(db.PostgresDSN)
	if err != nil {
		return engine.Adapter{}, engine.Config{}, nil, fmt.Errorf("DUQ_POSTGRES_DSN: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, pgConfig)
	if err != nil {
		return engine.Adapter{}, engine.Config{}, nil, err
	}
	if err := prepare(ctx, pool); err != nil {
		pool.Close()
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
