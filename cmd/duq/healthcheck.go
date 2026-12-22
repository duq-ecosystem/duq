package main

import (
	"context"
	"fmt"
	"net"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/programs"
)

// HealthcheckConfig is the address of the core's HTTP server. It is exported because the core's configuration embeds
// it, and the reader of a configuration skips the fields of an embedded struct of an unexported type.
type HealthcheckConfig struct {
	HTTPAddr string `env:"DUQ_HTTP_ADDR,required,notEmpty"`
}

// healthcheck requests the health check from the core at DUQ_HTTP_ADDR and returns an error unless the status is 200.
func (p program) healthcheck(ctx context.Context) error {
	var cfg HealthcheckConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("%s: %w", environment.Name(func(c *HealthcheckConfig) *string { return &c.HTTPAddr }), err)
	}
	if host == "" {
		host = "localhost"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+programs.HealthPath, nil) // NOSONAR: loopback, no TLS inside the container
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Transport: p.open.transport}).Do(req)
	if err != nil {
		return err
	}
	if err := resp.Body.Close(); err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health status %d", resp.StatusCode)
	}
	return nil
}
