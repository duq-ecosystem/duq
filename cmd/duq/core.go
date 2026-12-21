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
	"github.com/duq-ecosystem/duq/internal/api"
	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	connectorsregistry "github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/engine"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/environment"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/migrations"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/version"
)

// RuntimeConfig names the engine adapter and where its runtime is: what both the core and a sign-in need.
type RuntimeConfig struct {
	Engine string `env:"DUQ_ENGINE,required,notEmpty"`
	RuntimePlace
}

// RuntimePlace is all of RuntimeConfig but the name of the engine: where the runtime is, the address of the model
// provider and the seconds a step may take.
type RuntimePlace struct {
	EngineCommand string               `env:"DUQ_ENGINE_COMMAND,required,notEmpty"`
	EngineDir     string               `env:"DUQ_ENGINE_DIR,required,notEmpty"`
	EngineURL     string               `env:"DUQ_ENGINE_URL"`
	EngineTimeout environment.Positive `env:"DUQ_ENGINE_TIMEOUT,required,notEmpty"`
	// Path is the program's PATH, which a runtime is started with.
	Path string `env:"PATH"`
}

type config struct {
	HTTPAddr         string               `env:"DUQ_HTTP_ADDR,required,notEmpty"`
	NodesAddr        string               `env:"DUQ_NODES_ADDR,required,notEmpty"`
	NodeName         string               `env:"DUQ_NODE_NAME,required,notEmpty"`
	ContextLimit     environment.Positive `env:"DUQ_CONTEXT_LIMIT,required,notEmpty"`
	ContextKeepTurns int                  `env:"DUQ_CONTEXT_KEEP_TURNS,required,notEmpty"`
	ToolsSearch      environment.Positive `env:"DUQ_TOOLS_SEARCH_LIMIT,required,notEmpty"`
	ToolsListing     environment.Positive `env:"DUQ_TOOLS_LISTING_LIMIT,required,notEmpty"`
	Engine           string               `env:"DUQ_ENGINE,required,notEmpty"`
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
	RegistryURL   string               `env:"DUQ_MCP_REGISTRY_URL,required,notEmpty"`
	SearchLimit   environment.Positive `env:"DUQ_CONNECTORS_SEARCH_LIMIT,required,notEmpty"`
	Timeout       environment.Positive `env:"DUQ_CONNECTORS_TIMEOUT,required,notEmpty"`
	SignInTimeout environment.Positive `env:"DUQ_CONNECTORS_SIGNIN_TIMEOUT,required,notEmpty"`
	ToolsLimit    environment.Positive `env:"DUQ_CONNECTORS_TOOLS_LIMIT,required,notEmpty"`
	TextLimit     environment.Positive `env:"DUQ_CONNECTORS_TEXT_LIMIT,required,notEmpty"`
	ResultLimit   environment.Positive `env:"DUQ_CONNECTORS_RESULT_LIMIT,required,notEmpty"`
	BodyLimit     environment.Positive `env:"DUQ_CONNECTORS_BODY_LIMIT,required,notEmpty"`
}

// check returns an error that names the variable of a wrong value.
func (c ConnectorsConfig) check() error {
	if !webAddress(c.RegistryURL) {
		return fmt.Errorf("DUQ_MCP_REGISTRY_URL: not an absolute http or https address: %q", c.RegistryURL)
	}
	return nil
}

// manager returns the manager of the connectors in store, with their tools in toolStore and their keys and sign-ins
// in keys, signed in to by signIns, that reaches the servers and the registry through transport and logs to log.
func (c ConnectorsConfig) manager(store connectors.Store, toolStore connectors.ToolStore, keys secrets.Store,
	transport http.RoundTripper, signIns *manager.SignIns, log *slog.Logger,
) (*manager.Manager, error) {
	timeout := time.Duration(c.Timeout) * time.Second
	return manager.New(store, toolStore, mcp.New(transport, timeout, int(c.ResultLimit), int64(c.BodyLimit), log),
		connectorsregistry.New(transport, c.RegistryURL, int(c.SearchLimit), timeout), keys, signIns,
		int(c.ToolsLimit), int(c.TextLimit))
}

// limits returns the limits of the context the configuration names.
func (c config) limits() (agent.Limits, error) {
	if c.ContextKeepTurns < 0 {
		return agent.Limits{}, fmt.Errorf("DUQ_CONTEXT_KEEP_TURNS: below zero: %d", c.ContextKeepTurns)
	}
	return agent.Limits{Tokens: int64(c.ContextLimit), KeepTurns: c.ContextKeepTurns}, nil
}

// discover gives the model the tools of a turn through the discovery of tools with the limits the configuration
// names.
func (c config) discover(turn tools.Provider) tools.Provider {
	return discovery.New(turn, discovery.Limits{Search: int(c.ToolsSearch), Listing: int(c.ToolsListing)})
}

// engineAdapter returns the engine adapter named name; an unknown name is an error that names DUQ_ENGINE.
func engineAdapter(name string) (engineadapter.Adapter, error) {
	adapter, err := registry.Get(name)
	if err != nil {
		return engineadapter.Adapter{}, fmt.Errorf("DUQ_ENGINE: %w", err)
	}
	return adapter, nil
}

