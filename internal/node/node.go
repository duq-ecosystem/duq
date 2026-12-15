// Package node is the Duq node process: its configuration, information responder, turn responder, readiness
// notification, and installer.
package node

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"syscall"

	"github.com/caarlos0/env/v11"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/duq-ecosystem/duq/internal/agents"
	"github.com/duq-ecosystem/duq/internal/bus"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/version"
)

var nodeName = regexp.MustCompile(bus.NodeNamePattern)

type config struct {
	Name        string `env:"DUQ_NODE_NAME,required,notEmpty"`
	NATSURL     string `env:"DUQ_NODE_NATS_URL,required,notEmpty"`
	Engine      string `env:"DUQ_NODE_ENGINE,required,notEmpty"`
	EngineModel string `env:"DUQ_NODE_ENGINE_MODEL,required,notEmpty"`
	EngineDir   string `env:"DUQ_NODE_ENGINE_DIR,required,notEmpty"`
	DomainsDir  string `env:"DUQ_NODE_DOMAINS_DIR,required,notEmpty"`
}

// Run reads the configuration from the environment and runs the node until SIGTERM or SIGINT, logging to w.
func Run(w io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	var cfg config
	if err := env.Parse(&cfg); err != nil {
		return err
	}
	if !nodeName.MatchString(cfg.Name) {
		return fmt.Errorf("DUQ_NODE_NAME: must match %s", bus.NodeNamePattern)
	}
	if !filepath.IsAbs(cfg.EngineDir) {
		return fmt.Errorf("DUQ_NODE_ENGINE_DIR: not an absolute path: %s", cfg.EngineDir)
	}
	if err := os.MkdirAll(cfg.EngineDir, 0o700); err != nil {
		return fmt.Errorf("DUQ_NODE_ENGINE_DIR: %w", err)
	}
	if !filepath.IsAbs(cfg.DomainsDir) {
		return fmt.Errorf("DUQ_NODE_DOMAINS_DIR: not an absolute path: %s", cfg.DomainsDir)
	}
	if err := os.MkdirAll(cfg.DomainsDir, 0o700); err != nil {
		return fmt.Errorf("DUQ_NODE_DOMAINS_DIR: %w", err)
	}
	set, err := agents.Load(cfg.DomainsDir, os.Getenv)
	if err != nil {
		return fmt.Errorf("DUQ_NODE_DOMAINS_DIR: %w", err)
	}
	notifySocket, notify := os.LookupEnv("NOTIFY_SOCKET")
	log := slog.New(slog.NewJSONHandler(w, nil))
	eng, err := registry.New(cfg.Engine, engine.Config{Model: cfg.EngineModel, Dir: cfg.EngineDir, Log: log})
	if err != nil {
		return fmt.Errorf("DUQ_NODE_ENGINE: %w", err)
	}
	defer func() {
		if err := eng.Close(); err != nil {
			log.Error("engine close failed", "error", err)
		}
	}()
	toolServer, err := serveTools(ctx, log, eng, set)
	if err != nil {
		return err
	}
	defer func() {
		if err := toolServer.close(); err != nil {
			log.Error("tools close failed", "error", err)
		}
	}()
	connected := make(chan struct{}, 1)
	nc, err := bus.Connect(cfg.NATSURL, "duq-node", log, func() {
		select {
		case connected <- struct{}{}:
		default:
		}
	})
	if err != nil {
		return fmt.Errorf("DUQ_NODE_NATS_URL: %w", err)
	}
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	turns := &responder{
		ctx:      ctx,
		log:      log,
		nc:       nc,
		js:       js,
		eng:      eng,
		system:   set.LeadSystem(),
		tools:    []engine.ToolServer{toolServer.endpoint},
		instance: newInstance(),
		failed:   make(chan error, 1),
		known:    map[int64]bool{},
	}
	if _, err := nc.Subscribe(bus.NodeInfoSubject(cfg.Name), func(msg *nats.Msg) { answerInfo(log, cfg.Name, msg) }); err != nil {
		return err
	}
	if _, err := nc.Subscribe(bus.NodeTurnSubject(cfg.Name), turns.handle); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-turns.failed:
			return err
		case err := <-toolServer.failed:
			return err
		case <-connected:
			if err := nc.Flush(); err != nil {
				log.Error("bus error", "error", err)
				continue
			}
			if err := bus.EnsureTurnStream(ctx, js); err != nil {
				return err
			}
			ready := &nodev1.NodeReady{Name: cfg.Name, Instance: turns.instance}
			if err := bus.PublishEvent(ctx, js, bus.NodeReadySubject(cfg.Name), turns.instance, ready); err != nil {
				return err
			}
			if notify {
				if err := notifyReady(notifySocket); err != nil {
					return err
				}
				notify = false
			}
			log.Info("ready", "name", cfg.Name)
		}
	}
}

// answerInfo answers one information request with the node's name and build revision.
func answerInfo(log *slog.Logger, name string, msg *nats.Msg) {
	var req nodev1.InfoRequest
	requestID, err := bus.Decode(msg, &req)
	if err != nil {
		if err := bus.RespondError(msg, err.Error()); err != nil {
			log.Error("bus error", "error", err)
		}
		return
	}
	log.Info("info request", "request_id", requestID)
	if err := bus.Respond(msg, &nodev1.InfoResponse{Name: name, Version: version.Revision}); err != nil {
		log.Error("bus error", "request_id", requestID, "error", err)
	}
}
