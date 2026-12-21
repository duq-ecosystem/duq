package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"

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

// serveConfig is what duq engine reads besides where the runtime is: the engine adapter and the address it serves the
// engine port at.
type serveConfig struct {
	NamedRuntimeConfig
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
	return flagged(func(*flag.FlagSet) func(context.Context) error { return p.serveEngine })(ctx, args)
}

// serveEngine serves the engine port and gRPC's health service at DUQ_ENGINE_GRPC_ADDR, from the engine adapter of a
// runtime, with what its sign-in obtained in the file of the engine's directory, until SIGINT or SIGTERM; then it
// stops at once, cancelling a running step, and closes the engine only after the step's handler has returned.
func (p program) serveEngine(ctx context.Context) error {
	var cfg serveConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	adapter, err := engineAdapter(cfg.Engine)
	if err != nil {
		return err
	}
	if !adapter.Runtime {
		return fmt.Errorf("%s: the engine %s has no runtime", environment.Name(func(c *EngineName) any { return &c.Engine }), cfg.Engine)
	}
	engineCfg, err := p.engineConfig(cfg.Engine, cfg.RuntimeConfig, adapter, slog.New(slog.NewJSONHandler(p.out, nil)))
	if err != nil {
		return err
	}
	engineCfg.Credentials = credentials(adapter).at(cfg.Engine, engineCfg.Place.Dir, nil)
	eng, err := adapter.New(engineCfg)
	if err != nil {
		return err
	}
	lis, err := p.open.listen(ctx, cfg.GRPCAddr)
	if err != nil {
		return errors.Join(fmt.Errorf("%s: %w", environment.Name(func(c *EngineAddrConfig) any { return &c.GRPCAddr }), err), eng.Close())
	}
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
		return fmt.Errorf("%s: %w", environment.Name(func(c *EngineAddrConfig) any { return &c.GRPCAddr }), err)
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

// coreEngine is the engine that the core calls: for an adapter with a runtime, the client of the engine port served
// at remote; otherwise local, the adapter, which runs in this process, built with the store of secrets.
type coreEngine struct {
	remote string
	local  func(store secrets.Store) (engine.Engine, error)
}

// open builds the engine, giving a local one the store of secrets.
func (e coreEngine) open(p program, store secrets.Store) (engine.Engine, error) {
	if e.local == nil {
		return p.newRemoteEngine(e.remote)
	}
	return e.local(store)
}

// readCoreEngine reads from the environment the engine named name that the core calls: for an adapter with a runtime,
// the address of its engine port, without DUQ_ENGINE_COMMAND and DUQ_ENGINE_DIR; otherwise the adapter's
// configuration.
func (p program) readCoreEngine(name string, log *slog.Logger) (coreEngine, error) {
	adapter, err := engineAdapter(name)
	if err != nil {
		return coreEngine{}, err
	}
	if adapter.Runtime {
		var cfg remoteConfig
		if err := environment.Parse(p.env, &cfg); err != nil {
			return coreEngine{}, err
		}
		return coreEngine{remote: cfg.EngineAddr}, nil
	}
	var cfg RuntimeConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return coreEngine{}, err
	}
	engineCfg, err := p.engineConfig(name, cfg, adapter, log)
	if err != nil {
		return coreEngine{}, err
	}
	return coreEngine{local: func(store secrets.Store) (engine.Engine, error) {
		withSignIn := engineCfg
		withSignIn.Credentials = credentials(adapter).at(name, engineCfg.Place.Dir, store)
		return adapter.New(withSignIn)
	}}, nil
}

// remoteEngine is the client of the engine port served at an address; Close closes its connection.
type remoteEngine struct {
	*remote.Client
	conn *grpc.ClientConn
}

func (e remoteEngine) Close() error { return e.conn.Close() }

// newRemoteEngine returns the client of the engine port served at addr. The connection is made on the first call.
func (p program) newRemoteEngine(addr string) (engine.Engine, error) {
	conn, err := p.dialEngine(addr)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", environment.Name(func(c *remoteConfig) any { return &c.EngineAddr }), err)
	}
	return remoteEngine{Client: remote.NewClient(conn), conn: conn}, nil
}

// dialEngine returns the connection to the engine port served at addr, without TLS: the Compose network is the
// boundary. It connects on the first call.
func (p program) dialEngine(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient("passthrough:///"+addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(p.open.engineDial))
}
