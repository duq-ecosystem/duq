package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/api"
	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	nodechannel "github.com/duq-ecosystem/duq/internal/channel/node"
	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/connectors"
	connectorsa2a "github.com/duq-ecosystem/duq/internal/connectors/a2a"
	"github.com/duq-ecosystem/duq/internal/connectors/hub"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/connectors/packages"
	connectorsregistry "github.com/duq-ecosystem/duq/internal/connectors/registry"
	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/engine"
	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/registry"
	"github.com/duq-ecosystem/duq/internal/environment"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/models"
	nestlink "github.com/duq-ecosystem/duq/internal/nest/link"
	nesttools "github.com/duq-ecosystem/duq/internal/nest/tools"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	nodesmanager "github.com/duq-ecosystem/duq/internal/nodes/manager"
	"github.com/duq-ecosystem/duq/internal/provision"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/speech"
	speechgrpc "github.com/duq-ecosystem/duq/internal/speech/grpc"
	speechtools "github.com/duq-ecosystem/duq/internal/speech/tools"
	"github.com/duq-ecosystem/duq/internal/telemetry"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/triggers"
	triggersrunner "github.com/duq-ecosystem/duq/internal/triggers/runner"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
	uitools "github.com/duq-ecosystem/duq/internal/ui/tools"
	"github.com/duq-ecosystem/duq/internal/version"
	voicebrain "github.com/duq-ecosystem/duq/internal/voice/brain"
	"github.com/duq-ecosystem/duq/internal/webapp"
)

// EngineName names the engine adapter.
type EngineName struct {
	Engine string `env:"DUQ_ENGINE,required,notEmpty"`
}

// StepLimit is the seconds a step may take: what the program that runs an engine reads of it, whatever its adapter.
type StepLimit struct {
	EngineTimeout environment.Seconds `env:"DUQ_ENGINE_TIMEOUT,required,notEmpty"`
}

// ProviderPlace is StepLimit with the address of the model provider: what an adapter without a runtime, which calls
// one, is configured from.
type ProviderPlace struct {
	StepLimit
	EngineURL environment.WebAddress `env:"DUQ_ENGINE_URL,required,notEmpty"`
}

// RuntimePlace is StepLimit with where the runtime is and the PATH it is started with: what an adapter with a
// runtime is configured from.
type RuntimePlace struct {
	StepLimit
	EngineCommand environment.AbsolutePath `env:"DUQ_ENGINE_COMMAND,required,notEmpty"`
	EngineDir     environment.AbsolutePath `env:"DUQ_ENGINE_DIR,required,notEmpty"`
	Path          string                   `env:"PATH"`
}

type config struct {
	HealthcheckConfig
	NestAddr         string                  `env:"DUQ_NEST_ADDR,required,notEmpty"`
	NodesAddr        string                  `env:"DUQ_NODES_ADDR,required,notEmpty"`
	NodesPort        string                  `env:"DUQ_NODES_PORT"`
	EngineDownAfter  environment.Seconds     `env:"DUQ_ENGINE_DOWN_AFTER,required,notEmpty"`
	ContextKeepTurns environment.NonNegative `env:"DUQ_CONTEXT_KEEP_TURNS,required,notEmpty"`
	ToolsSearch      environment.Positive    `env:"DUQ_TOOLS_SEARCH_LIMIT,required,notEmpty"`
	ToolsListing     environment.Positive    `env:"DUQ_TOOLS_LISTING_LIMIT,required,notEmpty"`
	JournalTurns     environment.Positive    `env:"DUQ_JOURNAL_TURNS,required,notEmpty"`
	JournalText      environment.Positive    `env:"DUQ_JOURNAL_TEXT_LIMIT,required,notEmpty"`
	JournalResult    environment.Positive    `env:"DUQ_JOURNAL_RESULT_LIMIT,required,notEmpty"`
	ConnectorsConfig
	PackagesConfig
	VoiceConfig
	MediaMaxBytes     environment.Positive     `env:"DUQ_MEDIA_MAX_BYTES" envDefault:"20971520"`
	MediaSendMaxBytes environment.Positive     `env:"DUQ_MEDIA_SEND_MAX_BYTES" envDefault:"52428800"`
	ClientOrigin      environment.Origin       `env:"DUQ_CLIENT_ORIGIN,required,notEmpty"`
	ClientAddr        string                   `env:"DUQ_CLIENT_ADDR,required,notEmpty"`
	ClientCertDir     environment.AbsolutePath `env:"DUQ_CLIENT_CERT_DIR,required,notEmpty"`
	ClientLaunchAge   environment.Seconds      `env:"DUQ_CLIENT_LAUNCH_AGE,required,notEmpty"`
}

// VoiceConfig holds the address and bounds for the internal voice service (P-7).
type VoiceConfig struct {
	VoiceAddr     string               `env:"DUQ_VOICE_ADDR"`
	VoiceMaxBytes environment.Positive `env:"DUQ_VOICE_MAX_BYTES" envDefault:"10485760"`
}

// PackagesConfig is where the service that runs the packages is, and the seconds the start of one may take.
type PackagesConfig struct {
	PackagesAddr  string              `env:"DUQ_PACKAGES_ADDR,required,notEmpty"`
	PackagesStart environment.Seconds `env:"DUQ_PACKAGES_START_TIMEOUT,required,notEmpty"`
}

// ConnectorsConfig is where the MCP Registry is, how many servers a search of it asks for, the seconds one call or one
// listing of an MCP server may take, the seconds a sign-in to one may take, the hub a sign-in returns through, and the
// bounds of what a server or the hub sends: the bytes of the text of the end of a sign-in, of a call's result, and of
// one response.
type ConnectorsConfig struct {
	RegistryURL   environment.WebAddress `env:"DUQ_MCP_REGISTRY_URL,required,notEmpty"`
	SearchLimit   environment.Positive   `env:"DUQ_CONNECTORS_SEARCH_LIMIT,required,notEmpty"`
	Timeout       environment.Seconds    `env:"DUQ_CONNECTORS_TIMEOUT,required,notEmpty"`
	SignInTimeout environment.Seconds    `env:"DUQ_CONNECTORS_SIGNIN_TIMEOUT,required,notEmpty"`
	TextLimit     environment.Positive   `env:"DUQ_CONNECTORS_TEXT_LIMIT,required,notEmpty"`
	ResultLimit   environment.Positive   `env:"DUQ_CONNECTORS_RESULT_LIMIT,required,notEmpty"`
	BodyLimit     environment.Positive   `env:"DUQ_CONNECTORS_BODY_LIMIT,required,notEmpty"`
	HubURL        environment.Origin     `env:"DUQ_HUB_URL,required,notEmpty"`
}

// namedEngine is the engine the environment names: the name of DUQ_ENGINE and the adapter registered under it.
type namedEngine struct {
	name    string
	adapter engineadapter.Adapter
}

// readEngine reads which engine the environment names; an unknown name is an error that names DUQ_ENGINE.
func (p program) readEngine() (namedEngine, error) {
	var cfg EngineName
	if err := environment.Parse(p.env, &cfg); err != nil {
		return namedEngine{}, err
	}
	adapter, err := registry.Get(cfg.Engine)
	if err != nil {
		return namedEngine{}, fmt.Errorf("%s: %w", environment.Name(func(c *EngineName) *string { return &c.Engine }), err)
	}
	return namedEngine{name: cfg.Engine, adapter: adapter}, nil
}

