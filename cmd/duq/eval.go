package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"strings"

	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/evals"
	"github.com/duq-ecosystem/duq/internal/install/compose"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

type evalCoreConfig struct {
	EngineDownAfter environment.Seconds  `env:"DUQ_ENGINE_DOWN_AFTER,required,notEmpty"`
	ToolsSearch     environment.Positive `env:"DUQ_TOOLS_SEARCH_LIMIT,required,notEmpty"`
	ToolsListing    environment.Positive `env:"DUQ_TOOLS_LISTING_LIMIT,required,notEmpty"`
}

func (p program) evalCommand(flags *flag.FlagSet) func(context.Context) error {
	asJSON := flags.Bool(programs.JSONFlag, false, "write the behavioural evaluation verdict as JSON")
	return func(ctx context.Context) error {
		if dsn, ok := p.env("DUQ_POSTGRES_DSN"); ok && strings.TrimSpace(dsn) != "" {
			return p.evalInCore(ctx, *asJSON)
		}
		return p.evalViaStack(ctx, *asJSON)
	}
}

func (p program) evalViaStack(ctx context.Context, asJSON bool) error {
	dir, err := p.installDir()
	if err != nil {
		return err
	}
	args := []string{programs.Eval}
	if asJSON {
		args = append(args, "--"+programs.JSONFlag)
	}
	out, err := p.open.stack(compose.Stack{Host: p.host(dir)}).InCore(ctx, "", args...)
	if out != "" {
		if _, werr := fmt.Fprintln(p.out, out); werr != nil && err == nil {
			return werr
		}
	}
	return err
}

func (p program) evalInCore(ctx context.Context, asJSON bool) (err error) {
	var cfg evalCoreConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	log := slog.New(slog.DiscardHandler)
	named, builders, err := p.readCoreEngines(log, cfg.EngineDownAfter.Duration())
	if err != nil {
		return err
	}
	table, err := modelsTable()
	if err != nil {
		return err
	}
	measure, err := fits(table, named)
	if err != nil {
		return err
	}
	discover, err := discovery.New(discovery.Limits{Search: int(cfg.ToolsSearch), Listing: int(cfg.ToolsListing)})
	if err != nil {
		return err
	}
	return p.runEvalEngines(ctx, named, builders, measure, discover, asJSON)
}

func (p program) runEvalEngines(
	ctx context.Context,
	named namedEngine,
	builders map[models.Level]func(secrets.Store) (engine.Engine, error),
	measure func(engine.Request) bool,
	discover discovery.Discovery,
	asJSON bool,
) (err error) {
	var store secrets.Store
	if !named.adapter.Runtime {
		db, dbErr := p.openStore(ctx)
		if dbErr != nil {
			return dbErr
		}
		defer db.close()
		store = db.secrets
	}
	engines, err := openEngines(builders, store)
	if err != nil {
		return err
	}
	defer func() { err = closeServeResources(err, nil, engines) }()
	report, err := evals.Run(ctx, evals.Config{
		EngineName: named.name,
		Default:    engines[models.Default],
		Cheap:      engines[models.Cheap],
		Fits:       measure,
		Tools:      discover.Of,
	})
	if err != nil {
		return err
	}
	return p.writeEvalVerdict(report, asJSON)
}

func (p program) writeEvalVerdict(report evals.Report, asJSON bool) error {
	baseline, err := evals.DefaultBaseline()
	if err != nil {
		return err
	}
	verdict := evals.Compare(report, baseline)
	if asJSON {
		enc := json.NewEncoder(p.out)
		enc.SetIndent("", "  ")
		err = enc.Encode(verdict)
	} else {
		err = evals.WriteTable(p.out, verdict)
	}
	if err != nil {
		return err
	}
	if !verdict.Allowed {
		return errors.New("behavioural drift stopped release: " + strings.Join(verdict.Reasons, "; "))
	}
	return nil
}
