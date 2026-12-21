package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	connectorsregistry "github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/environment"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/install"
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
	NodesAddr        string `env:"DUQ_NODES_ADDR,required,notEmpty"`
	NodeName         string `env:"DUQ_NODE_NAME,required,notEmpty"`
	ContextLimit     int64  `env:"DUQ_CONTEXT_LIMIT,required,notEmpty"`
	ContextKeepTurns int    `env:"DUQ_CONTEXT_KEEP_TURNS,required,notEmpty"`
	ToolsSearch      int    `env:"DUQ_TOOLS_SEARCH_LIMIT,required,notEmpty"`
	ToolsListing     int    `env:"DUQ_TOOLS_LISTING_LIMIT,required,notEmpty"`
	Engine           string `env:"DUQ_ENGINE,required,notEmpty"`
	StoreConfig
	ConnectorsConfig
	PublicConfig
}

// PublicConfig is the address the owner's browser reaches Duq at, https://<host> or empty, and the address the core
// serves it on.
type PublicConfig struct {
	URL  string `env:"DUQ_PUBLIC_URL,required"`
	Addr string `env:"DUQ_PUBLIC_ADDR,required,notEmpty"`
}

// check returns an error that names the variable of a wrong value.
func (c PublicConfig) check() error {
	if c.URL != "" && !install.PublicURL(c.URL) {
		return fmt.Errorf("DUQ_PUBLIC_URL: not empty or https://<host> without a path: %q", c.URL)
	}
	return nil
}

// ConnectorsConfig is where the MCP Registry is, how many servers a search of it asks for, the seconds one call of an
// MCP server may take, the seconds a sign-in to one may take, and the bounds of what a server sends: the tools kept
// of it, the bytes of a tool's description and schema, of a call's result, and of one response.
type ConnectorsConfig struct {
	RegistryURL   string `env:"DUQ_MCP_REGISTRY_URL,required,notEmpty"`
	SearchLimit   int    `env:"DUQ_CONNECTORS_SEARCH_LIMIT,required,notEmpty"`
	Timeout       int    `env:"DUQ_CONNECTORS_TIMEOUT,required,notEmpty"`
	SignInTimeout int    `env:"DUQ_CONNECTORS_SIGNIN_TIMEOUT,required,notEmpty"`
	ToolsLimit    int    `env:"DUQ_CONNECTORS_TOOLS_LIMIT,required,notEmpty"`
	TextLimit     int    `env:"DUQ_CONNECTORS_TEXT_LIMIT,required,notEmpty"`
	ResultLimit   int    `env:"DUQ_CONNECTORS_RESULT_LIMIT,required,notEmpty"`
	BodyLimit     int64  `env:"DUQ_CONNECTORS_BODY_LIMIT,required,notEmpty"`
}

// check returns an error that names the variable of a wrong value.
func (c ConnectorsConfig) check() error {
	if !webAddress(c.RegistryURL) {
		return fmt.Errorf("DUQ_MCP_REGISTRY_URL: not an absolute http or https address: %q", c.RegistryURL)
	}
	if c.SearchLimit <= 0 {
		return fmt.Errorf("DUQ_CONNECTORS_SEARCH_LIMIT: not above zero: %d", c.SearchLimit)
	}
	if c.Timeout <= 0 {
		return fmt.Errorf("DUQ_CONNECTORS_TIMEOUT: not above zero: %d", c.Timeout)
	}
	if c.SignInTimeout <= 0 {
		return fmt.Errorf("DUQ_CONNECTORS_SIGNIN_TIMEOUT: not above zero: %d", c.SignInTimeout)
	}
	if c.ToolsLimit <= 0 {
		return fmt.Errorf("DUQ_CONNECTORS_TOOLS_LIMIT: not above zero: %d", c.ToolsLimit)
	}
	if c.TextLimit <= 0 {
		return fmt.Errorf("DUQ_CONNECTORS_TEXT_LIMIT: not above zero: %d", c.TextLimit)
	}
	if c.ResultLimit <= 0 {
		return fmt.Errorf("DUQ_CONNECTORS_RESULT_LIMIT: not above zero: %d", c.ResultLimit)
	}
	if c.BodyLimit <= 0 {
		return fmt.Errorf("DUQ_CONNECTORS_BODY_LIMIT: not above zero: %d", c.BodyLimit)
	}
	return nil
}

