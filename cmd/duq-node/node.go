package main

import (
	"context"
	"fmt"
	"log/slog"
	"os/signal"
	"reflect"
	"regexp"
	"strings"
	"syscall"

	"github.com/caarlos0/env/v11"
	"github.com/nats-io/nats.go"

	"github.com/duq-ecosystem/duq/internal/bus"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

var nodeName = regexp.MustCompile(bus.NodeNamePattern)

type config struct {
	Name    string `env:"DUQ_NODE_NAME,required,notEmpty"`
	NATSURL string `env:"DUQ_NODE_NATS_URL,required,notEmpty"`
}

// node reads the configuration from the environment and runs the node until SIGTERM or SIGINT, logging to the
// standard output.
func (p program) node() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	var cfg config
	if err := env.ParseWithOptions(&cfg, env.Options{Environment: environment[config](p.env)}); err != nil {
		return err
	}
	if !nodeName.MatchString(cfg.Name) {
		return fmt.Errorf("DUQ_NODE_NAME: must match %s", bus.NodeNamePattern)
	}
	log := slog.New(slog.NewJSONHandler(p.out, nil))
	connected := make(chan struct{}, 1)
	nc, err := p.connect(cfg.NATSURL, "duq-node", log, func() {
		select {
		case connected <- struct{}{}:
		default:
		}
	})
	if err != nil {
		return fmt.Errorf("DUQ_NODE_NATS_URL: %w", err)
	}
	defer nc.Close()
	if _, err := nc.Subscribe(bus.NodeInfoSubject(cfg.Name), func(msg *nats.Msg) { answerInfo(log, cfg.Name, p.revision, msg) }); err != nil {
		return err
	}
	notifySocket, notify := p.env("NOTIFY_SOCKET")
	return announce(ctx, log, nc, connected, cfg.Name, notifySocket, notify)
}

// environment returns the variables of the struct T that lookup holds, by the names of their env tags.
func environment[T any](lookup func(string) (string, bool)) map[string]string {
	out := map[string]string{}
	for field := range reflect.TypeFor[T]().Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("env"), ",")
		if value, ok := lookup(name); ok {
			out[name] = value
		}
	}
	return out
}

// announce writes the ready line each time the node is connected to the bus, until ctx ends. On the first connection
// it sends the readiness datagram to notifySocket when notify, as the service manager asks.
func announce(ctx context.Context, log *slog.Logger, nc *nats.Conn, connected <-chan struct{}, name, notifySocket string, notify bool) error {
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
func answerInfo(log *slog.Logger, name, revision string, msg *nats.Msg) {
	var req nodev1.InfoRequest
	requestID, err := bus.Decode(msg, &req)
	if err != nil {
		if err := bus.RespondError(msg, err.Error()); err != nil {
			log.Error("bus error", "error", err)
		}
		return
	}
	log.Info("info request", "request_id", requestID)
	if err := bus.Respond(msg, &nodev1.InfoResponse{Name: name, Version: revision}); err != nil {
		log.Error("bus error", "request_id", requestID, "error", err)
	}
}
