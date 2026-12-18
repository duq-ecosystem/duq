package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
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
	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/bus"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	inbox "github.com/duq-ecosystem/duq/internal/inbox/jetstream"
	"github.com/duq-ecosystem/duq/internal/migrations"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/secrets"
	secretspg "github.com/duq-ecosystem/duq/internal/secrets/postgres"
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
	HTTPAddr         string `env:"DUQ_HTTP_ADDR,required,notEmpty"`
	PostgresDSN      string `env:"DUQ_POSTGRES_DSN,required,notEmpty"`
	NATSURL          string `env:"DUQ_NATS_URL,required,notEmpty"`
	NodesAddr        string `env:"DUQ_NODES_ADDR,required,notEmpty"`
	ContextLimit     int64  `env:"DUQ_CONTEXT_LIMIT,required,notEmpty"`
	ContextKeepTurns int    `env:"DUQ_CONTEXT_KEEP_TURNS,required,notEmpty"`
	StoreConfig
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

// parse reads the variables of cfg, a pointer to a configuration struct, from the environment lookup returns. An error
// names the variable.
func parse[T any](lookup func(string) (string, bool), cfg *T) error {
	err := env.ParseWithOptions(cfg, env.Options{Environment: environment(reflect.TypeFor[T](), lookup)})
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

// environment returns the variables of the struct t and of the structs it embeds that lookup holds, by the names of
// their env tags.
func environment(t reflect.Type, lookup func(string) (string, bool)) map[string]string {
	out := map[string]string{}
	for field := range t.Fields() {
		if field.Anonymous {
			maps.Copy(out, environment(field.Type, lookup))
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("env"), ",")
		if value, ok := lookup(name); ok {
			out[name] = value
		}
	}
	return out
}

// adapter returns the engine adapter the configuration names and the configuration it gets, with the model of the
// level default.
func (c RuntimeConfig) adapter(log *slog.Logger, transport http.RoundTripper) (engine.Adapter, engine.Config, error) {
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
		Model:     model,
		Command:   c.EngineCommand,
		Dir:       c.EngineDir,
		URL:       c.EngineURL,
		Transport: transport,
		Timeout:   time.Duration(c.EngineTimeout) * time.Second,
		Log:       log,
	}, nil
}

// webAddress reports whether s is an absolute http or https address.
func webAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// core reads the configuration from the environment and runs the core until SIGTERM or SIGINT, logging to the
// standard output.
func (p program) core() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	var cfg config
	if err := parse(p.env, &cfg); err != nil {
		return err
	}
	limits, err := cfg.limits()
	if err != nil {
		return err
	}
	sealer, err := secretspg.NewSealer(cfg.StoreKey)
	if err != nil {
		return err
	}
	pgConfig, err := pgxpool.ParseConfig(cfg.PostgresDSN)
	if err != nil {
		return fmt.Errorf("DUQ_POSTGRES_DSN: %w", err)
	}
	log := slog.New(slog.NewJSONHandler(p.out, nil))
	adapter, engineCfg, err := cfg.adapter(log, p.open.transport)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.EngineDir, 0o700); err != nil {
		return fmt.Errorf("DUQ_ENGINE_DIR: %w", err)
	}
	channelName, channelAdapter, err := p.channelAdapter()
	if err != nil {
		return err
	}
	db, err := p.prepared(ctx, pgConfig)
	if err != nil {
		return err
	}
	defer db.close()
	store := db.secrets(sealer)
	ch, eng, err := p.parts(ctx, store, channelName, channelAdapter, cfg.Engine, adapter, engineCfg, log)
	if err != nil {
		return err
	}
	nc, connected, err := p.connectBus(cfg.NATSURL, log)
	if err != nil {
		return errors.Join(fmt.Errorf("DUQ_NATS_URL: %w", err), eng.Close())
	}
	defer nc.Close()
	s := &server{log: log, db: db, nc: nc, connected: connected, eng: eng, ch: ch, nodes: link.New(store), limits: limits,
		revision: p.revision}
	return errors.Join(s.run(ctx, cfg.HTTPAddr, cfg.NodesAddr), eng.Close())
}