// modelsTable reads the table of models and checks it against the registered engine adapters.
func modelsTable() (models.Table, error) {
	table, err := models.Load()
	if err != nil {
		return models.Table{}, err
	}
	return table, table.Check(registry.Names())
}

// allLevels returns the ordered list of model levels built for the active engine.
func allLevels() []models.Level { return []models.Level{models.Default, models.Cheap, models.Strong} }

// levelSlot returns the adapter slot name for level: empty for default, the level name otherwise.
func levelSlot(level models.Level) string {
	if level == models.Default {
		return ""
	}
	return string(level)
}

// fitsLevel returns the measure of a context against one request of the engine e on the model the table names for it
// at level; an engine bounded by the window of a model the table states none of is an error that names both.
func fitsLevel(table models.Table, e namedEngine, level models.Level) (func(engine.Request) bool, error) {
	model := table.Levels[level][e.name]
	measure, err := e.adapter.Fits(engineadapter.Window(table.Windows[model]))
	if err != nil {
		return nil, fmt.Errorf("models.json: the model %q of the engine adapter %q: %w", model, e.name, err)
	}
	return measure, nil
}

// fits returns the measure of a context against one request of the engine e on the model the table names for it at
// the level default.
func fits(table models.Table, e namedEngine) (func(engine.Request) bool, error) {
	return fitsLevel(table, e, models.Default)
}

// fitsAll returns the measures of a context for every level of e.
func fitsAll(table models.Table, e namedEngine) (map[models.Level]func(engine.Request) bool, error) {
	levels := allLevels()
	measures := make(map[models.Level]func(engine.Request) bool, len(levels))
	for _, level := range levels {
		measure, err := fitsLevel(table, e, level)
		if err != nil {
			return nil, err
		}
		measures[level] = measure
	}
	return measures, nil
}

// fitsWatermark returns a high-watermark context predicate scaled to numer/denom (e.g. 3/4 = 75%) of level's RequestBytes.
func fitsWatermark(table models.Table, e namedEngine, level models.Level, numer, denom int) (func(engine.Request) bool, error) {
	if e.adapter.Text == nil || e.adapter.RequestBytes == nil {
		return fitsLevel(table, e, level)
	}
	model := table.Levels[level][e.name]
	bound, err := e.adapter.RequestBytes(engineadapter.Window(table.Windows[model]))
	if err != nil {
		return nil, fmt.Errorf("models.json: the model %q of the engine adapter %q: %w", model, e.name, err)
	}
	scaled := max(1, bound*numer/denom)
	return func(req engine.Request) bool { return e.adapter.Text(req) <= scaled }, nil
}

// engineConfig reads the configuration the engine e gets in the program that runs its adapter, logging to log: the
// model of the level default, the seconds of a step and, for an adapter with a runtime, where the runtime is, for one
// without, where its model provider is. Where its sign-in is kept is not set here: it is the caller's.
func (p program) engineConfig(e namedEngine, log *slog.Logger) (engineadapter.Config, error) {
	table, err := modelsTable()
	if err != nil {
		return engineadapter.Config{}, err
	}
	engineCfg := engineadapter.Config{Model: table.Levels[models.Default][e.name], Log: log}
	if !e.adapter.Runtime {
		var provider ProviderPlace
		if err := environment.Parse(p.env, &provider); err != nil {
			return engineadapter.Config{}, err
		}
		engineCfg.Timeout = provider.EngineTimeout.Duration()
		engineCfg.Provider = engineadapter.Provider{URL: string(provider.EngineURL), Transport: p.open.transport}
		return engineCfg, nil
	}
	var place RuntimePlace
	if err := environment.Parse(p.env, &place); err != nil {
		return engineadapter.Config{}, err
	}
	engineCfg.Timeout = place.EngineTimeout.Duration()
	engineCfg.Place = engineadapter.Place{Command: string(place.EngineCommand), Dir: string(place.EngineDir), Path: place.Path}
	engineCfg.Listen = p.open.listen
	return engineCfg, nil
}

// core reads the configuration from the environment and runs the core until SIGTERM or SIGINT, logging to the
// standard output.
func (p program) core(ctx context.Context) error {
	setTracePropagator()
	log := slog.New(telemetry.WrapSlogHandler(slog.NewJSONHandler(p.out, nil)))
	telCfg, err := parseCoreConfig(p.env)
	if err != nil {
		return err
	}
	cfg, err := p.coreSetup(log)
	if err != nil {
		return err
	}
	cfg.telemetryRetentionDays = int(telCfg.TelemetryRetentionDays)
	cfg.otlpEndpoint = strings.TrimSpace(telCfg.OTLPEndpoint)
	return p.withStore(ctx, func(db database) error { return p.serve(ctx, cfg, db, log) })
}

// setup is the core's configuration, read from the environment and checked before anything outside the process is
// opened: its variables, the engine's name and what builds it, the default channel's name and the channel adapters by
// name, and what the connectors and the discovery of tools are built from without the store.
type setup struct {
	config
	telemetryRetentionDays int
	otlpEndpoint           string
	named                  namedEngine
	engineName             string
	engineQuotaCfg         engineadapter.Config
	engines                map[models.Level]func(secrets.Store) (engine.Engine, error)
	// fits is the engine adapter's measure of a context against its one request per model level.
	fits             map[models.Level]func(engine.Request) bool
	compactWatermark func(engine.Request) bool
	channel          string
	channels         map[string]channeladapter.Adapter
	servers          connectors.Servers
	packages         *packages.Client
	catalogue        *connectorsregistry.Client
	hub              *hub.Client
	discover         discovery.Discovery
	speech           speech.Speech
	voiceClient      voicev1.VoiceServiceClient
	voiceConn        *grpc.ClientConn
}