// engineConfig returns the configuration the engine adapter of the configuration, adapter, gets, with the model of
// the level default.
func (c RuntimeConfig) engineConfig(adapter engineadapter.Adapter, log *slog.Logger, transport http.RoundTripper) (engineadapter.Config, error) {
	table, err := models.Load()
	if err != nil {
		return engineadapter.Config{}, err
	}
	model, err := table.Model(models.Default, c.Engine)
	if err != nil {
		return engineadapter.Config{}, err
	}
	if !filepath.IsAbs(c.EngineCommand) {
		return engineadapter.Config{}, fmt.Errorf("DUQ_ENGINE_COMMAND: not an absolute path: %s", c.EngineCommand)
	}
	if !filepath.IsAbs(c.EngineDir) {
		return engineadapter.Config{}, fmt.Errorf("DUQ_ENGINE_DIR: not an absolute path: %s", c.EngineDir)
	}
	if adapter.Setup.URL != "" && !webAddress(c.EngineURL) {
		return engineadapter.Config{}, fmt.Errorf("DUQ_ENGINE_URL: not an absolute http or https address: %q", c.EngineURL)
	}
	return engineadapter.Config{
		Model:     model,
		Command:   c.EngineCommand,
		Dir:       c.EngineDir,
		Path:      c.Path,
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
	if err := environment.Parse(p.env, &cfg); err != nil {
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
	log := slog.New(slog.NewJSONHandler(p.out, nil))
	newEngine, err := p.coreEngine(cfg.Engine, log)
	if err != nil {
		return err
	}
	channelName, channelAdapter, err := p.channelAdapter()
	if err != nil {
		return err
	}
	db, store, err := p.openStore(ctx)
	if err != nil {
		return err
	}
	defer db.close()
	ch, eng, err := p.parts(ctx, store, channelName, channelAdapter, newEngine, log)
	if err != nil {
		return err
	}
	s := &server{log: log, db: db, ch: ch, nodes: link.New(store), revision: p.revision, publicURL: cfg.URL}
	s.signIns = manager.NewSignIns(cfg.URL, time.Duration(cfg.Timeout)*time.Second,
		time.Duration(cfg.SignInTimeout)*time.Second, s.tell)
	if err := s.build(cfg, limits, eng, store, p.open.connectors); err != nil {
		return errors.Join(err, eng.Close())
	}
	return errors.Join(s.run(ctx, addresses{http: cfg.HTTPAddr, nodes: cfg.NodesAddr, public: cfg.Addr}),
		eng.Close())
}

// build builds the agent of the core on eng, with the connectors of the core, kept in store and reached through
// transport, as its tools and commands, and the engine command.
func (s *server) build(cfg config, limits agent.Limits, eng engine.Engine, store secrets.Store, transport http.RoundTripper) error {
	connected, err := cfg.manager(s.db.connectors, s.db.connectorTools, store, transport, s.signIns, s.log)
	if err != nil {
		return err
	}
	engineCommand := enginecommand.New(cfg.Engine, registry.Names(), func(ctx context.Context, requestID, engine string) error {
		return s.nodes.SwitchEngine(ctx, cfg.NodeName, requestID, engine)
	})
	s.agent, err = agent.New(agent.Parts{
		Log: s.log, Engine: eng, Gate: approval.NewGate(manager.NewProvider(connected)), Tools: cfg.discover,
		Journal:  s.db.journal,
		Identity: s.db.identity, Limits: limits, Version: agent.Version{Name: version.Version(), Notes: notesSince},
		DefaultChannel: s.ch.Name(), Commands: append(connected.Commands(), engineCommand), Channels: []channel.Channel{s.ch},
	})
	return err
}

// parts builds the default channel named name through its adapter, and the engine by newEngine, both with what they
// keep in store.
func (p program) parts(ctx context.Context, store secrets.Store, name string, chAdapter channeladapter.Adapter,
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
	signIns *manager.SignIns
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
	mux.Handle("GET /health", api.Health(s.log, s.db.ping, s.revision))
	mux.Handle("GET /nodes/{name}", api.NodeLookup(s.log, s.nodes))
	httpServer := s.httpServer(ctx, mux)
	publicServer := s.httpServer(ctx, api.Public(s.log, s.publicURL, s.signIns))
	s.log.Info("listening", "addr", listener.Addr().String())

	work, stopWork := context.WithCancel(ctx)
	defer stopWork()
	// served receives the end of the HTTP server, of the public one and of the link of the nodes.
	served := make(chan error, 3)
	go func() { served <- httpServer.Serve(listener) }()
	go func() { served <- publicServer.Serve(publicListener) }()
	go func() { served <- linkServer.Serve(nodesListener) }()
	agentStopped := make(chan error, 1)
	go func() { agentStopped <- s.agent.Run(work) }()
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
func (s *server) httpServer(ctx context.Context, mux http.Handler) *http.Server {
	return &http.Server{ //nolint:gosec // G112: both ports are published on loopback only; the public requests are taken by the edge or the owner's web server in front of the public port.
		Handler:     api.WithRequestID(s.log, mux),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
}

// listen listens at the addresses for HTTP, for nodes and for the public address. A failure names the variable of its
// address and closes the listeners opened before it.
func listen(ctx context.Context, addrs addresses) (listener, nodesListener, publicListener net.Listener, err error) {
	var opened []net.Listener
	for _, at := range []struct{ variable, addr string }{
		{"DUQ_HTTP_ADDR", addrs.http}, {"DUQ_NODES_ADDR", addrs.nodes}, {"DUQ_PUBLIC_ADDR", addrs.public},
	} {
		l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", at.addr)
		if err != nil {
			err = fmt.Errorf("%s: %w", at.variable, err)
			for _, o := range opened {
				err = errors.Join(err, o.Close())
			}
			return nil, nil, nil, err
		}
		opened = append(opened, l)
	}
	return opened[0], opened[1], opened[2], nil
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
