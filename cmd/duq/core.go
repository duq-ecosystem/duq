package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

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
	credentialsstore "github.com/duq-ecosystem/duq/internal/credentials/store"
	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/engine"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/publicaddress"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/version"
)

// RuntimeConfig is the seconds a step may take: what every engine reads besides its name.
type RuntimeConfig struct {
	EngineTimeout environment.Seconds `env:"DUQ_ENGINE_TIMEOUT,required,notEmpty"`
}

// NamedRuntimeConfig is RuntimeConfig with the name of the engine adapter: what a command that runs the engine
// reads.
type NamedRuntimeConfig struct {
	EngineName
	RuntimeConfig
}

// ProviderPlace is the address of the model provider: what only an adapter without a runtime, which calls one, reads.
type ProviderPlace struct {
	EngineURL environment.WebAddress `env:"DUQ_ENGINE_URL,required,notEmpty"`
}

// EngineName names the engine adapter.
type EngineName struct {
	Engine string `env:"DUQ_ENGINE,required,notEmpty"`
}

// RuntimePlace is where the runtime of an adapter with one is, and the PATH it is started with: what only such an
// adapter reads.
type RuntimePlace struct {
	EngineCommand environment.AbsolutePath `env:"DUQ_ENGINE_COMMAND,required,notEmpty"`
	EngineDir     environment.AbsolutePath `env:"DUQ_ENGINE_DIR,required,notEmpty"`
	Path          string                   `env:"PATH"`
}

// signInPlace is where the sign-in of an engine is kept.
type signInPlace int

const (
	// keptNowhere is the place of an adapter that keeps nothing of its sign-in.
	keptNowhere signInPlace = iota
	// keptInDir is the file of the engine's directory.
	keptInDir
	// keptInStore is the row of the engine in the store of secrets.
	keptInStore
)

// credentials returns where the sign-in of adapter is kept: nowhere for an adapter that keeps nothing, the file of the
// engine's directory for an adapter with a runtime, the store of secrets for any other.
func credentials(adapter engineadapter.Adapter) signInPlace {
	switch {
	case !adapter.Credentials:
		return keptNowhere
	case adapter.Runtime:
		return keptInDir
	}
	return keptInStore
}

// at returns the sign-in kept at the place for the engine named name: in the directory dir, or in store.
func (place signInPlace) at(name, dir string, store secrets.Store) engineadapter.Credentials {
	switch place {
	case keptInDir:
		return dirCredentials{file.New(dir)}
	case keptInStore:
		return credentialsstore.New(store, name)
	case keptNowhere:
	}
	return nil
}

// dirCredentials is the sign-in kept in the file of the engine's directory, whose errors name DUQ_ENGINE_DIR.
type dirCredentials struct{ file *file.Credentials }

func (c dirCredentials) Load(ctx context.Context) (string, bool, error) {
	secret, ok, err := c.file.Load(ctx)
	return secret, ok, dirError(err)
}

func (c dirCredentials) Save(ctx context.Context, secret string) error {
	return dirError(c.file.Save(ctx, secret))
}

func (c dirCredentials) Remove(ctx context.Context) error { return dirError(c.file.Remove(ctx)) }

// dirError names DUQ_ENGINE_DIR in err, an error of the engine's directory.
func dirError(err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", environment.Name(func(c *RuntimePlace) any { return &c.EngineDir }), err)
	}
	return nil
}

type config struct {
	HealthcheckConfig
	NodesAddr        string                  `env:"DUQ_NODES_ADDR,required,notEmpty"`
	NodeName         nodeName                `env:"DUQ_NODE_NAME,required,notEmpty"`
	ContextLimit     environment.Positive    `env:"DUQ_CONTEXT_LIMIT,required,notEmpty"`
	ContextKeepTurns environment.NonNegative `env:"DUQ_CONTEXT_KEEP_TURNS,required,notEmpty"`
	ToolsSearch      environment.Positive    `env:"DUQ_TOOLS_SEARCH_LIMIT,required,notEmpty"`
	ToolsListing     environment.Positive    `env:"DUQ_TOOLS_LISTING_LIMIT,required,notEmpty"`
	EngineName
	ConnectorsConfig
	PublicConfig
}

// PublicConfig is the address the owner's browser reaches Duq at, https://<host> or empty, and the address the core
// serves it on.
type PublicConfig struct {
	URL  publicURL `env:"DUQ_PUBLIC_URL,required"`
	Addr string    `env:"DUQ_PUBLIC_ADDR,required,notEmpty"`
}

// publicURL is a public address, https://<host> without a path; the empty value is never read into it.
type publicURL string

