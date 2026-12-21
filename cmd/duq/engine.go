package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	grpchealth "google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	"github.com/duq-ecosystem/duq/internal/environment"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// engineConfig is what duq engine reads, and no other variable: the engine adapter, where its runtime is, and the
// address it serves the engine port at.
type engineConfig struct {
	RuntimeConfig
	EngineAddrConfig
}

// EngineAddrConfig is the address duq engine serves the engine port at: all its health check reads.
type EngineAddrConfig struct {
	GRPCAddr string `env:"DUQ_ENGINE_GRPC_ADDR,required,notEmpty"`
}

// engine runs the command engine, which serves the engine port of the configured engine's runtime, or its health
// check.
func (p program) engine(ctx context.Context, args []string) error {
	if len(args) == 1 && args[0] == "healthcheck" {
		return p.engineHealthcheck(ctx)
	}
	if len(args) > 0 {
		return fmt.Errorf("unexpected argument: %s", args[0])
	}
	return p.serveEngine(ctx)
}

// serveEngine serves the engine port and gRPC's health service at DUQ_ENGINE_GRPC_ADDR, from the engine adapter of a
// runtime, with what its sign-in obtained in the file of the engine's directory, until SIGINT or SIGTERM.
func (p program) serveEngine(ctx context.Context) error {
	var cfg engineConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	adapter, err := engineAdapter(cfg.Engine)
	if err != nil {
		return err
	}
	if !adapter.Runtime {
		return fmt.Errorf("DUQ_ENGINE: the engine %s has no runtime", cfg.Engine)
	}
	engineCfg, err := cfg.engineConfig(adapter, slog.New(slog.NewJSONHandler(p.out, nil)), p.open.transport)
	if err != nil {
		return err
	}
	if engineCfg.Credentials, err = cfg.credentials(adapter, nil); err != nil {
		return err
	}
	eng, err := adapter.New(engineCfg)
	if err != nil {
		return err
	}
	lis, err := p.open.engineListen(ctx, "tcp", cfg.GRPCAddr)
	if err != nil {
		return errors.Join(fmt.Errorf("DUQ_ENGINE_GRPC_ADDR: %w", err), eng.Close())
	}
	return serveOn(ctx, lis, eng)
}

// serveOn serves the engine port of eng and gRPC's health service on lis until ctx ends; then it closes its
// connections at once, and closes eng after every step it serves has returned.
func serveOn(ctx context.Context, lis net.Listener, eng engine.Engine) error {
	server := grpc.NewServer(grpc.WaitForHandlers(true))
	enginev1.RegisterEngineServiceServer(server, remote.NewServer(eng))
	grpc_health_v1.RegisterHealthServer(server, grpchealth.NewServer())
	stop := context.AfterFunc(ctx, server.Stop)
	defer stop()
	return errors.Join(server.Serve(lis), eng.Close())
}

// engineHealthcheck asks gRPC's health service at DUQ_ENGINE_GRPC_ADDR whether it serves; an error unless it does.
func (p program) engineHealthcheck(ctx context.Context) error {
	var cfg EngineAddrConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	conn, err := p.dialEngine(cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("DUQ_ENGINE_GRPC_ADDR: %w", err)
	}
	resp, err := grpc_health_v1.NewHealthClient(conn).Check(ctx, &grpc_health_v1.HealthCheckRequest{})
	err = errors.Join(err, conn.Close())
	if err != nil {
		return err
	}
	if resp.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		return fmt.Errorf("the engine does not serve: %s", resp.GetStatus())
	}
	return nil
}

// remoteConfig is where the core reaches the service that runs the engine of a runtime.
type remoteConfig struct {
	EngineAddr string `env:"DUQ_ENGINE_ADDR,required,notEmpty"`
}

// coreEngine returns what builds the engine named name that the core calls, from the core's store of secrets: for an
// adapter with a runtime, the client of the engine port served at DUQ_ENGINE_ADDR, which reads neither
// DUQ_ENGINE_COMMAND nor DUQ_ENGINE_DIR; otherwise the adapter in this process, with its sign-in in the store.
func (p program) coreEngine(name string, log *slog.Logger) (func(secrets.Store) (engine.Engine, error), error) {
	adapter, err := engineAdapter(name)
	if err != nil {
		return nil, err
	}
	if adapter.Runtime {
		var cfg remoteConfig
		if err := environment.Parse(p.env, &cfg); err != nil {
			return nil, err
		}
		return func(secrets.Store) (engine.Engine, error) { return p.remoteEngine(cfg.EngineAddr) }, nil
	}
	var place RuntimePlace
	if err := environment.Parse(p.env, &place); err != nil {
		return nil, err
	}
	cfg := RuntimeConfig{Engine: name, RuntimePlace: place}
	engineCfg, err := cfg.engineConfig(adapter, log, p.open.transport)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.EngineDir, 0o700); err != nil {
		return nil, fmt.Errorf("DUQ_ENGINE_DIR: %w", err)
	}
	return func(store secrets.Store) (engine.Engine, error) {
		credentials, err := cfg.credentials(adapter, func() (secrets.Store, error) { return store, nil })
		if err != nil {
			return nil, err
		}
		engineCfg.Credentials = credentials
		return adapter.New(engineCfg)
	}, nil
}

// remoteEngine is the client of the engine port served at an address; Close closes its connection.
type remoteEngine struct {
	*remote.Client
	conn *grpc.ClientConn
}

func (e remoteEngine) Close() error { return e.conn.Close() }

// remoteEngine returns the client of the engine port served at addr. The connection is made on the first call.
func (p program) remoteEngine(addr string) (engine.Engine, error) {
	conn, err := p.dialEngine(addr)
	if err != nil {
		return nil, fmt.Errorf("DUQ_ENGINE_ADDR: %w", err)
	}
	return remoteEngine{Client: remote.NewClient(conn), conn: conn}, nil
}

// dialEngine returns the connection to the engine port served at addr, without TLS: the Compose network is the
// boundary. It connects on the first call.
func (p program) dialEngine(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient("passthrough:///"+addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(p.open.engineDial))
}
