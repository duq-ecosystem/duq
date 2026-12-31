package main

import (
	"context"
	"flag"
	"fmt"

	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/connectors/packages"
	"github.com/duq-ecosystem/duq/internal/environment"
	packagesv1 "github.com/duq-ecosystem/duq/internal/gen/duq/packages/v1"
)

// PackagesAddrConfig is the address duq packages serves at: all its health check reads.
type PackagesAddrConfig struct {
	GRPCAddr string `env:"DUQ_PACKAGES_GRPC_ADDR,required,notEmpty"`
}

// packagesConfig is what duq packages reads: its address, the directory the packages are run in, which is their home,
// and the PATH npx and uvx are found on, which the packages are given.
type packagesConfig struct {
	PackagesAddrConfig
	Dir  environment.AbsolutePath `env:"DUQ_PACKAGES_DIR,required,notEmpty"`
	Path string                   `env:"PATH,required,notEmpty"`
}

// packages runs the command packages, which runs the MCP servers published as packages for the core, or its health
// check.
func (p program) packages(ctx context.Context, args []string) error {
	if len(args) == 1 && args[0] == "healthcheck" {
		var cfg PackagesAddrConfig
		if err := environment.Parse(p.env, &cfg); err != nil {
			return err
		}
		return p.serving(ctx, packagesAddr(), cfg.GRPCAddr)
	}
	return flagged(func(*flag.FlagSet) func(context.Context) error { return p.servePackages })(ctx, args)
}

// packagesAddr returns the name of the variable of the address of duq packages.
func packagesAddr() string {
	return environment.Name(func(c *PackagesAddrConfig) *string { return &c.GRPCAddr })
}

// servePackages serves the packages at DUQ_PACKAGES_GRPC_ADDR until SIGINT or SIGTERM or the end of its server; then
// it stops at once and returns when every package it ran has exited.
func (p program) servePackages(ctx context.Context) error {
	var cfg packagesConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	lis, err := p.open.listen(ctx, cfg.GRPCAddr)
	if err != nil {
		return fmt.Errorf("%s: %w", packagesAddr(), err)
	}
	setTracePropagator()
	return serveUntil(ctx, lis, func(server *grpc.Server) {
		packagesv1.RegisterPackageServiceServer(server, packages.NewServer(string(cfg.Dir), cfg.Path, packages.Spawn))
	})
}
