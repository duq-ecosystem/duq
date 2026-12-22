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
	"github.com/duq-ecosystem/duq/internal/node/host"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

type config struct {
	Name         nodes.Name `env:"DUQ_NODE_NAME,required,notEmpty"`
	CoreAddr     string     `env:"DUQ_NODE_CORE_ADDR,required,notEmpty"`
	Key          nodes.Key  `env:"DUQ_NODE_KEY,required,notEmpty"`
	NotifySocket string     `env:"NOTIFY_SOCKET"`
}

// node reads the configuration from the environment and runs the node over its tunnel to the core until ctx ends,
// logging to the standard output.
func (p program) node(ctx context.Context) (err error) {
	var cfg config
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	conn, err := grpc.NewClient(cfg.CoreAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("%s: %w", environment.Name(func(c *config) *string { return &c.CoreAddr }), err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	service := node.NewService(cfg.Name, p.revision, slog.New(slog.NewJSONHandler(p.out, nil)), host.Installation{},
		host.Readiness(cfg.NotifySocket))
	return node.Run(ctx, conn, service, cfg.Key)
}
