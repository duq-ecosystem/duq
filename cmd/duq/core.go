package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/bus"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/telegram"
	credentials "github.com/duq-ecosystem/duq/internal/credentials/postgres"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	identity "github.com/duq-ecosystem/duq/internal/identity/postgres"
	inbox "github.com/duq-ecosystem/duq/internal/inbox/jetstream"
	"github.com/duq-ecosystem/duq/internal/journal/postgres"
	"github.com/duq-ecosystem/duq/internal/migrations"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/version"
)

// RuntimeConfig names the engine adapter and where its runtime is: what both the core and a sign-in need.
type RuntimeConfig struct {
	Engine        string `env:"DUQ_ENGINE,required,notEmpty"`
	EngineCommand string `env:"DUQ_ENGINE_COMMAND,required,notEmpty"`
	EngineDir     string `env:"DUQ_ENGINE_DIR,required,notEmpty"`
	EngineURL     string `env:"DUQ_ENGINE_URL"`
	EngineTimeout int    `env:"DUQ_ENGINE_TIMEOUT,required,notEmpty"`
}

type config struct {
	HTTPAddr            string  `env:"DUQ_HTTP_ADDR,required,notEmpty"`
	PostgresDSN         string  `env:"DUQ_POSTGRES_DSN,required,notEmpty"`
	NATSURL             string  `env:"DUQ_NATS_URL,required,notEmpty"`
	TelegramToken       string  `env:"DUQ_TELEGRAM_BOT_TOKEN,required,notEmpty"`
	TelegramAPIURL      url.URL `env:"DUQ_TELEGRAM_API_URL,required,notEmpty"`
	TelegramPollTimeout int     `env:"DUQ_TELEGRAM_POLL_TIMEOUT,required,notEmpty"`
	ContextLimit        int64   `env:"DUQ_CONTEXT_LIMIT,required,notEmpty"`
	ContextKeepTurns    int     `env:"DUQ_CONTEXT_KEEP_TURNS,required,notEmpty"`
	DefaultChannel      string  `env:"DUQ_DEFAULT_CHANNEL,required,notEmpty"`
	RuntimeConfig
}

// limits returns the limits of the context the configuration names.
func (c config) limits() (agent.Limits, error) {
	if c.ContextLimit <= 0 {
		return agent.Limits{}, fmt.Errorf("DUQ_CONTEXT_LIMIT: not above zero: %d", c.ContextLimit)
	}
	if c.ContextKeepTurns < 0 {
		return agent.Limits{}, fmt.Errorf("DUQ_CONTEXT_KEEP_TURNS: below zero: %d", c.ContextKeepTurns)
	}
	return agent.Limits{Tokens: c.ContextLimit, KeepTurns: c.ContextKeepTurns}, nil
}

// parse reads the variables of cfg, a pointer to a configuration struct, from the environment. An error names the
// variable.
func parse[T any](cfg *T) error {
	err := env.Parse(cfg)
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

// adapter returns the engine adapter the configuration names and the configuration it gets, with the model of the
// level default.
func (c RuntimeConfig) adapter(log *slog.Logger) (engine.Adapter, engine.Config, error) {
	adapter, err := registry.Get(c.Engine)
	if err != nil {
		return engine.Adapter{}, engine.Config{}, fmt.Errorf("DUQ_ENGINE: %w", err)
	}
	table, err := models.Load()
	if err != nil {
		return engine.Adapter{}, engine.Config{}, err
	}
	model, err := table.Model(models.Default, c.Engine)
	if err != nil {
		return engine.Adapter{}, engine.Config{}, err
	}
	if c.EngineTimeout <= 0 {
		return engine.Adapter{}, engine.Config{}, fmt.Errorf("DUQ_ENGINE_TIMEOUT: not above zero: %d", c.EngineTimeout)
	}
	if !filepath.IsAbs(c.EngineCommand) {
		return engine.Adapter{}, engine.Config{}, fmt.Errorf("DUQ_ENGINE_COMMAND: not an absolute path: %s", c.EngineCommand)
	}
	if !filepath.IsAbs(c.EngineDir) {
		return engine.Adapter{}, engine.Config{}, fmt.Errorf("DUQ_ENGINE_DIR: not an absolute path: %s", c.EngineDir)
	}
	if adapter.Setup.URL != "" && !webAddress(c.EngineURL) {
		return engine.Adapter{}, engine.Config{}, fmt.Errorf("DUQ_ENGINE_URL: not an absolute http or https address: %q", c.EngineURL)
	}
	return adapter, engine.Config{
		Model:   model,
		Command: c.EngineCommand,
		Dir:     c.EngineDir,
		URL:     c.EngineURL,
		Timeout: time.Duration(c.EngineTimeout) * time.Second,
		Log:     log,
	}, nil
}

// telegram returns the Telegram channel, the one channel the core runs, and refuses a default channel that is not it.
func (c config) telegram(log *slog.Logger) (*telegram.Channel, error) {
	tg, err := telegram.New(telegram.Config{
		Token:       c.TelegramToken,
		APIURL:      c.TelegramAPIURL.String(),
		PollTimeout: c.TelegramPollTimeout,
	}, log)
	if err != nil {
		return nil, err
	}
	return tg, runs(c.DefaultChannel, tg)
}

// runs refuses a default channel that is none of the channels the core runs.
func runs(name string, channels ...channel.Channel) error {
	for _, ch := range channels {
		if ch.Name() == name {
			return nil
		}
	}
	return fmt.Errorf("DUQ_DEFAULT_CHANNEL: no channel named %q is run by the core", name)
}

// webAddress reports whether s is an absolute http or https address.
func webAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// Run reads the configuration from the environment and runs the core until SIGTERM or SIGINT, logging to w.
func Run(w io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	var cfg config
	if err := parse(&cfg); err != nil {
		return err
	}
	limits, err := cfg.limits()
	if err != nil {
		return err
	}
	pgConfig, err := pgxpool.ParseConfig(cfg.PostgresDSN)
	if err != nil {
		return fmt.Errorf("DUQ_POSTGRES_DSN: %w", err)
	}
	log := slog.New(slog.NewJSONHandler(w, nil))
	adapter, engineCfg, err := cfg.adapter(log)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.EngineDir, 0o700); err != nil {
		return fmt.Errorf("DUQ_ENGINE_DIR: %w", err)
	}
	tg, err := cfg.telegram(log)
	if err != nil {
		return err
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), pgConfig)
	if err != nil {
		return err
	}
	defer pool.Close()
	engineCfg.Credentials = credentials.New(pool, cfg.Engine)
	eng, err := adapter.New(engineCfg)
	if err != nil {
		return err
	}
	connected := make(chan struct{}, 1)
	nc, err := bus.Connect(cfg.NATSURL, "duq", log, func() {
		select {
		case connected <- struct{}{}:
		default:
		}
	})
	if err != nil {
		return errors.Join(fmt.Errorf("DUQ_NATS_URL: %w", err), eng.Close())
	}
	defer nc.Close()
	s := &server{log: log, pool: pool, nc: nc, connected: connected, eng: eng, tg: tg, limits: limits, defaultChannel: cfg.DefaultChannel}
	return errors.Join(s.run(ctx, cfg.HTTPAddr), eng.Close())
}

