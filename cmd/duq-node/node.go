package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/node"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

type config struct {
	Name         string `env:"DUQ_NODE_NAME,required,notEmpty"`
	CoreAddr     string `env:"DUQ_NODE_CORE_ADDR,required,notEmpty"`
	Key          string `env:"DUQ_NODE_KEY,required,notEmpty"`
	NotifySocket string `env:"NOTIFY_SOCKET"`
}

// node reads the configuration from the environment and runs the node over its tunnel to the core until ctx ends,
// logging to the standard output.
func (p program) node(ctx context.Context) (err error) {
	var cfg config
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	if !nodes.ValidName(cfg.Name) {
		return fmt.Errorf("%s: must match %s", environment.Name(func(c *config) any { return &c.Name }), nodes.NamePattern)
	}
	if !nodes.ValidKey(cfg.Key) {
		return fmt.Errorf("%s: must be %d hexadecimal digits", environment.Name(func(c *config) any { return &c.Key }), nodes.KeyDigits)
	}
	conn, err := grpc.NewClient(cfg.CoreAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("%s: %w", environment.Name(func(c *config) any { return &c.CoreAddr }), err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	service := node.NewService(cfg.Name, p.revision, slog.New(slog.NewJSONHandler(p.out, nil)), installation(p.env),
		readiness(cfg.NotifySocket))
	return node.Run(ctx, conn, service, cfg.Key)
}