// UnmarshalText reads the address, and refuses one that is not https://<host> without a path.
func (u *publicURL) UnmarshalText(text []byte) error {
	if !publicaddress.Valid(string(text)) {
		return fmt.Errorf("not empty or https://<host> without a path: %q", text)
	}
	*u = publicURL(text)
	return nil
}

// nodeName is the name of a node, of the nodes' pattern.
type nodeName string

// UnmarshalText reads the name, and refuses one outside the nodes' pattern.
func (n *nodeName) UnmarshalText(text []byte) error {
	if !nodes.ValidName(string(text)) {
		return nodes.ErrInvalidName
	}
	*n = nodeName(text)
	return nil
}

// ConnectorsConfig is where the MCP Registry is, how many servers a search of it asks for, the seconds one call of an
// MCP server may take, the seconds a sign-in to one may take, and the bounds of what a server sends: the tools kept
// of it, the bytes of a tool's description and schema, of a call's result, and of one response.
type ConnectorsConfig struct {
	RegistryURL   environment.WebAddress   `env:"DUQ_MCP_REGISTRY_URL,required,notEmpty"`
	SearchLimit   connectorsregistry.Limit `env:"DUQ_CONNECTORS_SEARCH_LIMIT,required,notEmpty"`
	Timeout       environment.Seconds      `env:"DUQ_CONNECTORS_TIMEOUT,required,notEmpty"`
	SignInTimeout environment.Seconds      `env:"DUQ_CONNECTORS_SIGNIN_TIMEOUT,required,notEmpty"`
	ToolsLimit    environment.Positive     `env:"DUQ_CONNECTORS_TOOLS_LIMIT,required,notEmpty"`
	TextLimit     environment.Positive     `env:"DUQ_CONNECTORS_TEXT_LIMIT,required,notEmpty"`
	ResultLimit   environment.Positive     `env:"DUQ_CONNECTORS_RESULT_LIMIT,required,notEmpty"`
	BodyLimit     environment.Positive     `env:"DUQ_CONNECTORS_BODY_LIMIT,required,notEmpty"`
}

// manager returns the manager of the connectors in store, with their tools in toolStore and their keys and sign-ins
// in keys, signed in to by signIns of Duq at the public address publicURL, that tells the shipped servers first,
// reaches the servers and the registry through transport, tells the owner the end of a sign-in by tell and logs to log.
func (c ConnectorsConfig) manager(store connectors.Store, toolStore connectors.ToolStore, keys secrets.Store,
	transport http.RoundTripper, signIns *manager.SignIns, publicURL string, tell func(ctx context.Context, text string),
	log *slog.Logger,
) (*manager.Manager, error) {
	shipped, err := featured()
	if err != nil {
		return nil, err
	}
	timeout := c.Timeout.Duration()
	return manager.New(manager.Dependencies{
		Store: store, ToolStore: toolStore,
		Servers:  mcp.New(transport, timeout, int(c.ResultLimit), int64(c.BodyLimit), log),
		Registry: connectorsregistry.New(transport, string(c.RegistryURL), c.SearchLimit, timeout),
		Featured: shipped, Keys: keys, SignIns: signIns, Tell: tell,
	}, manager.Config{
		PublicURL: publicURL, SignInStart: timeout, SignInTimeout: c.SignInTimeout.Duration(),
		Tools: int(c.ToolsLimit), Text: int(c.TextLimit),
	})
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
		return engineadapter.Adapter{}, fmt.Errorf("%s: %w", environment.Name(func(c *EngineName) any { return &c.Engine }), err)
	}
	return adapter, nil
}

// engineConfig returns the configuration the engine adapter named name, adapter, gets with cfg, with the model of the
// level default; for an adapter with a runtime, it reads where the runtime is, and for one without, where its model
// provider is. Where its sign-in is kept is not set here.
func (p program) engineConfig(name string, cfg RuntimeConfig, adapter engineadapter.Adapter, log *slog.Logger) (engineadapter.Config, error) {
	table, err := models.Load()
	if err != nil {
		return engineadapter.Config{}, err
	}
	if err := table.Check(registry.Names()); err != nil {
		return engineadapter.Config{}, err
	}
	engineCfg := engineadapter.Config{
		Model: table[models.Default][name], Log: log, Timeout: cfg.EngineTimeout.Duration(),
	}
	if !adapter.Runtime {
		var provider ProviderPlace
		if err := environment.Parse(p.env, &provider); err != nil {
			return engineadapter.Config{}, err
		}
		engineCfg.Provider = engineadapter.Provider{URL: string(provider.EngineURL), Transport: p.open.transport}
		return engineCfg, nil
	}
	var place RuntimePlace
	if err := environment.Parse(p.env, &place); err != nil {
		return engineadapter.Config{}, err
	}
	engineCfg.Place = engineadapter.Place{Command: string(place.EngineCommand), Dir: string(place.EngineDir), Path: place.Path}
	return engineCfg, nil
}