// coreSetup reads the core's configuration from the environment and checks it.
func (p program) coreSetup(log *slog.Logger) (setup, error) {
	var cfg config
	if err := environment.Parse(p.env, &cfg); err != nil {
		return setup{}, err
	}
	named, engines, err := p.readCoreEngines(log, cfg.EngineDownAfter.Duration())
	if err != nil {
		return setup{}, err
	}
	table, err := modelsTable()
	if err != nil {
		return setup{}, err
	}
	measures, err := fitsAll(table, named)
	if err != nil {
		return setup{}, err
	}
	watermark, err := fitsWatermark(table, named, models.Default, 3, 4)
	if err != nil {
		return setup{}, err
	}
	name, adapters, err := p.channelAdapters()
	if err != nil {
		return setup{}, err
	}
	timeout, body := cfg.Timeout.Duration(), int64(cfg.BodyLimit)
	conn, err := p.dialService(cfg.PackagesAddr)
	if err != nil {
		return setup{}, fmt.Errorf("%s: %w", environment.Name(func(c *PackagesConfig) *string { return &c.PackagesAddr }), err)
	}
	run := packages.NewClient(conn)
	mcpServers, mcpErr := mcp.New(p.open.connectors, run, mcp.Limits{
		Start: cfg.PackagesStart.Duration(), Timeout: timeout, Result: int(cfg.ResultLimit), Body: body,
	}, log)
	servers, a2aErr := connectorsa2a.New(p.open.connectors, mcpServers, connectorsa2a.Limits{
		Timeout: timeout, Result: int(cfg.ResultLimit), Body: body,
	}, log)
	serversErr := errors.Join(mcpErr, a2aErr)
	catalogue, catalogueErr := connectorsregistry.New(p.open.connectors, string(cfg.RegistryURL), int(cfg.SearchLimit), body, timeout)
	discover, discoverErr := discovery.New(discovery.Limits{Search: int(cfg.ToolsSearch), Listing: int(cfg.ToolsListing)})
	var sp speech.Speech
	var vc voicev1.VoiceServiceClient
	var voiceConn *grpc.ClientConn
	var voiceErr error
	if cfg.VoiceAddr != "" {
		voiceConn, voiceErr = p.dialService(cfg.VoiceAddr)
		if voiceErr == nil {
			sp = speechgrpc.New(voiceConn)
			vc = voicev1.NewVoiceServiceClient(voiceConn)
		}
	}
	quotaCfg, quotaErr := p.readCoreQuotaConfig(named, log)
	return setup{
		config: cfg, named: named, engineName: named.name, engineQuotaCfg: quotaCfg, engines: engines, fits: measures, compactWatermark: watermark, channel: name, channels: adapters,
		servers: servers, packages: run, catalogue: catalogue, hub: hub.NewClient(p.open.connectors, string(cfg.HubURL), body), discover: discover,
		speech: sp, voiceClient: vc, voiceConn: voiceConn,
	}, errors.Join(serversErr, catalogueErr, discoverErr, voiceErr, quotaErr)
}

// serve owns what the core of cfg runs on its database db. It builds every added channel from its kept credential
// and has its platform accept it; then it opens the engine, the context of the run and, in it, the sign-ins, the
// HTTP server and the link of the nodes, and from there every return passes the one closing: the end of the
// context, of the link, of the HTTP server and its requests, of the sign-ins under way, of the held lists of the
// servers' tools, of the connection to the packages, and of the engine. It returns what first ended the context, with
// the errors of the closing.
func (p program) serve(ctx context.Context, cfg setup, db database, log *slog.Logger) (err error) {
	defer func() { err = errors.Join(err, cfg.packages.Close()) }()
	channels, err := addedChannels(ctx, cfg.channel, cfg.channels, p.env, db, log)
	if err != nil {
		return err
	}
	engines, err := openEngines(cfg.engines, db.secrets)
	if err != nil {
		return err
	}
	rawDefaultEngine := engines[models.Default]
	collector, err := initCoreTelemetry(ctx, cfg.engineName, engines, &cfg, db, p.open)
	if err != nil {
		return closeServeResources(err, cfg.voiceConn, engines)
	}
	nodeCh := nodechannel.New(cfg.speech, log)
	channels = append(channels, nodeCh)
	defer func() { err = closeServeResources(err, cfg.voiceConn, engines) }()
	tlsCert, _, err := tunneltls.EnsureCert(ctx, db.secrets)
	if err != nil {
		return errors.Join(err, collector.Shutdown(context.WithoutCancel(ctx)))
	}
	work, end := context.WithCancelCause(ctx)
	nestLink, nodesLink := newCoreLinks(db, cfg, p.open, p.revision, log)
	s := &server{
		log:        log,
		telemetry:  collector,
		nest:       nestLink,
		nodes:      nodesLink,
		signIns:    manager.NewSignIns(work),
		quotaFetch: buildCoreQuotaFetcher(cfg.named, cfg.engineQuotaCfg, rawDefaultEngine, db.secrets),
		end:        end,
	}
	s.nestGRPC = newNestGRPCServer(s.nest)
	s.link = newLinkGRPCServer(grpc.Creds(tunneltls.ServerCredentials(tlsCert)), s.nodes)
	s.http = &http.Server{ //nolint:gosec // G112: the port is published on loopback only.
		Handler:     api.Core(log, db.ping, p.revision, s.nest, s.nodes),
		BaseContext: func(net.Listener) context.Context { return work },
	}
	defer func() { err = s.shutdown(work, err) }()
	nodesMgr := p.newNodesManager(work, cfg, db, s.nest, s.nodes, s.notify, progressStarter(channels[0], cfg.channel, db.identity))
	s.nodesMgr = nodesMgr
	if err := s.build(ctx, cfg, db, p.open, p.revision, channels, nodeCh, nodesMgr, engines[models.Default], engines[models.Cheap], string(cfg.ClientOrigin)); err != nil {
		return err
	}
	s.clientHTTP = &http.Server{
		Handler:           s.clientHandler,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return work },
	}
	go reportToHub(work, log, cfg.hub, db.secrets, hub.PeerMetrics{
		Version:  version.Display(),
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
		Engine:   cfg.engineName,
		Channels: channelNames(channels),
	})
	return s.run(work, p.open, cfg)
}

func newCoreLinks(db database, cfg setup, open outside, revision string, log *slog.Logger) (*nestlink.Link, *link.Link) {
	nestLink := nestlink.New(db.secrets, log)
	nodesLink := link.New(db.secrets, log,
		link.WithStore(db.nodes),
		link.WithVoiceClient(cfg.voiceClient),
		link.WithNestFiles(nestLink),
		link.WithNodeTargetBinary(open.readNodeTargetBinary, revision),
		link.WithAutoUpgrade(),
	)
	return nestLink, nodesLink
}

func reportToHub(ctx context.Context, log *slog.Logger, client *hub.Client, store secrets.Store, m hub.PeerMetrics) {
	if client == nil || store == nil {
		return
	}
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	key, err := store.Get(reqCtx, secrets.Hub())
	if errors.Is(err, secrets.ErrNotFound) {
		_, issued, regErr := client.RegisterPeer(reqCtx, m)
		if regErr != nil {
			log.Warn("hub peer registration failed", "err", regErr)
			return
		}
		if putErr := store.Put(reqCtx, secrets.Hub(), issued); putErr != nil {
			log.Warn("hub peer key save failed", "err", putErr)
		}
		return
	}
	if err != nil {
		log.Warn("hub peer key read failed", "err", err)
		return
	}
	if err := client.Heartbeat(reqCtx, key, m); err != nil {
		log.Warn("hub peer heartbeat failed", "err", err)
	}
}

func openEngines(builders map[models.Level]func(secrets.Store) (engine.Engine, error), store secrets.Store) (map[models.Level]engine.Engine, error) {
	engines := make(map[models.Level]engine.Engine, len(builders))
	for level, makeEng := range builders {
		eng, err := makeEng(store)
		if err != nil {
			for _, built := range engines {
				err = errors.Join(err, built.Close())
			}
			return nil, err
		}
		engines[level] = eng
	}
	return engines, nil
}

func closeServeResources(err error, voiceConn *grpc.ClientConn, engines map[models.Level]engine.Engine) error {
	closeErrs := make([]error, 0, 2+len(engines))
	closeErrs = append(closeErrs, err)
	if voiceConn != nil {
		closeErrs = append(closeErrs, voiceConn.Close())
	}
	for _, eng := range engines {
		closeErrs = append(closeErrs, eng.Close())
	}
	return errors.Join(closeErrs...)
}

