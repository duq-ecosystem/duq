package main

import (
	"context"
	"fmt"
	"net"
	"net/http"

	"github.com/duq-ecosystem/duq/internal/api"
	"github.com/duq-ecosystem/duq/internal/environment"
)

type healthcheckConfig struct {
	HTTPAddr string `env:"DUQ_HTTP_ADDR,required,notEmpty"`
}

// healthcheck requests the health check from the core at DUQ_HTTP_ADDR and returns an error unless the status is 200.
func (p program) healthcheck(ctx context.Context) error {
	var cfg healthcheckConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("DUQ_HTTP_ADDR: %w", err)
	}
	if host == "" {
		host = "localhost"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+api.HealthPath, nil)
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
