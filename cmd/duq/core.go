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
	"time"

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
	"github.com/duq-ecosystem/duq/internal/credentials/file"
	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/engine"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/environment"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/version"
)

// RuntimeConfig names the engine adapter, the address of its model provider and the seconds a step may take: what
// every engine reads.
type RuntimeConfig struct {
	Engine        string               `env:"DUQ_ENGINE,required,notEmpty"`
	EngineURL     string               `env:"DUQ_ENGINE_URL"`
	EngineTimeout environment.Positive `env:"DUQ_ENGINE_TIMEOUT,required,notEmpty"`
}

// RuntimePlace is where the runtime of an adapter with one is, and the PATH it is started with: what only such an
// adapter reads.
type RuntimePlace struct {
	EngineCommand string `env:"DUQ_ENGINE_COMMAND,required,notEmpty"`
	EngineDir     string `env:"DUQ_ENGINE_DIR,required,notEmpty"`
	Path          string `env:"PATH"`
}

// credentialsPlace is where the sign-in of an engine is kept.
type credentialsPlace int

const (
	// keptNowhere is the place of an adapter that keeps nothing of its sign-in.
	keptNowhere credentialsPlace = iota
	// keptInFile is the file credential of the engine's directory.
	keptInFile
	// keptInStore is the row engine/<adapter> of the store of secrets.
	keptInStore
)