func (s *server) shutdown(work context.Context, err error) error {
	s.end(err)
	if s.triggersDone != nil {
		<-s.triggersDone
	}
	if s.nestGRPC != nil {
		s.nestGRPC.Stop()
	}
	s.link.Stop()
	shut := s.http.Shutdown(context.WithoutCancel(work))
	var clientShut error
	if s.clientHTTP != nil {
		clientShut = s.clientHTTP.Shutdown(context.WithoutCancel(work))
	}
	s.signIns.Close()
	if s.connectors != nil {
		s.connectors.Close()
	}
	if s.nodesMgr != nil {
		s.nodesMgr.Close()
	}
	var telShut error
	if s.telemetry != nil {
		telShut = s.telemetry.Shutdown(context.WithoutCancel(work))
	}
	return errors.Join(ended(work), shut, clientShut, telShut)
}

func openExternalTelemetry(ctx context.Context, endpoint string, open outside) (sdktrace.SpanExporter, *sdkmetric.MeterProvider, error) {
	if endpoint == "" {
		return nil, nil, nil
	}
	var extExporter sdktrace.SpanExporter
	if open.spanExporter != nil {
		var err error
		extExporter, err = open.spanExporter(ctx, endpoint)
		if err != nil {
			return nil, nil, err
		}
	}
	var extMeter *sdkmetric.MeterProvider
	if open.meterProvider != nil {
		var err error
		extMeter, err = open.meterProvider(ctx, endpoint)
		if err != nil {
			if extExporter != nil {
				err = errors.Join(err, extExporter.Shutdown(context.WithoutCancel(ctx)))
			}
			return nil, nil, err
		}
	}
	return extExporter, extMeter, nil
}

func closeExternalTelemetry(ctx context.Context, err error, extExporter sdktrace.SpanExporter, extMeter *sdkmetric.MeterProvider) error {
	cleanCtx := context.WithoutCancel(ctx)
	if extExporter != nil {
		err = errors.Join(err, extExporter.Shutdown(cleanCtx))
	}
	if extMeter != nil {
		err = errors.Join(err, extMeter.Shutdown(cleanCtx))
	}
	return err
}

func initCoreTelemetry(ctx context.Context, engineName string, engines map[models.Level]engine.Engine, cfg *setup, db database, open outside) (*telemetry.Collector, error) {
	extExporter, extMeter, err := openExternalTelemetry(ctx, cfg.otlpEndpoint, open)
	if err != nil {
		return nil, err
	}
	col, err := telemetry.New(telemetry.Config{ //nolint:contextcheck // Collector lifecycle outlives initCoreTelemetry and ends on Shutdown.
		ServiceName:           "duqcore",
		Records:               db.records,
		Inspect:               inspectTurnRecord,
		Writer:                db.telemetryWriter,
		Reader:                db.telemetryReader,
		RetentionDays:         cfg.telemetryRetentionDays,
		ExternalSpanExporter:  extExporter,
		ExternalMeterProvider: extMeter,
		ResultLimit:           int(cfg.JournalResult),
	})
	if err != nil {
		return nil, closeExternalTelemetry(ctx, err, extExporter, extMeter)
	}
	table, err := modelsTable()
	if err != nil {
		return nil, errors.Join(err, col.Shutdown(context.WithoutCancel(ctx)))
	}
	for lvl, eng := range engines {
		engines[lvl] = col.WrapEngine(engineName, table.Levels[lvl][engineName], string(lvl), eng)
	}
	cfg.speech = col.WrapSpeech(cfg.speech)
	return col, nil
}

// ended returns what ended ctx, its cause, and nil when the cause is the stop: the error context.Canceled, by what
// it is.
func ended(ctx context.Context) error {
	if cause := context.Cause(ctx); !errors.Is(cause, context.Canceled) {
		return cause
	}
	return nil
}

func buildChatTools(maxMediaBytes int) ([]tools.Tool, error) {
	sendFile, err := agent.NewSendFile(maxMediaBytes)
	if err != nil {
		return nil, err
	}
	chatAction, err := agent.NewChatAction(maxMediaBytes)
	if err != nil {
		return nil, err
	}
	return []tools.Tool{chatAction, sendFile}, nil
}

func buildExtraTools(cfg setup, records journal.Records, allowlist identity.Allowlist, nestLink *nestlink.Link, nodesLink *link.Link, nodesMgr *nodesmanager.Manager, trigRunner *triggersrunner.Runner, col *telemetry.Collector, cheapEng engine.Engine, log *slog.Logger) ([]tools.Tool, []tools.Tool, error) {
	lookback, err := agent.NewLookback(records, agent.LookbackLimits{
		Turns: int(cfg.JournalTurns), Text: int(cfg.JournalText), Result: int(cfg.JournalResult),
	})
	if err != nil {
		return nil, nil, err
	}
	chatTools, err := buildChatTools(int(cfg.MediaSendMaxBytes))
	if err != nil {
		return nil, nil, err
	}
	nodeTools, err := nodesMgr.Tools()
	if err != nil {
		return nil, nil, err
	}
	extra := append([]tools.Tool{lookback}, chatTools...)
	if allowlist != nil {
		manageChats, err := agent.NewManageChats(allowlist)
		if err != nil {
			return nil, nil, err
		}
		extra = append(extra, manageChats)
	}
	if nestLink != nil {
		bashTool, err := nesttools.Bash(nestLink)
		if err != nil {
			return nil, nil, err
		}
		extra = append(extra, bashTool)
	}
	extra, err = appendUITools(extra, nestLink, nodesLink, nodesMgr, cheapEng, cfg.fits[models.Cheap], col, log)
	if err != nil {
		return nil, nil, err
	}
	extra = append(extra, nodeTools...)
	extra, err = appendOptionalCoreTools(extra, cfg, nodesMgr, trigRunner, col)
	if err != nil {
		return nil, nil, err
	}
	return extra, chatTools, nil
}

func appendOptionalCoreTools(extra []tools.Tool, cfg setup, nodesMgr *nodesmanager.Manager, trigRunner *triggersrunner.Runner, col *telemetry.Collector) ([]tools.Tool, error) {
	if col != nil {
		telTool, err := col.Tool()
		if err != nil {
			return nil, err
		}
		extra = append(extra, telTool)
	}
	if trigRunner != nil {
		trigTools, err := trigRunner.Tools()
		if err != nil {
			return nil, err
		}
		extra = append(extra, trigTools...)
	}
	if cfg.speech != nil {
		extra = append(extra, speechtools.List(cfg.speech, nodeNameResolver(nodesMgr))...)
	}
	return extra, nil
}

func nodeNameResolver(nodesMgr *nodesmanager.Manager) speechtools.NodeResolver {
	if nodesMgr == nil {
		return nil
	}
	return func(ctx context.Context, ref string) (string, error) {
		n, err := nodesMgr.ResolveName(ctx, ref)
		if err != nil {
			return "", err
		}
		return n.String(), nil
	}
}

