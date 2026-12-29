package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"time"

	"google.golang.org/grpc"
	grpchealth "google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/remote"
	"github.com/duq-ecosystem/duq/internal/environment"
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// EngineAddrConfig is the address duq engine serves the engine port at: all it reads besides its engine, and all its
// health check reads.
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
// runtime, with what its sign-in obtained in the file of the engine's directory, until SIGINT or SIGTERM or the end of
// its server; then it stops at once, cancelling a running step, and closes the engine only after the step's handler
// has returned. It returns what first ended its serving, and nil for a signal.
func (p program) serveEngine(ctx context.Context) (err error) {
	var cfg EngineAddrConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	e, err := p.readEngine()
	if err != nil {
		return err
	}
	if !e.adapter.Runtime {
		return fmt.Errorf("%s: the engine %s has no runtime", environment.Name(func(c *EngineName) *string { return &c.Engine }), e.name)
	}
	table, err := modelsTable()
	if err != nil {
		return err
	}
	engineCfg, err := p.engineConfig(e, slog.New(slog.NewJSONHandler(p.out, nil)))
	if err != nil {
		return err
	}
	addrName := environment.Name(func(c *EngineAddrConfig) *string { return &c.GRPCAddr })
	lis, err := p.open.listen(ctx, cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("%s: %w", addrName, err)
	}
	levels := allLevels()
	creds := credentials(e.adapter, e.name, engineCfg.Place.Dir, nil)
	engines := make(map[models.Level]engine.Engine, len(levels))
	for _, level := range levels {
		cfgLevel := engineCfg
		cfgLevel.Model = table.Levels[level][e.name]
		cfgLevel.ReasoningEffort = table.Effort(cfgLevel.Model, level)
		cfgLevel.Slot = levelSlot(level)
		cfgLevel.Credentials = creds
		engines[level] = e.adapter.New(cfgLevel)
	}
	defer func() {
		for _, eng := range engines {
			err = errors.Join(err, eng.Close())
		}
	}()
	return serveUntil(ctx, lis, func(server *grpc.Server) {
		enginev2.RegisterEngineServiceServer(server, remote.NewLevelsServer(engines))
	})
}

// serveUntil serves on lis the service register registers and gRPC's health service until ctx or the server ends; then
// it stops at once and returns when every handler has. It returns what first ended the serving, and nil for a signal.
func serveUntil(ctx context.Context, lis net.Listener, register func(*grpc.Server)) error {
	server := grpc.NewServer(
		grpc.WaitForHandlers(true),
		grpc.MaxRecvMsgSize(maxGRPCMessageBytes),
		grpc.MaxSendMsgSize(maxGRPCMessageBytes),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             5 * time.Second,
			PermitWithoutStream: true,
		}),
	)
	register(server)
	grpc_health_v1.RegisterHealthServer(server, grpchealth.NewServer())
	work, end := context.WithCancelCause(ctx)
	go func() { end(server.Serve(lis)) }()
	<-work.Done()
	server.Stop()
	return ended(work)
}

// engineHealthcheck asks gRPC's health service at DUQ_ENGINE_GRPC_ADDR whether it serves; an error unless it does.
func (p program) engineHealthcheck(ctx context.Context) error {
	var cfg EngineAddrConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	return p.serving(ctx, environment.Name(func(c *EngineAddrConfig) *string { return &c.GRPCAddr }), cfg.GRPCAddr)
}

// serving asks gRPC's health service at the address addr of the variable name whether it serves; an error unless it
// does.
func (p program) serving(ctx context.Context, name, addr string) error {
	conn, err := p.dialService(addr)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	resp, err := grpc_health_v1.NewHealthClient(conn).Check(ctx, &grpc_health_v1.HealthCheckRequest{})
	err = errors.Join(err, conn.Close())
	if err != nil {
		return err
	}
	if resp.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		return fmt.Errorf("the service at %s does not serve: %s", addr, resp.GetStatus())
	}
	return nil
}

// remoteConfig is where the core reaches the service that runs the engine of a runtime.
type remoteConfig struct {
	EngineAddr string `env:"DUQ_ENGINE_ADDR,required,notEmpty"`
}

// readCoreEngines reads from the environment the engine the core calls, and returns it and per-level builders with the
// store of secrets: for an adapter with a runtime, clients of the engine port served at DUQ_ENGINE_ADDR, whose Close
// closes their connection, made on the first call, with nothing read of the runtime's configuration; otherwise the
// adapter per level, which runs in this process.
func (p program) readCoreEngines(log *slog.Logger, downAfter time.Duration) (namedEngine, map[models.Level]func(secrets.Store) (engine.Engine, error), error) {
	e, err := p.readEngine()
	if err != nil {
		return namedEngine{}, nil, err
	}
	if e.adapter.Runtime {
		var cfg remoteConfig
		if err := environment.Parse(p.env, &cfg); err != nil {
			return namedEngine{}, nil, err
		}
		levels := allLevels()
		addrVar := environment.Name(func(c *remoteConfig) *string { return &c.EngineAddr })
		builders := make(map[models.Level]func(secrets.Store) (engine.Engine, error), len(levels))
		for _, level := range levels {
			builders[level] = func(secrets.Store) (engine.Engine, error) {
				conn, err := p.dialService(cfg.EngineAddr)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", addrVar, err)
				}
				return remote.NewLevelClient(conn, level, downAfter), nil
			}
		}
		return e, builders, nil
	}
	table, err := modelsTable()
	if err != nil {
		return namedEngine{}, nil, err
	}
	engineCfg, err := p.engineConfig(e, log)
	if err != nil {
		return namedEngine{}, nil, err
	}
	levels := allLevels()
	builders := make(map[models.Level]func(secrets.Store) (engine.Engine, error), len(levels))
	for _, level := range levels {
		cfgLevel := engineCfg
		cfgLevel.Model = table.Levels[level][e.name]
		cfgLevel.ReasoningEffort = table.Effort(cfgLevel.Model, level)
		cfgLevel.Slot = levelSlot(level)
		builders[level] = func(store secrets.Store) (engine.Engine, error) {
			cfgLevel.Credentials = credentials(e.adapter, e.name, cfgLevel.Place.Dir, store)
			return e.adapter.New(cfgLevel), nil
		}
	}
	return e, builders, nil
}