// credentials returns where the sign-in of adapter is kept: nowhere for an adapter that keeps nothing, the file of
// the engine's directory for an adapter with a runtime, and the store of secrets otherwise.
func credentials(adapter engineadapter.Adapter) credentialsPlace {
	switch {
	case !adapter.Credentials:
		return keptNowhere
	case adapter.Runtime:
		return keptInFile
	}
	return keptInStore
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
// in keys, signed in to by signIns, that tells the shipped servers first, reaches the servers and the registry
// through transport and logs to log.
func (c ConnectorsConfig) manager(store connectors.Store, toolStore connectors.ToolStore, keys secrets.Store,
	transport http.RoundTripper, signIns *manager.SignIns, log *slog.Logger,
) (*manager.Manager, error) {
	shipped, err := featured()
	if err != nil {
		return nil, err
	}
	timeout := time.Duration(c.Timeout) * time.Second
	return manager.New(store, toolStore, mcp.New(transport, timeout, int(c.ResultLimit), int64(c.BodyLimit), log),
		connectorsregistry.New(transport, c.RegistryURL, int(c.SearchLimit), timeout), shipped, keys, signIns,
		int(c.ToolsLimit), int(c.TextLimit)), nil
}

// check returns an error that names the variable of the first wrong value.
func (c config) check() error {
	if c.ContextKeepTurns < 0 {
		return fmt.Errorf("DUQ_CONTEXT_KEEP_TURNS: below zero: %d", c.ContextKeepTurns)
	}
	if err := c.ConnectorsConfig.check(); err != nil {
		return err
	}
	return c.PublicConfig.check()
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

// engineConfig returns the configuration the engine adapter of cfg, adapter, gets, with the model of the level
// default; for an adapter with a runtime, it reads where the runtime is, which holds the file of its sign-in.
func (p program) engineConfig(cfg RuntimeConfig, adapter engineadapter.Adapter, log *slog.Logger) (engineadapter.Config, error) {
	table, err := models.Load()
	if err != nil {
		return engineadapter.Config{}, err
	}
	if err := table.Check(registry.Names()); err != nil {
		return engineadapter.Config{}, err
	}
	model := table[models.Default][cfg.Engine]
	if adapter.Setup.URL != "" && !webAddress(cfg.EngineURL) {
		return engineadapter.Config{}, fmt.Errorf("DUQ_ENGINE_URL: not an absolute http or https address: %q", cfg.EngineURL)
	}
	engineCfg := engineadapter.Config{
		Model: model, URL: cfg.EngineURL, Transport: p.open.transport, Log: log,
		Timeout: time.Duration(cfg.EngineTimeout) * time.Second,
	}
	if !adapter.Runtime {
		return engineCfg, nil
	}
	var place RuntimePlace
	if err := environment.Parse(p.env, &place); err != nil {
		return engineadapter.Config{}, err
	}
	if !filepath.IsAbs(place.EngineCommand) {
		return engineadapter.Config{}, fmt.Errorf("DUQ_ENGINE_COMMAND: not an absolute path: %s", place.EngineCommand)
	}
	if !filepath.IsAbs(place.EngineDir) {
		return engineadapter.Config{}, fmt.Errorf("DUQ_ENGINE_DIR: not an absolute path: %s", place.EngineDir)
	}
	engineCfg.Command, engineCfg.Dir, engineCfg.Path = place.EngineCommand, place.EngineDir, place.Path
	if credentials(adapter) == keptInFile {
		engineCfg.Credentials = file.New(place.EngineDir)
	}
	return engineCfg, nil
}

// webAddress reports whether s is an absolute http or https address.
func webAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// core reads the configuration from the environment and runs the core until SIGTERM or SIGINT, logging to the
// standard output.
func (p program) core(ctx context.Context) error {
	log := slog.New(slog.NewJSONHandler(p.out, nil))
	cfg, err := p.coreSetup(log)
	if err != nil {
		return err
	}
	db, store, err := p.openStore(ctx)
	if err != nil {
		return err
	}
	defer db.close()
	s, err := p.server(ctx, cfg, db, store, log)
	if err != nil {
		return err
	}
	return errors.Join(s.run(ctx, addresses{http: cfg.HTTPAddr, nodes: cfg.NodesAddr, public: cfg.Addr}), s.engine.Close())
}

// setup is the core's configuration, read from the environment and checked before anything outside the process is
// opened: its variables, the engine, and the default channel's name and adapter.
type setup struct {
	config
	engine         coreEngine
	channel        string
	channelAdapter channeladapter.Adapter
}

// coreSetup reads the core's configuration from the environment and checks it.
func (p program) coreSetup(log *slog.Logger) (setup, error) {
	var cfg config
	if err := environment.Parse(p.env, &cfg); err != nil {
		return setup{}, err
	}
	if err := cfg.check(); err != nil {
		return setup{}, err
	}
	eng, err := p.readCoreEngine(cfg.Engine, log)
	if err != nil {
		return setup{}, err
	}
	name, adapter, err := p.channelAdapter()
	return setup{config: cfg, engine: eng, channel: name, channelAdapter: adapter}, err
}

// server builds the core of cfg on its database db and the store of secrets in it, store: the default channel, the
// engine, the link of the nodes, the sign-ins and the agent, with the connectors as its tools and commands and the
// engine command.
func (p program) server(ctx context.Context, cfg setup, db database, store secrets.Store, log *slog.Logger) (*server, error) {
	ch, err := defaultChannel(ctx, cfg.channel, cfg.channelAdapter, p.env, store, p.open.transport, log)
	if err != nil {
		return nil, err
	}
	eng, err := p.newEngine(cfg.engine, store)
	if err != nil {
		return nil, err
	}
	s := &server{log: log, db: db, ch: ch, engine: eng, nodes: link.New(store), revision: p.revision, publicURL: cfg.URL}
	s.signIns = manager.NewSignIns(cfg.URL, time.Duration(cfg.Timeout)*time.Second,
		time.Duration(cfg.SignInTimeout)*time.Second, s.tell)
	connected, err := cfg.manager(db.connectors, db.connectorTools, store, p.open.connectors, s.signIns, log)
	if err != nil {
		return nil, errors.Join(err, eng.Close())
	}
	engineCommand := enginecommand.New(cfg.Engine, registry.Names(), func(ctx context.Context, requestID, engine string) error {
		return s.nodes.SwitchEngine(ctx, cfg.NodeName, requestID, engine)
	})
	s.agent, err = agent.New(agent.Parts{
		Log: log, Engine: eng, Gate: approval.NewGate(manager.NewProvider(connected)), Tools: cfg.discover,
		Journal: db.journal, Identity: db.identity, Limits: agent.Limits{Tokens: int64(cfg.ContextLimit), KeepTurns: cfg.ContextKeepTurns},
		Version:        agent.Version{Name: version.Version(), Notes: notesSince},
		DefaultChannel: ch.Name(), Commands: append(connected.Commands(), engineCommand), Channels: []channel.Channel{ch},
	})
	if err != nil {
		return nil, errors.Join(err, eng.Close())
	}
	return s, nil
}

// server is the running core.
type server struct {
	log *slog.Logger
	db  database
	// ch is the default channel, the one channel the core runs.
	ch channel.Channel
	// engine is the engine the agent calls, which the core closes when it stops.
	engine engine.Engine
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
	httpServer, publicServer, linkServer := s.servers(ctx)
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

// servers returns the HTTP server of the health check and of the lookup of a node, the public one, whose requests
// live in ctx, and the server of the link of the nodes.
func (s *server) servers(ctx context.Context) (httpServer, publicServer *http.Server, linkServer *grpc.Server) {
	linkServer = grpc.NewServer()
	nodev1.RegisterLinkServiceServer(linkServer, s.nodes)
	mux := http.NewServeMux()
	mux.Handle("GET /health", api.Health(s.log, s.db.ping, s.revision))
	mux.Handle("GET /nodes/{name}", api.NodeLookup(s.log, s.nodes))
	return s.httpServer(ctx, mux), s.httpServer(ctx, api.Public(s.log, s.publicURL, s.signIns)), linkServer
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
