package main

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/models"
)

// engineName names the engine adapter.
type engineName struct {
	Engine string `env:"DUQ_ENGINE,required,notEmpty"`
}

// runtimeConfig is where the runtime is and how it is called, and where its secret is kept.
type runtimeConfig struct {
	Command     string `env:"DUQ_ENGINE_COMMAND,required,notEmpty"`
	Dir         string `env:"DUQ_ENGINE_DIR,required,notEmpty"`
	Timeout     int    `env:"DUQ_ENGINE_TIMEOUT,required,notEmpty"`
	GatewayAddr string `env:"DUQ_GATEWAY_ADDR,required,notEmpty"`
}

// parse reads the variables of cfg, a pointer to a configuration struct, from env. An error names the variable.
func parse[T any](cfg *T, lookup lookup) error {
	params, err := env.GetFieldParams(cfg)
	if err != nil {
		return err
	}
	environment := map[string]string{}
	for _, p := range params {
		if value, ok := lookup(p.Key); ok {
			environment[p.Key] = value
		}
	}
	err = env.ParseWithOptions(cfg, env.Options{Environment: environment})
	var parseErr env.ParseError
	if !errors.As(err, &parseErr) {
		return err
	}
	field, ok := reflect.TypeFor[T]().FieldByName(parseErr.Name)
	if !ok {
		return err
	}
	name, _, _ := strings.Cut(field.Tag.Get("env"), ",")
	return fmt.Errorf("%s: %w", name, parseErr.Err)
}

// runtimeAdapter returns the adapter of the engine named in env, which must have a runtime, and its configuration
// without its credentials, with the model of the level default; and the address of the gateway. other is the error of
// an adapter without a runtime.
func runtimeAdapter(lookup lookup, log *slog.Logger, other func(name string) error) (engine.Adapter, engine.Config, string, error) {
	var name engineName
	if err := parse(&name, lookup); err != nil {
		return engine.Adapter{}, engine.Config{}, "", err
	}
	adapter, err := registry.Get(name.Engine)
	if err != nil {
		return engine.Adapter{}, engine.Config{}, "", fmt.Errorf("DUQ_ENGINE: %w", err)
	}
	if !adapter.Runtime {
		return engine.Adapter{}, engine.Config{}, "", other(name.Engine)
	}
	var cfg runtimeConfig
	if err := parse(&cfg, lookup); err != nil {
		return engine.Adapter{}, engine.Config{}, "", err
	}
	if cfg.Timeout <= 0 {
		return engine.Adapter{}, engine.Config{}, "", fmt.Errorf("DUQ_ENGINE_TIMEOUT: not above zero: %d", cfg.Timeout)
	}
	if !filepath.IsAbs(cfg.Command) {
		return engine.Adapter{}, engine.Config{}, "", fmt.Errorf("DUQ_ENGINE_COMMAND: not an absolute path: %s", cfg.Command)
	}
	if !filepath.IsAbs(cfg.Dir) {
		return engine.Adapter{}, engine.Config{}, "", fmt.Errorf("DUQ_ENGINE_DIR: not an absolute path: %s", cfg.Dir)
	}
	table, err := models.Load()
	if err != nil {
		return engine.Adapter{}, engine.Config{}, "", err
	}
	model, err := table.Model(models.Default, name.Engine)
	if err != nil {
		return engine.Adapter{}, engine.Config{}, "", err
	}
	return adapter, engine.Config{
		Model:   model,
		Command: cfg.Command,
		Dir:     cfg.Dir,
		Timeout: time.Duration(cfg.Timeout) * time.Second,
		Log:     log,
	}, cfg.GatewayAddr, nil
}
