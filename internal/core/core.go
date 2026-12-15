// Package core is the Duq core process: its configuration, HTTP server, and handlers.
package core

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/caarlos0/env/v11"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/bus"
)

type config struct {
	HTTPAddr    string `env:"DUQ_HTTP_ADDR,required,notEmpty"`
	PostgresDSN string `env:"DUQ_POSTGRES_DSN,required,notEmpty"`
	NATSURL     string `env:"DUQ_NATS_URL,required,notEmpty"`
}

// Run reads the configuration from the environment and runs the core until SIGTERM or SIGINT, logging to w.
func Run(w io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	var cfg config
	if err := env.Parse(&cfg); err != nil {
		return err
	}
	pgConfig, err := pgxpool.ParseConfig(cfg.PostgresDSN)
	if err != nil {
		return fmt.Errorf("DUQ_POSTGRES_DSN: %w", err)
	}
	log := slog.New(slog.NewJSONHandler(w, nil))
	nc, err := bus.Connect(cfg.NATSURL, "duq", log, func() {})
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
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	return server.Shutdown(context.Background())
}
