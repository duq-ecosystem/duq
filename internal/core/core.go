// Package core is the Duq core process: its configuration, HTTP server, and handlers.
package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os/signal"
	"reflect"
	"strings"
	"syscall"

	"github.com/caarlos0/env/v11"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/duq-ecosystem/duq/internal/bus"
	"github.com/duq-ecosystem/duq/internal/migrations"
	"github.com/duq-ecosystem/duq/internal/telegram"
	"github.com/duq-ecosystem/duq/internal/turns"
)

type config struct {
	HTTPAddr            string  `env:"DUQ_HTTP_ADDR,required,notEmpty"`
	PostgresDSN         string  `env:"DUQ_POSTGRES_DSN,required,notEmpty"`
	NATSURL             string  `env:"DUQ_NATS_URL,required,notEmpty"`
	TelegramToken       string  `env:"DUQ_TELEGRAM_BOT_TOKEN,required,notEmpty"`
	TelegramAPIURL      url.URL `env:"DUQ_TELEGRAM_API_URL,required,notEmpty"`
	TelegramOwnerID     int64   `env:"DUQ_TELEGRAM_OWNER_ID,required,notEmpty"`
	TelegramPollTimeout int     `env:"DUQ_TELEGRAM_POLL_TIMEOUT,required,notEmpty"`
	EngineNode          string  `env:"DUQ_ENGINE_NODE,required,notEmpty"`
}

// namedConfigError puts the name of the variable in front of an error that names only the field of config it was
// parsed into.
func namedConfigError(err error) error {
	var parseErr env.ParseError
	if !errors.As(err, &parseErr) {
		return err
	}
	field, ok := reflect.TypeFor[config]().FieldByName(parseErr.Name)
	if !ok {
		return err
	}
	name, _, _ := strings.Cut(field.Tag.Get("env"), ",")
	return fmt.Errorf("%s: %w", name, parseErr.Err)
}

// Run reads the configuration from the environment and runs the core until SIGTERM or SIGINT, logging to w.
func Run(w io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	var cfg config
	if err := env.Parse(&cfg); err != nil {
		return namedConfigError(err)
	}
	if !nodeName.MatchString(cfg.EngineNode) {
		return fmt.Errorf("DUQ_ENGINE_NODE: must match %s", bus.NodeNamePattern)
	}
	pgConfig, err := pgxpool.ParseConfig(cfg.PostgresDSN)
	if err != nil {
		return fmt.Errorf("DUQ_POSTGRES_DSN: %w", err)
	}
	log := slog.New(slog.NewJSONHandler(w, nil))
	tg, err := telegram.New(cfg.TelegramToken, cfg.TelegramAPIURL.String(), log)
	if err != nil {
		return err
	}
	connected := make(chan struct{}, 1)
	nc, err := bus.Connect(cfg.NATSURL, "duq", log, func() {
		select {
		case connected <- struct{}{}:
		default:
		}
	})
	if err != nil {
		return fmt.Errorf("DUQ_NATS_URL: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), pgConfig)
	if err != nil {
		nc.Close()
		return err
	}
	defer func() {
		nc.Close()
		pool.Close()
	}()
	if err := pool.Ping(ctx); err != nil {
		// The driver's error spans several lines; the core reports one.
		return fmt.Errorf("DUQ_POSTGRES_DSN: database unreachable: %s", strings.Join(strings.Fields(err.Error()), " "))
	}
	if err := migrations.Up(ctx, pool); err != nil {
		return err
	}
	if err := tg.CheckToken(ctx); err != nil {
		return err
	}
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	runner := turns.New(log, pool, nc, cfg.EngineNode, tg)
	if err := runner.Start(ctx); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("DUQ_HTTP_ADDR: %w", err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /health", &healthHandler{log: log, pool: pool, nc: nc})
	mux.Handle("GET /nodes/{name}", &lookupHandler{log: log, nc: nc})
	server := &http.Server{ //nolint:gosec // G112: the port is published on loopback only; the timeout arrives with the first public endpoint.
		Handler:     withRequestID(log, mux),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	log.Info("listening", "addr", listener.Addr().String())

	work, stopWork := context.WithCancel(ctx)
	defer stopWork()
	stopped := make(chan error, 4)
	go func() { stopped <- server.Serve(listener) }()
	go func() { stopped <- runner.Run(work) }()
	go func() { stopped <- tg.Poll(work, cfg.TelegramOwnerID, cfg.TelegramPollTimeout, runner) }()
	go func() {
		select {
		case <-connected:
			stopped <- runner.Consume(work, js)
		case <-work.Done():
			stopped <- nil
		}
	}()
	var failure error
	select {
	case failure = <-stopped:
	case <-ctx.Done():
	}
	stopWork()
	return errors.Join(failure, server.Shutdown(context.Background()))
}