// core reads the configuration from the environment and runs the core until SIGTERM or SIGINT, logging to the
// standard output.
func (p program) core(ctx context.Context) error {
	log := slog.New(slog.NewJSONHandler(p.out, nil))
	cfg, err := p.coreSetup(log)
	if err != nil {
		return err
	}
	db, err := p.openStore(ctx)
	if err != nil {
		return err
	}
	defer db.close()
	s, err := p.server(ctx, cfg, db, log)
	if err != nil {
		return err
	}
	return errors.Join(s.run(ctx, p.open.listen, addresses{http: cfg.HTTPAddr, nodes: cfg.NodesAddr, public: cfg.Addr}), s.engine.Close())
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
func (p program) server(ctx context.Context, cfg setup, db database, log *slog.Logger) (*server, error) {
	store := db.secrets
	ch, err := defaultChannel(ctx, cfg.channel, cfg.channelAdapter, p.env, store, log)
	if err != nil {
		return nil, err
	}
	eng, err := cfg.engine.open(p, store)
	if err != nil {
		return nil, err
	}
	s := &server{log: log, db: db, ch: ch, engine: eng, nodes: link.New(store), revision: p.revision, publicURL: string(cfg.URL)}
	s.signIns = manager.NewSignIns(ctx)
	connected, err := cfg.manager(db.connectors, db.connectorTools, store, p.open.connectors, s.signIns, string(cfg.URL), s.tell, log)
	if err != nil {
		return nil, errors.Join(err, eng.Close())
	}
	engineCommand := enginecommand.New(cfg.Engine, registry.Names(), func(ctx context.Context, requestID, engine string) error {
		return s.nodes.SwitchEngine(ctx, string(cfg.NodeName), requestID, engine)
	})
	s.agent, err = agent.New(agent.Parts{
		Log: log, Engine: eng, Gate: approval.NewGate(manager.NewProvider(connected)), Tools: cfg.discover,
		Journal: db.journal, Identity: db.identity, Limits: agent.Limits{Tokens: int64(cfg.ContextLimit), KeepTurns: int(cfg.ContextKeepTurns)},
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
	ch channeladapter.Checked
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

// run checks the channel, listens at the addresses through open, and serves until ctx ends or a part fails.
func (s *server) run(ctx context.Context, open func(ctx context.Context, addr string) (net.Listener, error), addrs addresses) error {
	if err := s.ch.Check(ctx); err != nil {
		return err
	}
	if err := s.agent.Start(ctx); err != nil {
		return err
	}
	listener, nodesListener, publicListener, err := listen(ctx, open, addrs)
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
	linkServer = grpc.NewServer(grpc.StreamInterceptor(s.nodes.Authenticate))
	linkServer.RegisterService(s.nodes.Service())
	return s.httpServer(ctx, api.Core(s.log, s.db.ping, s.revision, s.nodes)), s.httpServer(ctx, api.Public(s.log, s.publicURL, s.signIns)), linkServer
}

// tell sends the owner the text in the default channel, and logs a text it could not send: a sign-in that ends
// has nobody else to tell.
func (s *server) tell(ctx context.Context, text string) {
	if err := s.agent.Tell(ctx, text); err != nil {
		s.log.Error("tell the owner", "error", err)
	}
}

// httpServer returns the HTTP server of the routes, whose requests live in ctx.
func (s *server) httpServer(ctx context.Context, routes http.Handler) *http.Server {
	return &http.Server{ //nolint:gosec // G112: both ports are published on loopback only; the public requests are taken by the edge or the owner's web server in front of the public port.
		Handler:     routes,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
}

// listen listens through open at the addresses for HTTP, for nodes and for the public address. A failure names the
// variable of its address and closes the listeners opened before it.
func listen(ctx context.Context, open func(ctx context.Context, addr string) (net.Listener, error), addrs addresses,
) (listener, nodesListener, publicListener net.Listener, err error) {
	var opened []net.Listener
	for _, at := range []struct{ variable, addr string }{
		{environment.Name(func(c *HealthcheckConfig) any { return &c.HTTPAddr }), addrs.http}, {environment.Name(func(c *config) any { return &c.NodesAddr }), addrs.nodes},
		{environment.Name(func(c *PublicConfig) any { return &c.Addr }), addrs.public},
	} {
		l, err := open(ctx, at.addr)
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