// prepare checks that the database of pool answers and applies the migrations it does not have yet.
func prepare(ctx context.Context, pool *pgxpool.Pool) error {
	if err := pool.Ping(ctx); err != nil {
		// The driver's error spans several lines; the core reports one.
		return fmt.Errorf("DUQ_POSTGRES_DSN: database unreachable: %s", strings.Join(strings.Fields(err.Error()), " "))
	}
	return migrations.Up(ctx, pool)
}

// server is the running core.
type server struct {
	log       *slog.Logger
	pool      *pgxpool.Pool
	nc        *nats.Conn
	connected chan struct{}
	eng       engine.Engine
	tg        *telegram.Channel
	limits    agent.Limits
	// defaultChannel is the name of the channel the owner is greeted in.
	defaultChannel string
}

// run prepares the database and Telegram, listens on addr, and serves until ctx ends or a part fails.
func (s *server) run(ctx context.Context, addr string) error {
	if err := prepare(ctx, s.pool); err != nil {
		return err
	}
	if err := s.tg.CheckToken(ctx); err != nil {
		return err
	}
	js, err := jetstream.New(s.nc)
	if err != nil {
		return err
	}
	in := inbox.New(js, s.log)
	ver := agent.Version{Name: version.Version, Notes: notesSince}
	duq := agent.New(s.log, s.eng, postgres.New(s.pool), in, identity.New(s.pool), s.limits, ver, s.defaultChannel, s.tg)
	if err := duq.Start(ctx); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("DUQ_HTTP_ADDR: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /health", &healthHandler{log: s.log, pool: s.pool, nc: s.nc})
	mux.Handle("GET /nodes/{name}", &lookupHandler{log: s.log, nc: s.nc})
	httpServer := &http.Server{ //nolint:gosec // G112: the port is published on loopback only; the timeout arrives with the first public endpoint.
		Handler:     withRequestID(s.log, mux),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	s.log.Info("listening", "addr", listener.Addr().String())

	work, stopWork := context.WithCancel(ctx)
	defer stopWork()
	served := make(chan error, 1)
	go func() { served <- httpServer.Serve(listener) }()
	agentStopped := make(chan error, 1)
	go func() { agentStopped <- s.runAgent(work, in, duq) }()
	var failure error
	select {
	case failure = <-served:
		stopWork()
		failure = errors.Join(failure, <-agentStopped)
	case failure = <-agentStopped:
	case <-ctx.Done():
		failure = <-agentStopped
	}
	stopWork()
	return errors.Join(failure, httpServer.Shutdown(context.Background()))
}

// notesSince returns the notes of every version after last up to the version of the source, as the agent takes them.
func notesSince(last string) ([]agent.Note, error) {
	notes, err := version.NotesSince(last)
	if err != nil {
		return nil, err
	}
	out := make([]agent.Note, 0, len(notes))
	for _, n := range notes {
		out = append(out, agent.Note{Version: n.Version, Text: n.Text})
	}
	return out, nil
}

// runAgent opens the inbox once the bus is connected and then runs the agent until ctx ends.
func (s *server) runAgent(ctx context.Context, in *inbox.Inbox, duq *agent.Agent) error {
	select {
	case <-s.connected:
	case <-ctx.Done():
		return nil
	}
	if err := in.Open(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	return duq.Run(ctx)
}