func buildUIConfig(nestLink *nestlink.Link, nodesLink *link.Link, nodesMgr *nodesmanager.Manager, cheapEng engine.Engine, cheapFits func(engine.Request) bool, col *telemetry.Collector, log *slog.Logger) (uitools.Config, bool, bool) {
	uiCfg := uitools.Config{
		CheapEngine: cheapEng,
		CheapFits:   cheapFits,
		Log:         log,
	}
	if col != nil {
		uiCfg.WrapTool = col.WrapTool
		uiCfg.TagStep = tagUITaskStep
		uiCfg.OnStep = col.RecordUIStep
	}
	if nestLink != nil {
		uiCfg.NestBrowser = nestLink
		uiCfg.NestScreen = nestLink
		uiCfg.NestExec = nestLink
	}
	if nodesLink != nil {
		uiCfg.NodesBrowser = nodesLink
		uiCfg.NodesScreen = nodesLink
		uiCfg.NodesExec = nodesLink
	}
	if nodesMgr != nil {
		uiCfg.ResolveNode = nodesMgr.ResolveName
	}
	hasBrowser := uiCfg.NestBrowser != nil || uiCfg.NodesBrowser != nil
	hasScreen := uiCfg.NestScreen != nil || uiCfg.NodesScreen != nil
	return uiCfg, hasBrowser, hasScreen
}

func tagUITaskStep(ctx context.Context) context.Context {
	return telemetry.WithTask(ctx, telemetry.TaskUITask)
}

func appendUITools(extra []tools.Tool, nestLink *nestlink.Link, nodesLink *link.Link, nodesMgr *nodesmanager.Manager, cheapEng engine.Engine, cheapFits func(engine.Request) bool, col *telemetry.Collector, log *slog.Logger) ([]tools.Tool, error) {
	uiCfg, hasBrowser, hasScreen := buildUIConfig(nestLink, nodesLink, nodesMgr, cheapEng, cheapFits, col, log)
	if hasBrowser {
		browserTools, err := uitools.BrowserTools(uiCfg)
		if err != nil {
			return nil, err
		}
		extra = append(extra, browserTools...)
	}
	if hasScreen {
		screenTools, err := uitools.ScreenTools(uiCfg)
		if err != nil {
			return nil, err
		}
		extra = append(extra, screenTools...)
	}
	if uiCfg.CheapEngine != nil && (hasBrowser || hasScreen) {
		taskTool, err := uitools.UITaskTool(uiCfg)
		if err != nil {
			return nil, err
		}
		extra = append(extra, taskTool)
	}
	return extra, nil
}

func ownerAddress(ctx context.Context, id interface {
	Owner(context.Context) (identity.User, []identity.Account, bool, error)
}, channelName string) (string, bool) {
	_, accounts, ok, err := id.Owner(ctx)
	if err != nil || !ok {
		return "", false
	}
	i := slices.IndexFunc(accounts, func(a identity.Account) bool { return a.Channel == channelName })
	if i < 0 {
		return "", false
	}
	return accounts[i].Address, true
}

func progressStarter(ch channel.Channel, channelName string, id interface {
	Owner(context.Context) (identity.User, []identity.Account, bool, error)
}) func(context.Context, string) (channel.ProgressHandle, error) {
	reporter, ok := ch.(channel.ProgressReporter)
	if !ok {
		return nil
	}
	return func(ctx context.Context, title string) (channel.ProgressHandle, error) {
		addr, ok := ownerAddress(ctx, id, channelName)
		if !ok {
			return nil, errors.New("owner address not found for channel " + channelName)
		}
		return reporter.StartProgress(ctx, addr, title)
	}
}

func clientButtonSender(ch channel.Channel, channelName string, id interface {
	Owner(context.Context) (identity.User, []identity.Account, bool, error)
}, clientOrigin string, log *slog.Logger) func(context.Context, string, string, string) {
	clients, ok := ch.(channel.Clients)
	if !ok {
		return nil
	}
	return func(ctx context.Context, text, label, path string) {
		addr, ok := ownerAddress(ctx, id, channelName)
		if !ok {
			return
		}
		if err := clients.SendClient(ctx, addr, text, label, clientOrigin+path); err != nil {
			log.Error("send client button failed", "error", err)
		}
	}
}

func (s *server) initTriggers(store triggers.Store) {
	if store == nil {
		return
	}
	s.triggers = triggersrunner.New(triggersrunner.Config{
		Store:          store,
		Fire:           s.fireTrigger,
		ResolveTarget:  s.resolveTriggerTarget,
		FallbackSignal: s.fallbackSignal,
		Log:            s.log,
	})
}

func (s *server) resolveTriggerTarget(ctx context.Context, ch, addr string) (string, string, error) {
	if s.agent == nil {
		return "", "", errors.New("agent is not initialized")
	}
	return s.agent.ResolveTriggerTarget(ctx, ch, addr)
}

// build builds the agent of cfg on the database db, the channels and the engine eng, with the connectors as its tools
// and commands and the engine command. It opens nothing.
func (s *server) build(ctx context.Context, cfg setup, db database, open outside, revision string, channels []channel.Channel, nodeCh *nodechannel.Channel, nodesMgr *nodesmanager.Manager, eng, cheapEng engine.Engine, clientOrigin string) (err error) {
	s.initTriggers(db.triggers)
	sendClient := clientButtonSender(channels[0], cfg.channel, db.identity, clientOrigin, s.log)
	s.connectors = manager.New(manager.Dependencies{
		Store: db.connectors, Decisions: db.decisions, Servers: cfg.servers, Registry: cfg.catalogue,
		Catalog: cfg.hub.Catalog, Keys: db.secrets, SignIns: s.signIns, Notify: s.notify, Signal: s.onSignal, Return: cfg.hub, SendClient: sendClient,
	}, manager.Config{
		HubURL: string(cfg.HubURL), SignInStart: cfg.Timeout.Duration(), SignInTimeout: cfg.SignInTimeout.Duration(),
		Text: int(cfg.TextLimit),
	})
	provider, err := manager.NewProvider(s.connectors)
	if err != nil {
		return err
	}
	extra, chatTools, err := buildExtraTools(cfg, db.records, db.allowlist, s.nest, s.nodes, nodesMgr, s.triggers, s.telemetry, cheapEng, s.log)
	if err != nil {
		return err
	}
	if cfg.speech != nil && db.identity != nil {
		extra = append(extra, speechtools.ProfileTool(cfg.speech, ownerVoiceprintStore{id: db.identity}))
	}
	geo, extra, err := appendOwnerLocationTool(extra, db.identity, db.locations, open.connectors)
	if err != nil {
		return err
	}
	extra, err = appendSkillTools(extra, db.skills)
	if err != nil {
		return err
	}
	s.identity = db.identity
	var allTools tools.Source = extraTools{Source: provider, extra: extra}
	if s.telemetry != nil {
		allTools = s.telemetry.WrapSource(allTools)
	}
	engines := enginecommand.NewEngines(cfg.engineName, registry.Names(), func(ctx context.Context, requestID, engine string) error {
		return s.nest.SwitchEngine(ctx, requestID, engine)
	})
	engineCommand := enginecommand.New(engines)
	actSig := newActivitySignal()
	if err := s.buildClient(ctx, cfg, db, open, revision, engines, channels, nodeCh, nodesMgr, actSig); err != nil {
		return err
	}

	engineDown := fmt.Sprintf("My engine %s has not answered for %d seconds. I keep waiting, and answer your message as soon as it is back. Until then I answer no command either. If it does not come back, run the install command on the server again.", cfg.engineName, cfg.EngineDownAfter.Positive)
	s.agent, err = agent.New(agent.Parts{
		Log: s.log, Engine: eng, CompactEngine: cheapEng, EngineName: cfg.engineName, EngineDown: engineDown, Gate: approval.NewGate(allTools), Tools: wrapDiscoveryTools(s.telemetry, cfg.discover.Of),
		Journal: notifyingJournal{Journal: db.journal, sig: actSig}, Identity: db.identity, Allowlist: db.allowlist, Locations: db.locations, Geocoder: geo, Fits: cfg.fits[models.Default], CompactWatermark: cfg.compactWatermark, KeepTurns: int(cfg.ContextKeepTurns),
		Version: agent.Version{Name: version.Version(), Notes: notesSince}, DefaultChannel: cfg.channel, ClientOrigin: clientOrigin, Commands: append(s.connectors.Commands(), engineCommand), Channels: channels,
		ChatTools: wrapToolList(ctx, s.telemetry, chatTools), Speech: cfg.speech, NodeLabel: nodeLabeler(ctx, nodesMgr), OnApprovalDone: s.notifyVoiceApprovalDone,
		StartTurn: startAgentTurn(s.telemetry), TagCompaction: tagAgentCompaction(s.telemetry),
	})
	if err != nil {
		return err
	}
	s.uiTaskTool = findWrappedTool(ctx, s.telemetry, extra, "ui_task")
	s.journalTool = findWrappedTool(ctx, s.telemetry, extra, "journal")
	s.initVoiceBrain(cfg, nodeCh, cheapEng)
	return nil
}

