package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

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
		return fmt.Errorf("DUQ_NODE_NAME: must match %s", nodes.NamePattern)
	}
	if !nodes.ValidKey(cfg.Key) {
		return fmt.Errorf("DUQ_NODE_KEY: must be %d hexadecimal digits", nodes.KeyDigits)
	}
	conn, err := grpc.NewClient(cfg.CoreAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("DUQ_NODE_CORE_ADDR: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	ctx, stop := context.WithCancelCause(
		metadata.AppendToOutgoingContext(ctx, nodes.NameHeader, cfg.Name, nodes.KeyHeader, nodes.KeyScheme+cfg.Key))
	defer stop(nil)
	service := node.NewService(cfg.Name, p.revision, slog.New(slog.NewJSONHandler(p.out, nil)), installation(p.env),
		readiness(cfg.NotifySocket), stop)
	return node.Run(ctx, conn, service)
}
