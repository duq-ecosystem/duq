package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"regexp"
	"syscall"

	"github.com/caarlos0/env/v11"
	"github.com/nats-io/nats.go"

	"github.com/duq-ecosystem/duq/internal/bus"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/version"
)

var nodeName = regexp.MustCompile(bus.NodeNamePattern)

type config struct {
	Name    string `env:"DUQ_NODE_NAME,required,notEmpty"`
	NATSURL string `env:"DUQ_NODE_NATS_URL,required,notEmpty"`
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
	log := slog.New(slog.NewJSONHandler(w, nil))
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
	if _, err := nc.Subscribe(bus.NodeInfoSubject(cfg.Name), func(msg *nats.Msg) { answerInfo(log, cfg.Name, msg) }); err != nil {
		return err
	}
	return announce(ctx, log, nc, connected, cfg.Name)
}

// announce writes the ready line each time the node is connected to the bus, until ctx ends. On the first connection
// it sends the readiness datagram when the service manager asks for one.
func announce(ctx context.Context, log *slog.Logger, nc *nats.Conn, connected <-chan struct{}, name string) error {
	notifySocket, notify := os.LookupEnv("NOTIFY_SOCKET")
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-connected:
			if err := nc.Flush(); err != nil {
				log.Error("bus error", "error", err)
				continue
			}
			if notify {
				if err := notifyReady(notifySocket); err != nil {
					return err
				}
				notify = false
			}
			log.Info("ready", "name", name)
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