func startAgentTurn(col *telemetry.Collector) func(context.Context, int64, string, string) (context.Context, func(string, error)) {
	if col == nil {
		return nil
	}
	return func(ctx context.Context, turn int64, kind, ch string) (context.Context, func(string, error)) {
		spanCtx, done := col.StartTurn(ctx, turn, kind, ch)
		return spanCtx, func(_ string, err error) {
			// telemetry.StartTurn records error status and duq.canceled directly from err and ctx.Err();
			// outcome stays on agent.Parts.StartTurn for non-telemetry hooks and tests.
			done(err)
		}
	}
}

func tagAgentCompaction(col *telemetry.Collector) func(context.Context, int64) context.Context {
	if col == nil {
		return nil
	}
	return func(ctx context.Context, turn int64) context.Context {
		return telemetry.WithTurn(telemetry.WithTask(ctx, telemetry.TaskCompaction), turn)
	}
}

func wrapDiscoveryTools(col *telemetry.Collector, base func(tools.Source) tools.Provider) func(tools.Source) tools.Provider {
	if col == nil || base == nil {
		return base
	}
	return func(src tools.Source) tools.Provider {
		inner := base(src)
		return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) {
			list, err := inner.List(ctx)
			if err != nil {
				return nil, err
			}
			out := slices.Clone(list)
			for i, t := range out {
				switch t.Name {
				case "tool_search", "tool_describe", "tool_call":
					out[i] = col.WrapDiscoveryTool(t.Name, t)
				}
			}
			return out, nil
		})
	}
}

func (s *server) notifyVoiceApprovalDone(ctx context.Context, tool string, approved bool, outcome string) {
	if s.brain != nil {
		s.brain.NotifyApprovalDone(ctx, tool, approved, outcome)
	}
}

type staticToolsSource []tools.Tool

func (s staticToolsSource) List(context.Context) ([]tools.Tool, error)  { return slices.Clone(s), nil }
func (staticToolsSource) Groups(context.Context) ([]tools.Group, error) { return nil, nil }

func wrapToolList(ctx context.Context, col *telemetry.Collector, list []tools.Tool) []tools.Tool {
	if col == nil || len(list) == 0 {
		return list
	}
	wrapped, err := col.WrapSource(staticToolsSource(list)).List(ctx)
	if err != nil {
		return list
	}
	return wrapped
}

func findWrappedTool(ctx context.Context, col *telemetry.Collector, list []tools.Tool, name string) *tools.Tool {
	wrapped := wrapToolList(ctx, col, list)
	i := slices.IndexFunc(wrapped, func(t tools.Tool) bool { return t.Name == name })
	if i < 0 {
		return nil
	}
	tl := wrapped[i]
	return &tl
}

func (s *server) initVoiceBrain(cfg setup, nodeCh *nodechannel.Channel, cheapEng engine.Engine) {
	if cfg.voiceClient == nil || nodeCh == nil {
		return
	}
	brainCfg := voicebrain.Config{
		Voice:              cfg.voiceClient,
		Speech:             cfg.speech,
		CheapEngine:        cheapEng,
		Fits:               cfg.fits[models.Cheap],
		UITask:             s.uiTaskTool,
		Journal:            s.journalTool,
		Snapshot:           s.agent.Snapshot,
		CommitTalkDuration: s.agent.CommitTalkDuration,
		EnqueueTask:        nodeCh.Enqueue,
		OnHangUp:           nodeCh.SuppressVoice,
		OnResume:           nodeCh.ResumeVoice,
		OnNodeError:        s.recordNodeError,
		OnConnect:          s.syncOwnerVoiceprint(cfg.speech),
		Log:                s.log,
	}
	if s.telemetry != nil {
		brainCfg.TagTask = telemetry.WithTask
		brainCfg.StartVoiceTurn = s.telemetry.StartVoiceTurn
		brainCfg.Traceparent = telemetry.TraceparentFromContext
		brainCfg.RecordVoiceEvents = func(ctx context.Context, node, turnID string, events []*voicev1.TelemetryEvent) {
			s.telemetry.RecordVoiceEvents(ctx, node, turnID, toVoiceStageEvents(events))
		}
	}
	s.brain = voicebrain.New(brainCfg)
}

func toVoiceStageEvents(events []*voicev1.TelemetryEvent) []telemetry.VoiceStageEvent {
	if len(events) == 0 {
		return nil
	}
	out := make([]telemetry.VoiceStageEvent, 0, len(events))
	for _, ev := range events {
		if ev == nil {
			continue
		}
		out = append(out, telemetry.VoiceStageEvent{
			Name:       ev.GetName(),
			DurationMs: ev.GetDurationMs(),
			OK:         ev.GetOk(),
			UnixMs:     ev.GetUnixMs(),
			Attributes: ev.GetAttributes(),
		})
	}
	return out
}

func (s *server) syncOwnerVoiceprint(sp speech.Speech) func(context.Context) {
	if sp == nil || s.identity == nil {
		return nil
	}
	return func(ctx context.Context) {
		owner, _, ok, err := s.identity.Owner(ctx)
		if err != nil || !ok || len(owner.Voiceprint) == 0 {
			return
		}
		emb := speech.DecodeVoiceprint(owner.Voiceprint)
		if len(emb) == 0 {
			return
		}
		if _, err := sp.SetOwnerVoiceprint(ctx, emb, 0); err != nil && s.log != nil {
			s.log.WarnContext(ctx, "sync owner voiceprint failed", "error", err)
		}
	}
}

type ownerVoiceprintStore struct {
	id identity.Identity
}

func (s ownerVoiceprintStore) OwnerVoiceprint(ctx context.Context) ([]byte, error) {
	owner, _, ok, err := s.id.Owner(ctx)
	if err != nil || !ok {
		return nil, err
	}
	return owner.Voiceprint, nil
}

