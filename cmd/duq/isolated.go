package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/duq-ecosystem/duq/internal/credentials/store"
	"github.com/duq-ecosystem/duq/internal/engine"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/isolated"
	"github.com/duq-ecosystem/duq/internal/isolated/httpapi"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

type isolatedBranchSpec struct {
	Model    string `json:"model"`
	URL      string `json:"url"`
	Provider string `json:"provider"`
}

type isolatedAgentSpec struct {
	Model    string                        `json:"model"`
	URL      string                        `json:"url"`
	Provider string                        `json:"provider"`
	Tools    []string                      `json:"tools"`
	Branches map[string]isolatedBranchSpec `json:"branches"`
}

type secretKeyLookup struct {
	store secrets.Store
}

func (l secretKeyLookup) GetIsolatedKeyHash(ctx context.Context, agent string) (string, error) {
	return l.store.Get(ctx, secrets.IsolatedKey(agent))
}

func (p program) buildIsolatedHandler(cfg setup, db database, log *slog.Logger) (http.Handler, []engine.Engine, error) {
	raw := strings.TrimSpace(cfg.IsolatedAgents)
	if raw == "" {
		return nil, nil, nil
	}
	var specs map[string]isolatedAgentSpec
	if err := json.Unmarshal([]byte(raw), &specs); err != nil {
		return nil, nil, fmt.Errorf("DUQ_ISOLATED_AGENTS: %w", err)
	}
	if len(specs) == 0 {
		return nil, nil, nil
	}
	nativeAdapter, err := registry.Get("native")
	if err != nil {
		return nil, nil, err
	}
	defaultURL, timeout, err := p.isolatedDefaults()
	if err != nil {
		return nil, nil, err
	}
	configs, engines, built, err := buildIsolatedEngines(specs, nativeAdapter, defaultURL, timeout, p.open.transport, db.secrets, log)
	if err != nil {
		return nil, nil, err
	}
	svc, err := isolated.New(isolated.Dependencies{
		Configs: configs, Engines: engines, Sessions: db.isolated, Idempotency: db.isolated, Usage: db.isolated,
	})
	if err != nil {
		return nil, nil, err
	}
	return httpapi.Handler(svc, secretKeyLookup{store: db.secrets}, log), built, nil
}

func (p program) isolatedDefaults() (string, engineadapter.Config, error) {
	var limit StepLimit
	if err := environment.Parse(p.env, &limit); err != nil {
		return "", engineadapter.Config{}, err
	}
	defaultURL, _ := p.env("DUQ_ENGINE_URL")
	return defaultURL, engineadapter.Config{Timeout: limit.EngineTimeout.Duration()}, nil
}

func buildIsolatedEngines(
	specs map[string]isolatedAgentSpec,
	nativeAdapter engineadapter.Adapter,
	defaultURL string,
	baseCfg engineadapter.Config,
	transport http.RoundTripper,
	secretStore secrets.Store,
	log *slog.Logger,
) (map[string]isolated.AgentConfig, map[string]map[string]engine.Engine, []engine.Engine, error) {
	configs := make(map[string]isolated.AgentConfig, len(specs))
	engines := make(map[string]map[string]engine.Engine, len(specs))
	var built []engine.Engine
	for name, spec := range specs {
		if spec.Model == "" {
			return nil, nil, nil, fmt.Errorf("DUQ_ISOLATED_AGENTS[%s]: model is required", name)
		}
		engMap := map[string]engine.Engine{}
		defEng, err := makeIsolatedEngine(nativeAdapter, spec.Model, spec.URL, spec.Provider, defaultURL, baseCfg, transport, secretStore, log)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("DUQ_ISOLATED_AGENTS[%s]: %w", name, err)
		}
		engMap[""] = defEng
		built = append(built, defEng)
		branches := make(map[string]isolated.BranchConfig, len(spec.Branches))
		for bName, bSpec := range spec.Branches {
			if bSpec.Model == "" {
				return nil, nil, nil, fmt.Errorf("DUQ_ISOLATED_AGENTS[%s].branches[%s]: model is required", name, bName)
			}
			bEng, err := makeIsolatedEngine(nativeAdapter, bSpec.Model, bSpec.URL, bSpec.Provider, defaultURL, baseCfg, transport, secretStore, log)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("DUQ_ISOLATED_AGENTS[%s].branches[%s]: %w", name, bName, err)
			}
			engMap[bName] = bEng
			built = append(built, bEng)
			branches[bName] = isolated.BranchConfig{Model: bSpec.Model}
		}
		engines[name] = engMap
		configs[name] = isolated.AgentConfig{Name: name, Model: spec.Model, Tools: spec.Tools, Branches: branches}
	}
	return configs, engines, built, nil
}

func makeIsolatedEngine(
	nativeAdapter engineadapter.Adapter,
	model, rawURL, provider, defaultURL string,
	baseCfg engineadapter.Config,
	transport http.RoundTripper,
	secretStore secrets.Store,
	log *slog.Logger,
) (engine.Engine, error) {
	url := strings.TrimSpace(rawURL)
	if url == "" {
		url = strings.TrimSpace(defaultURL)
	}
	if url == "" {
		return nil, errors.New("provider url is required (set url or DUQ_ENGINE_URL)")
	}
	var creds engineadapter.Credentials
	if provider == "" {
		creds = store.New(secretStore, "native")
	} else {
		creds = store.NewNamed(secretStore, secrets.IsolatedProvider(provider))
	}
	return nativeAdapter.New(engineadapter.Config{
		Model:       model,
		Timeout:     baseCfg.Timeout,
		Log:         log,
		Credentials: creds,
		Provider:    engineadapter.Provider{URL: url, Transport: transport},
	}), nil
}

func (p program) isolatedCommand(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: duq isolated <key|provider> [flags]")
	}
	switch args[0] {
	case "key":
		return flagged(p.isolatedKeyCommand)(ctx, args[1:])
	case "provider":
		return flagged(p.isolatedProviderCommand)(ctx, args[1:])
	default:
		return fmt.Errorf("unknown isolated subcommand: %s", args[0])
	}
}

func (p program) isolatedKeyCommand(flags *flag.FlagSet) func(context.Context) error {
	agent := flags.String("agent", "", "isolated agent name")
	return func(ctx context.Context) error {
		if *agent == "" || strings.ContainsAny(*agent, "_/ ") {
			return errors.New("--agent must be a non-empty identifier without '_', '/' or spaces")
		}
		var raw [24]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return err
		}
		token := "iso_" + *agent + "_" + hex.EncodeToString(raw[:])
		sum := sha256.Sum256([]byte(token))
		hash := "sha256:" + hex.EncodeToString(sum[:])
		if err := p.withStore(ctx, func(db database) error {
			return db.secrets.Put(ctx, secrets.IsolatedKey(*agent), hash)
		}); err != nil {
			return err
		}
		_, err := fmt.Fprintln(p.out, token)
		return err
	}
}

func (p program) isolatedProviderCommand(flags *flag.FlagSet) func(context.Context) error {
	name := flags.String("name", "", "isolated provider name")
	return func(ctx context.Context) error {
		if *name == "" {
			return errors.New("--name is required")
		}
		key, err := p.line()
		if err != nil {
			return err
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return errors.New("provider key on stdin is empty")
		}
		return p.withStore(ctx, func(db database) error {
			return db.secrets.Put(ctx, secrets.IsolatedProvider(*name), key)
		})
	}
}
