package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/duq-ecosystem/duq/internal/engine/remote"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
)

// serveConfig is where the engine is served.
type serveConfig struct {
	GRPCAddr string `env:"DUQ_ENGINE_GRPC_ADDR,required,notEmpty"`
}

// noRuntime is the error of an engine without a runtime: the gateway runs it.
func noRuntime(name string) error {
	return fmt.Errorf("DUQ_ENGINE: the engine %s has no runtime", name)
}

// serve serves the configured engine and gRPC's health service until ctx ends or serving fails, logging to w.
func serve(ctx context.Context, lookup lookup, w io.Writer) error {
	log := slog.New(slog.NewJSONHandler(w, nil))
	adapter, engineCfg, gatewayAddr, err := runtimeAdapter(lookup, log, noRuntime)
	if err != nil {
		return err
	}
	var cfg serveConfig
	if err := parse(&cfg, lookup); err != nil {
		return err
	}
	if err := os.MkdirAll(engineCfg.Dir, 0o700); err != nil {
		return fmt.Errorf("DUQ_ENGINE_DIR: %w", err)
	}
	gateway, err := grpc.NewClient(gatewayAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("DUQ_GATEWAY_ADDR: %w", err)
	}
	engineCfg.Credentials = remote.NewCredentials(gateway)
	eng, err := adapter.New(engineCfg)
	if err != nil {
		return errors.Join(err, gateway.Close())
	}
	listener, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		return errors.Join(fmt.Errorf("DUQ_ENGINE_GRPC_ADDR: %w", err), eng.Close(), gateway.Close())
	}
	server := grpc.NewServer()
	enginev1.RegisterEngineServiceServer(server, remote.NewServer(eng))
	healthpb.RegisterHealthServer(server, health.NewServer())
	log.Info("listening", "addr", listener.Addr().String())
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	select {
	case err = <-served:
	case <-ctx.Done():
		server.Stop()
		err = <-served
	}
	return errors.Join(err, eng.Close(), gateway.Close())
}
