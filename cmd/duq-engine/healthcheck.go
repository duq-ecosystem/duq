package main

import (
	"context"
	"errors"
	"fmt"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// healthcheck asks gRPC's health service at DUQ_ENGINE_GRPC_ADDR and returns an error unless it is serving.
func healthcheck(ctx context.Context, lookup lookup) error {
	var cfg serveConfig
	if err := parse(&cfg, lookup); err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("DUQ_ENGINE_GRPC_ADDR: %w", err)
	}
	if host == "" {
		host = "localhost"
	}
	conn, err := grpc.NewClient(net.JoinHostPort(host, port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("DUQ_ENGINE_GRPC_ADDR: %w", err)
	}
	return errors.Join(serving(ctx, conn), conn.Close())
}

// serving returns an error unless the health service on conn reports that the server is serving.
func serving(ctx context.Context, conn grpc.ClientConnInterface) error {
	resp, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		return err
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("health status %s", resp.GetStatus())
	}
	return nil
}