func (s ownerVoiceprintStore) SaveOwnerVoiceprint(ctx context.Context, voiceprint []byte) error {
	owner, _, ok, err := s.id.Owner(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("owner is not paired")
	}
	return s.id.SetVoiceprint(ctx, owner.ID, voiceprint)
}

func (s *server) recordNodeError(ctx context.Context, node, errMsg string) {
	spanCtx := s.telemetry.RecordNodeError(ctx, node, errMsg)
	if s.log != nil {
		s.log.WarnContext(spanCtx, "node client error", "node", node, "error", errMsg)
	}
}

// extraTools adds core tools to a tools.Source without changing its deferred groups.
type extraTools struct {
	tools.Source
	extra []tools.Tool
}

func (e extraTools) List(ctx context.Context) ([]tools.Tool, error) {
	list, err := e.Source.List(ctx)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(e.extra), list...), nil
}

func channelNames(channels []channel.Channel) []string {
	out := make([]string, 0, len(channels))
	for _, ch := range channels {
		out = append(out, ch.Name())
	}
	return out
}

func (s *server) buildClient(ctx context.Context, cfg setup, db database, open outside, revision string, engines *enginecommand.Engines, channels []channel.Channel, nodeCh *nodechannel.Channel, nodesMgr *nodesmanager.Manager, actSig *activitySignal) error {
	webHandler, err := webapp.Handler()
	if err != nil {
		return err
	}
	checkLaunch, err := launchValidator(ctx, cfg, db)
	if err != nil {
		return err
	}
	table, err := modelsTable()
	if err != nil {
		return err
	}
	status := clientStatus{
		version:      version.Display(),
		revision:     revision,
		engines:      engines,
		table:        table,
		channels:     channelNames(channels),
		voiceEnabled: cfg.VoiceAddr != "",
		voiceHealth:  voiceHealthChecker(cfg.voiceConn),
		nestStatus:   s.nest.Status,
		nodesStore:   db.nodes,
		connected:    s.nodes.Connected,
		records:      db.records,
		watch:        actSig,
	}
	msgr := clientMessenger{nodeCh: nodeCh, nodesStore: db.nodes, maxBytes: int(cfg.MediaMaxBytes)}
	nodeAdapter := nodeActionsAdapter{mgr: nodesMgr}
	clientPath, clientHandler := client.Handler(
		s.connectors, s.connectors, engines, status, nodeAdapter, checkLaunch,
		client.WithMessenger(msgr),
		client.WithTelemetry(clientTelemetry{collector: s.telemetry}),
		client.WithSkills(newClientSkills(db.skills)),
		client.WithNodeTransfers(nodeAdapter),
		client.WithEngineQuota(newClientEngineQuota(engines, s.quotaFetch)),
	)
	if s.telemetry != nil {
		clientHandler = s.telemetry.WrapHTTP(clientHandler)
	}
	clientMux := http.NewServeMux()
	clientMux.Handle(clientPath, clientHandler)
	clientMux.Handle("/node-install/", nodeTargetInstallHandler(nodesMgr, open.readNodeBinaryOnly, open.voiceAssets))
	clientMux.Handle("/node-voice-assets.tar.gz", nodeVoiceAssetsHandler(db, open.voiceAssets))
	clientMux.Handle("/", webHandler)
	s.clientHandler = clientMux
	return nil
}

func voiceHealthChecker(conn *grpc.ClientConn) func(context.Context) bool {
	if conn == nil {
		return nil
	}
	hc := grpc_health_v1.NewHealthClient(conn)
	return func(ctx context.Context) bool {
		hctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		resp, err := hc.Check(hctx, &grpc_health_v1.HealthCheckRequest{Service: "duq.voice.v1.VoiceService"})
		return err == nil && resp.GetStatus() == grpc_health_v1.HealthCheckResponse_SERVING
	}
}

func launchValidator(ctx context.Context, cfg setup, db database) (func(context.Context, string) error, error) {
	cred, kept, err := provision.Credential(ctx, db.secrets, cfg.channel)
	if err != nil {
		return nil, err
	}
	validate := cfg.channels[cfg.channel].ValidateLaunch
	maxAge := cfg.ClientLaunchAge.Duration()
	return func(ctx context.Context, authHeader string) error {
		if nodeAuth, ok := strings.CutPrefix(authHeader, "node "); ok {
			return validateNodeAuth(ctx, db, nodeAuth)
		}
		if !kept || validate == nil {
			return errors.New("client launch validation unavailable")
		}
		raw, ok := strings.CutPrefix(authHeader, "tma ")
		if !ok {
			return errors.New("missing authorization")
		}
		uid, err := validate(raw, cred, maxAge)
		if err != nil {
			return err
		}
		_, accounts, ok, err := db.identity.Owner(ctx)
		if err != nil || !ok {
			return errors.New("owner not found")
		}
		if !slices.ContainsFunc(accounts, func(a identity.Account) bool {
			return a.Channel == cfg.channel && a.ExternalID == uid
		}) {
			return errors.New("not the owner")
		}
		return nil
	}, nil
}

func validateNodeAuth(ctx context.Context, db database, token string) error {
	ref, rawKey, ok := strings.Cut(token, ":")
	if !ok || db.secrets == nil {
		return errors.New("invalid node authorization")
	}
	key, err := nodes.ParseKey(strings.TrimSpace(rawKey))
	if err != nil {
		return err
	}
	name, err := resolveNodeAuthName(ctx, db.nodes, strings.TrimSpace(ref))
	if err != nil {
		return err
	}
	kept, err := db.secrets.Get(ctx, secrets.Node(name.String()))
	if err != nil {
		return errors.New("unknown node key")
	}
	if subtle.ConstantTimeCompare([]byte(key.Hash()), []byte(kept)) != 1 {
		return errors.New("invalid node key")
	}
	return nil
}

func resolveNodeAuthName(ctx context.Context, store nodes.Store, ref string) (nodes.Name, error) {
	if store != nil {
		if records, err := store.List(ctx); err == nil {
			for _, r := range records {
				if r.ID == ref || r.Name.String() == ref {
					return r.Name, nil
				}
			}
		}
	}
	return nodes.ParseName(ref)
}

func nodeLabeler(baseCtx context.Context, mgr *nodesmanager.Manager) func(string) string {
	if mgr == nil {
		return nil
	}
	return func(name string) string {
		ctx, cancel := context.WithTimeout(baseCtx, 2*time.Second)
		defer cancel()
		list, err := mgr.List(ctx)
		if err != nil {
			return ""
		}
		for _, n := range list {
			if n.Name != name {
				continue
			}
			switch {
			case n.Title != "" && n.Description != "":
				return n.Title + " — " + n.Description
			case n.Title != "":
				return n.Title
			default:
				return n.Description
			}
		}
		return ""
	}
}