// manager returns the manager of the connectors in store, with their keys and sign-ins in keys, signed in to by
// signIns, that reaches the servers and the registry through transport.
func (c ConnectorsConfig) manager(store connectors.Store, keys secrets.Store, transport http.RoundTripper,
	signIns *connectors.SignIns,
) (*connectors.Manager, error) {
	return connectors.NewManager(store, mcp.New(transport, time.Duration(c.Timeout)*time.Second, c.ResultLimit, c.BodyLimit),
		connectorsregistry.New(transport, c.RegistryURL, c.SearchLimit, time.Duration(c.Timeout)*time.Second), keys, signIns, c.ToolsLimit, c.TextLimit)
}

// limits returns the limits of the context and of the discovery of tools the configuration names.
func (c config) limits() (agent.Limits, error) {
	if c.ContextLimit <= 0 {
		return agent.Limits{}, fmt.Errorf("DUQ_CONTEXT_LIMIT: not above zero: %d", c.ContextLimit)
	}
	if c.ContextKeepTurns < 0 {
		return agent.Limits{}, fmt.Errorf("DUQ_CONTEXT_KEEP_TURNS: below zero: %d", c.ContextKeepTurns)
	}
	if c.ToolsSearch <= 0 {
		return agent.Limits{}, fmt.Errorf("DUQ_TOOLS_SEARCH_LIMIT: not above zero: %d", c.ToolsSearch)
	}
	if c.ToolsListing <= 0 {
		return agent.Limits{}, fmt.Errorf("DUQ_TOOLS_LISTING_LIMIT: not above zero: %d", c.ToolsListing)
	}
	return agent.Limits{Tokens: c.ContextLimit, KeepTurns: c.ContextKeepTurns, ToolsSearch: c.ToolsSearch, ToolsListing: c.ToolsListing}, nil
}