// parts builds the default channel named name through its adapter and the engine named engineName through its
// adapter, both with what they keep in store.
func (p program) parts(ctx context.Context, store secrets.Store, name string, chAdapter channel.Adapter,
	engineName string, engAdapter engine.Adapter, engineCfg engine.Config, log *slog.Logger,
) (channel.Channel, engine.Engine, error) {
	ch, err := defaultChannel(ctx, name, chAdapter, p.env, store, p.open.transport, log)
	if err != nil {
		return nil, nil, err
	}
	engineCfg.Credentials = engineCredentials(store, engineName)
	eng, err := engAdapter.New(engineCfg)
	return ch, eng, err
}

// connectBus connects the core to the bus at url and returns the connection and the channel that receives a value
// at every connection.
func (p program) connectBus(url string, log *slog.Logger) (*nats.Conn, chan struct{}, error) {
	connected := make(chan struct{}, 1)
	nc, err := p.open.bus(url, "duq", log, func() {
		select {
		case connected <- struct{}{}:
		default:
		}
	})
	return nc, connected, err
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
	db        database
	nc        *nats.Conn
	connected chan struct{}
	eng       engine.Engine
	// ch is the default channel, the one channel the core runs.
	ch channel.Channel
	// nodes serves the streams of the nodes and asks the nodes through them.
	nodes  *link.Link
	limits agent.Limits
	// revision is the build revision the core reports.
	revision string
}

// run checks the channel, listens for HTTP on addr and for nodes on nodesAddr, and serves until ctx ends or a part
// fails.
func (s *server) run(ctx context.Context, addr, nodesAddr string) error {
	if err := s.ch.Check(ctx); err != nil {
		return err
	}
	js, err := jetstream.New(s.nc)
	if err != nil {
		return err
	}
	in := inbox.New(js, bus.InboxStream, bus.InboxSubject, s.log)
	ver := agent.Version{Name: version.Version, Notes: notesSince}
	duq := agent.New(s.log, s.eng, s.db.journal, in, s.db.identity, s.limits, ver, s.ch.Name(), s.ch)
	if err := duq.Start(ctx); err != nil {
		return err
	}
	listener, nodesListener, err := listen(addr, nodesAddr)
	if err != nil {
		return err
	}
	linkServer := grpc.NewServer()
	nodev1.RegisterLinkServiceServer(linkServer, s.nodes)
	mux := http.NewServeMux()
	mux.Handle("GET /health", &healthHandler{log: s.log, ping: s.db.ping, nc: s.nc, revision: s.revision})
	mux.Handle("GET /nodes/{name}", &lookupHandler{log: s.log, nodes: s.nodes})
	httpServer := &http.Server{ //nolint:gosec // G112: the port is published on loopback only; the timeout arrives with the first public endpoint.
		Handler:     withRequestID(s.log, mux),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	s.log.Info("listening", "addr", listener.Addr().String())

	work, stopWork := context.WithCancel(ctx)
	defer stopWork()
	served := make(chan error, 1)
	go func() { served <- httpServer.Serve(listener) }()
	linked := make(chan error, 1)
	go func() { linked <- linkServer.Serve(nodesListener) }()
	agentStopped := make(chan error, 1)
	go func() { agentStopped <- s.runAgent(work, in, duq) }()
	var failure error
	select {
	case failure = <-served:
		stopWork()
		failure = errors.Join(failure, <-agentStopped)
	case failure = <-linked:
		stopWork()
		failure = errors.Join(failure, <-agentStopped)
	case failure = <-agentStopped:
	case <-ctx.Done():
		failure = <-agentStopped
	}
	stopWork()
	linkServer.Stop()
	return errors.Join(failure, httpServer.Shutdown(context.Background()))
}

// listen listens for HTTP on addr and for nodes on nodesAddr.
func listen(addr, nodesAddr string) (net.Listener, net.Listener, error) {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, fmt.Errorf("DUQ_HTTP_ADDR: %w", err)
	}
	nodesListener, err := net.Listen("tcp", nodesAddr)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("DUQ_NODES_ADDR: %w", err), listener.Close())
	}
	return listener, nodesListener, nil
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