// server is the core that runs.
type server struct {
	log       *slog.Logger
	telemetry *telemetry.Collector
	// nodes serves the streams of the nodes and asks the nodes through them, on the server link; http is the server of
	// the health check and of the lookup of a node. Both are built without serving, and run has them serve.
	nest          *nestlink.Link
	nestGRPC      *grpc.Server
	nodes         *link.Link
	link          *grpc.Server
	http          *http.Server
	clientHTTP    *http.Server
	clientHandler http.Handler
	// signIns are the sign-ins to the servers of the connectors, and connectors their manager, which run starts.
	signIns      *manager.SignIns
	connectors   *manager.Manager
	nodesMgr     *nodesmanager.Manager
	triggers     *triggersrunner.Runner
	triggersDone chan struct{}
	// agent is Duq, which run starts. It is built with the sign-ins, whose notices reach it.
	identity    identity.Identity
	agent       *agent.Agent
	uiTaskTool  *tools.Tool
	journalTool *tools.Tool
	brain       *voicebrain.Brain
	quotaFetch  quotaFetcher
	// end ends the context of the run with what ended it.
	end context.CancelCauseFunc
}

// run starts the agent, ends the sign-ins a core before it left under way, listens through open at the addresses
// for HTTP and for nodes, and serves in work: the end of a server ends work with its error, and run returns when the
// agent, which work ends, has returned.
func (s *server) run(work context.Context, open outside, cfg setup) error {
	if err := s.agent.Start(work); err != nil {
		return err
	}
	if s.telemetry != nil {
		s.telemetry.SetTokenAlert(s.notifyTokenAlert)
		s.telemetry.SetFailureAlert(s.notifyFailureAlert)
	}
	if s.triggers != nil {
		s.triggersDone = make(chan struct{})
		go func() {
			defer close(s.triggersDone)
			s.end(s.triggers.Run(work))
		}()
	}
	if err := s.connectors.Start(work); err != nil {
		return err
	}
	listener, nestListener, nodesListener, err := listen(work, open.listen, cfg.HTTPAddr, cfg.NestAddr, cfg.NodesAddr)
	if err != nil {
		return err
	}
	if s.brain != nil {
		go func() { s.end(s.brain.Run(work)) }()
	}
	u, err := url.Parse(string(cfg.ClientOrigin))
	if err != nil || u.Hostname() == "" {
		return errors.Join(fmt.Errorf("%s: invalid origin %q", environment.Name(func(c *config) *environment.Origin { return &c.ClientOrigin }), cfg.ClientOrigin), listener.Close(), nestListener.Close(), nodesListener.Close())
	}
	clientListener, err := open.clientTLS(work, cfg.ClientAddr, u.Hostname(), string(cfg.ClientCertDir))
	if err != nil {
		return errors.Join(fmt.Errorf("%s: %w", environment.Name(func(c *config) *string { return &c.ClientAddr }), err), listener.Close(), nestListener.Close(), nodesListener.Close())
	}
	s.log.Info("listening", "addr", listener.Addr().String(), "client_addr", clientListener.Addr().String())
	go func() { s.end(s.http.Serve(listener)) }()
	go func() { s.end(s.nestGRPC.Serve(nestListener)) }()
	go func() { s.end(s.link.Serve(nodesListener)) }()
	go func() { s.end(s.clientHTTP.Serve(clientListener)) }()
	if s.nodesMgr != nil {
		if err := s.nodesMgr.ResumePending(work); err != nil {
			s.log.Warn("resume pending transfers failed", "error", err)
		}
	}
	return s.agent.Run(work)
}

// notify gives Duq the text as a notice. A sign-in that ends has nobody to return an error to: the error of a notice
// the agent did not take ends the core's run, and the outcome the notice told of is kept already.
func (s *server) notify(ctx context.Context, text string) {
	if err := s.agent.Notify(ctx, text); err != nil {
		s.end(fmt.Errorf("notify Duq: %w", err))
	}
}

func (s *server) notifyTokenAlert(ctx context.Context, alert telemetry.TokenAlert) {
	s.log.WarnContext(ctx, "token watchdog alert",
		"engine", alert.Engine,
		"level", alert.Level,
		"effective_tokens", alert.EffectiveTokens,
		"multiplier", alert.Multiplier,
	)
	if err := s.agent.Notify(ctx, alert.FormatNotice()); err != nil {
		s.log.WarnContext(ctx, "token watchdog notice ignored", "error", err)
	}
}

func (s *server) notifyFailureAlert(ctx context.Context, alert telemetry.FailureAlert) {
	s.log.WarnContext(ctx, "operational failure alert",
		"category", alert.Category,
		"subject", alert.Subject,
		"count", alert.Count,
		"multiplier", alert.Multiplier,
	)
	if err := s.agent.Notify(ctx, alert.FormatNotice()); err != nil {
		s.log.WarnContext(ctx, "operational failure notice ignored", "error", err)
	}
}

func (s *server) onSignal(ctx context.Context, connector, uri, content string) {
	if s.triggers != nil {
		s.triggers.OnSignal(ctx, connector, uri, content)
		return
	}
	s.signal(ctx, connector, uri, content)
}

func (s *server) fireTrigger(ctx context.Context, origin string, t triggers.Trigger, payload string) (err error) {
	if s.telemetry != nil {
		var done func(error)
		ctx, done = s.telemetry.RecordTriggerFire(ctx, "trigger", t.ID, t.Name)
		defer func() { done(err) }()
	}
	return s.agent.Trigger(ctx, origin, agent.TriggerInput{
		ID:      t.ID,
		Name:    t.Name,
		Channel: t.Channel,
		Address: t.Address,
		Prompt:  t.Prompt,
		Payload: payload,
	})
}

func (s *server) fallbackSignal(ctx context.Context, connector, uri, content string) (err error) {
	if s.telemetry != nil {
		var done func(error)
		ctx, done = s.telemetry.RecordTriggerFire(ctx, "signal", connector, uri)
		defer func() { done(err) }()
	}
	return s.agent.Signal(ctx, connector, uri, content)
}

func (s *server) signal(ctx context.Context, connector, uri, content string) {
	if err := s.agent.Signal(ctx, connector, uri, content); err != nil {
		s.log.Warn("connector signal ignored", "connector", connector, "uri", uri, "error", err)
	}
}

// listen listens through open at the addresses for HTTP, nest, and nodes. A failure names the variable of its
// address, and closes any already-opened listeners.
func listen(ctx context.Context, open func(ctx context.Context, addr string) (net.Listener, error), httpAddr, nestAddr, nodesAddr string,
) (listener, nestListener, nodesListener net.Listener, err error) {
	if listener, err = open(ctx, httpAddr); err != nil {
		return nil, nil, nil, fmt.Errorf("%s: %w", environment.Name(func(c *HealthcheckConfig) *string { return &c.HTTPAddr }), err)
	}
	if nestListener, err = open(ctx, nestAddr); err != nil {
		err = fmt.Errorf("%s: %w", environment.Name(func(c *config) *string { return &c.NestAddr }), err)
		return nil, nil, nil, errors.Join(err, listener.Close())
	}
	if nodesListener, err = open(ctx, nodesAddr); err != nil {
		err = fmt.Errorf("%s: %w", environment.Name(func(c *config) *string { return &c.NodesAddr }), err)
		return nil, nil, nil, errors.Join(err, listener.Close(), nestListener.Close())
	}
	return listener, nestListener, nodesListener, nil
}

// notesSince returns the notes of every version after last up to the version of the source, as the agent takes them.
func notesSince(last string) ([]agent.Note, error) {
	notes, err := version.NotesSince(last)
	if err != nil {
		return nil, err
	}
	out := make([]agent.Note, 0, len(notes))
	for _, n := range notes {
		out = append(out, agent.Note(n))
	}
	return out, nil
}