// parse reads the variables of cfg, a pointer to a configuration struct, from the environment lookup returns. An error
// names the variable.
func parse[T any](lookup func(string) (string, bool), cfg *T) error {
	return environment.Parse(lookup, cfg)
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
func (p program) core(ctx context.Context) error {
	var cfg config
	if err := parse(p.env, &cfg); err != nil {
		return err
	}
	limits, err := cfg.limits()
	if err != nil {
		return err
	}
	if err := cfg.ConnectorsConfig.check(); err != nil {
		return err
	}
	if err := cfg.PublicConfig.check(); err != nil {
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
	newEngine, err := p.coreEngine(cfg.Engine, log)
	if err != nil {
		return err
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
	ch, eng, err := p.parts(ctx, store, channelName, channelAdapter, newEngine, log)
	if err != nil {
		return err
	}
	s := &server{log: log, db: db, ch: ch, nodes: link.New(store), revision: p.revision, publicURL: cfg.URL}
	s.signIns = connectors.NewSignIns(cfg.URL, time.Duration(cfg.Timeout)*time.Second,
		time.Duration(cfg.SignInTimeout)*time.Second, s.tell)
	if err := s.build(cfg, limits, eng, store, p.open.connectors); err != nil {
		return errors.Join(err, eng.Close())
	}
	return errors.Join(s.run(ctx, addresses{http: cfg.HTTPAddr, nodes: cfg.NodesAddr, public: cfg.Addr}),
		eng.Close())
}

// build builds the agent of the core on eng, with the connectors of the core, kept in store and reached through
// transport, as its tools.
func (s *server) build(cfg config, limits agent.Limits, eng engine.Engine, store secrets.Store, transport http.RoundTripper) error {
	manager, err := cfg.manager(s.db.connectors, store, transport, s.signIns)
	if err != nil {
		return err
	}
	engines := enginecommand.New(cfg.Engine, registry.Names(), func(ctx context.Context, requestID, engine string) error {
		return s.nodes.SwitchEngine(ctx, cfg.NodeName, requestID, engine)
	})
	s.agent, err = agent.New(agent.Parts{
		Log: s.log, Engine: eng, Gate: approval.NewGate(connectors.NewProvider(manager)), Journal: s.db.journal,
		Identity: s.db.identity, Limits: limits, Version: agent.Version{Name: version.Version(), Notes: notesSince},
		DefaultChannel: s.ch.Name(), Connectors: manager.Command, Commands: []command.Command{engines},
		Channels: []channel.Channel{s.ch},
	})
	return err
}

// parts builds the default channel named name through its adapter, and the engine by newEngine, both with what they
// keep in store.
func (p program) parts(ctx context.Context, store secrets.Store, name string, chAdapter channel.Adapter,
	newEngine func(secrets.Store) (engine.Engine, error), log *slog.Logger,
) (channel.Channel, engine.Engine, error) {
	ch, err := defaultChannel(ctx, name, chAdapter, p.env, store, p.open.transport, log)
	if err != nil {
		return nil, nil, err
	}
	eng, err := newEngine(store)
	return ch, eng, err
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
	log *slog.Logger
	db  database
	// ch is the default channel, the one channel the core runs.
	ch channel.Channel
	// nodes serves the streams of the nodes and asks the nodes through them.
	nodes *link.Link
	// signIns are the sign-ins to the servers of the connectors.
	signIns *connectors.SignIns
	// agent is Duq, which run starts. It is built with the sign-ins, whose tell reaches the owner through it.
	agent *agent.Agent
	// revision is the build revision the core reports.
	revision string
	// publicURL is the address the owner's browser reaches Duq at, or empty.
	publicURL string
}

// addresses are where the core listens: for HTTP, for nodes, and for the public address.
type addresses struct {
	http, nodes, public string
}

// run checks the channel, listens at the addresses, and serves until ctx ends or a part fails.
func (s *server) run(ctx context.Context, addrs addresses) error {
	if err := s.ch.Check(ctx); err != nil {
		return err
	}
	if err := s.agent.Start(ctx); err != nil {
		return err
	}
	listener, nodesListener, publicListener, err := listen(ctx, addrs)
	if err != nil {
		return err
	}
	linkServer := grpc.NewServer()
	nodev1.RegisterLinkServiceServer(linkServer, s.nodes)
	mux := http.NewServeMux()
	mux.Handle("GET /health", &healthHandler{log: s.log, ping: s.db.ping, revision: s.revision})
	mux.Handle("GET /nodes/{name}", &lookupHandler{log: s.log, nodes: s.nodes})
	httpServer := s.httpServer(ctx, mux)
	publicServer := s.httpServer(ctx, publicRoutes(s.log, s.publicURL, s.signIns))
	s.log.Info("listening", "addr", listener.Addr().String())

	work, stopWork := context.WithCancel(ctx)
	defer stopWork()
	// served receives the end of the HTTP server and of the public one.
	served := make(chan error, 2)
	go func() { served <- httpServer.Serve(listener) }()
	go func() { served <- publicServer.Serve(publicListener) }()
	linked := make(chan error, 1)
	go func() { linked <- linkServer.Serve(nodesListener) }()
	agentStopped := make(chan error, 1)
	go func() { agentStopped <- s.agent.Run(work) }()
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
	shutdown := context.WithoutCancel(ctx)
	return errors.Join(failure, httpServer.Shutdown(shutdown), publicServer.Shutdown(shutdown))
}

// tell sends the owner the text in the default channel, and logs a text it could not send: a sign-in that ends
// has nobody else to tell.
func (s *server) tell(ctx context.Context, text string) {
	if err := s.agent.Tell(ctx, text); err != nil {
		s.log.Error("tell the owner", "error", err)
	}
}

// httpServer returns the HTTP server of the routes of mux, whose requests live in ctx.
func (s *server) httpServer(ctx context.Context, mux *http.ServeMux) *http.Server {
	return &http.Server{ //nolint:gosec // G112: both ports are published on loopback only; the public requests are taken by the edge or the owner's web server in front of the public port.
		Handler:     withRequestID(s.log, mux),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
}

// listen listens at the addresses for HTTP, for nodes and for the public address.
func listen(ctx context.Context, addrs addresses) (listener, nodesListener, publicListener net.Listener, err error) {
	listener, err = (&net.ListenConfig{}).Listen(ctx, "tcp", addrs.http)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("DUQ_HTTP_ADDR: %w", err)
	}
	nodesListener, err = (&net.ListenConfig{}).Listen(ctx, "tcp", addrs.nodes)
	if err != nil {
		return nil, nil, nil, errors.Join(fmt.Errorf("DUQ_NODES_ADDR: %w", err), listener.Close())
	}
	publicListener, err = (&net.ListenConfig{}).Listen(ctx, "tcp", addrs.public)
	if err != nil {
		return nil, nil, nil, errors.Join(fmt.Errorf("DUQ_PUBLIC_ADDR: %w", err), listener.Close(), nodesListener.Close())
	}
	return listener, nodesListener, publicListener, nil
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
