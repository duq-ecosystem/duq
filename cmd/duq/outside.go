package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"

	"code.dny.dev/ssrf"
	"github.com/caddyserver/certmagic"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"

	channeladapter "github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
	"github.com/duq-ecosystem/duq/internal/connectors"
	connectorspg "github.com/duq-ecosystem/duq/internal/connectors/postgres"
	"github.com/duq-ecosystem/duq/internal/environment"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/identity"
	identitypg "github.com/duq-ecosystem/duq/internal/identity/postgres"
	"github.com/duq-ecosystem/duq/internal/install"
	"github.com/duq-ecosystem/duq/internal/install/compose"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/postgres"
	"github.com/duq-ecosystem/duq/internal/migrations"
	"github.com/duq-ecosystem/duq/internal/nest"
	nestdaemon "github.com/duq-ecosystem/duq/internal/nest/daemon"
	nesthost "github.com/duq-ecosystem/duq/internal/nest/host"
	nestlink "github.com/duq-ecosystem/duq/internal/nest/link"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	nodespg "github.com/duq-ecosystem/duq/internal/nodes/postgres"
	"github.com/duq-ecosystem/duq/internal/release"
	"github.com/duq-ecosystem/duq/internal/secrets"
	secretspg "github.com/duq-ecosystem/duq/internal/secrets/postgres"
	"github.com/duq-ecosystem/duq/internal/skills"
	skillspg "github.com/duq-ecosystem/duq/internal/skills/postgres"
	"github.com/duq-ecosystem/duq/internal/telemetry"
	telemetrypg "github.com/duq-ecosystem/duq/internal/telemetry/postgres"
	"github.com/duq-ecosystem/duq/internal/triggers"
	triggerspg "github.com/duq-ecosystem/duq/internal/triggers/postgres"
)

// nodePath is the path of the duq-node executable in the image of the core.
const nodePath = install.ProgramDir + "/" + release.Node

// outside opens what the core uses outside its process.
type outside struct {
	// database opens the core's database at dsn, with the store of secrets in it sealed under storeKey, without a
	// call to it.
	database func(ctx context.Context, dsn, storeKey string) (database, error)
	// transport carries the calls of the channel and of the engine.
	transport http.RoundTripper
	// connectors carries the calls of the connected MCP servers and of the MCP Registry.
	connectors http.RoundTripper
	// channels returns the registered channel adapters by name, their calls through a transport.
	channels func(transport http.RoundTripper) map[string]channeladapter.Adapter
	// executable returns the path of the running program.
	executable func() (string, error)
	// listen listens on TCP at an address: the core's two, the ones duq engine and duq packages serve at, and the
	// loopback one a runtime reaches Duq's tools at.
	listen func(ctx context.Context, addr string) (net.Listener, error)
	// clientTLS listens on TCP at addr with TLS managed by certmagic for host, storing certificates in certDir.
	clientTLS func(ctx context.Context, addr, host, certDir string) (net.Listener, error)
	// serviceDial connects to the address of a service of the stack: the engine's or the packages'.
	serviceDial func(ctx context.Context, addr string) (net.Conn, error)
	// stack returns the stack of an installation that Docker Compose runs as described, and machine its machine on
	// the host: what the installer, the switch and the deployment start their programs through.
	stack   func(compose.Stack) install.Stack
	machine func(compose.Machine) install.Machine
	// nodeBinary reads the duq-node executable packaged beside the core.
	nodeBinary func() ([]byte, error)
	// nodeSignature reads the signature of nodeBinary, which lies beside it in a published image.
	nodeSignature func() ([]byte, error)
	// nodeTargetBinary reads the duq-node executable and signature for a target OS and architecture.
	nodeTargetBinary func(goos, goarch string) ([]byte, []byte, error)
	// voiceAssets writes the tar.gz archive of wake-word models and onnxruntime libraries to w.
	voiceAssets func(io.Writer) error
	// installNestUnit writes and enables/restarts duq-nest.service.
	installNestUnit func(ctx context.Context, envFile, executable string, stderr io.Writer) error
	// nestSwitch returns the SwitchEngine handler for an installation directory.
	nestSwitch func(dir string) func(ctx context.Context, engine string) error
	// nestExec returns the ExecCommand handler for an installation directory and host environment.
	nestExec func(dir string, environ []string) func(ctx context.Context, req nest.ExecRequest) (nest.ExecResult, error)
	// nestBrowser opens the headless browser runner for duq nest.
	nestBrowser func(dir string) (nest.Browser, func() error)
	// nestScreen opens the virtual-display screen runner for duq nest.
	nestScreen func(dir string, environ []string) (nest.Screen, func() error)
	// nestFiles opens the streaming host file store for duq nest.
	nestFiles func() nestdaemon.FileStore
	// nestDirLister opens the bounded directory lister for duq nest.
	nestDirLister func() nestdaemon.DirLister
	// nestReady signals systemd readiness for duq nest.
	nestReady func(socket string) func(ctx context.Context) error
	// spanExporter builds an optional external OTLP HTTP span exporter; an empty endpoint returns nil, nil.
	spanExporter func(ctx context.Context, endpoint string) (sdktrace.SpanExporter, error)
	// meterProvider builds an optional external OTLP HTTP MeterProvider; an empty endpoint returns nil, nil.
	meterProvider func(ctx context.Context, endpoint string) (*sdkmetric.MeterProvider, error)
}

// database is the core's database as the core uses it.
type database struct {
	identity        identity.Identity
	allowlist       identity.Allowlist
	locations       identity.Locations
	journal         journal.Journal
	records         journal.Records
	telemetryWriter telemetry.Writer
	telemetryReader telemetry.Reader
	connectors      connectors.Store
	// decisions keeps what was decided of the connectors.
	decisions connectors.Decisions
	nodes     nodes.Store
	invites   nodes.InviteStore
	transfers nodes.TransferStore
	secrets   secrets.Store
	skills    skills.Store
	triggers  triggers.Store
	// migrate applies the migrations the database does not have yet.
	migrate func(ctx context.Context) error
	// ping checks that the database answers.
	ping  func(ctx context.Context) error
	close func()
}

// realOutside is what the core opens outside its process when it runs: Postgres, the network, and Docker Compose
// and the host of an installation.
func realOutside() outside {
	// The standard library's transport, with its bounds of an idle connection and of a handshake. It dials the address
	// it is asked for and no proxy of the environment, which the control of the dialer would check in its place.
	connectors := http.DefaultTransport.(*http.Transport).Clone() //nolint:errcheck // net/http declares it a *http.Transport.
	connectors.DialContext = (&net.Dialer{Control: public()}).DialContext
	connectors.Proxy = nil
	return outside{
		database: openPostgres, transport: http.DefaultTransport, channels: registry.Adapters,
		connectors: connectors,
		executable: os.Executable,
		stack:      func(s compose.Stack) install.Stack { return s },
		machine:    func(m compose.Machine) install.Machine { return m },
		listen: func(ctx context.Context, addr string) (net.Listener, error) {
			return (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
		},
		clientTLS: listenClientTLS,
		serviceDial: func(ctx context.Context, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		},
		nodeBinary: func() ([]byte, error) {
			return os.ReadFile(nodePath)
		},
		nodeSignature: func() ([]byte, error) {
			return os.ReadFile(nodePath + release.SignatureSuffix)
		},
		nodeTargetBinary: readHostNodeTargetBinary,
		voiceAssets:      writeVoiceAssetsTarGz,
		installNestUnit: func(ctx context.Context, envFile, executable string, stderr io.Writer) error {
			return nesthost.InstallUnitWithBrowser(ctx, envFile, "/etc/systemd/system", executable, http.DefaultTransport, stderr)
		},
		nestSwitch: func(dir string) func(ctx context.Context, engine string) error {
			return nesthost.Installation(dir).Switch
		},
		nestExec: func(dir string, environ []string) func(ctx context.Context, req nest.ExecRequest) (nest.ExecResult, error) {
			return func(ctx context.Context, req nest.ExecRequest) (nest.ExecResult, error) {
				return nesthost.Installation(dir).ExecWithEnv(ctx, environ, req)
			}
		},
		nestBrowser: func(dir string) (nest.Browser, func() error) {
			b := nesthost.NewBrowser(nesthost.Installation(dir))
			return b, b.Close
		},
		nestScreen: func(dir string, environ []string) (nest.Screen, func() error) {
			s := nesthost.NewScreen(nesthost.Installation(dir), environ)
			return s, s.Close
		},
		nestFiles:     nesthost.NewFiles,
		nestDirLister: nesthost.NewDirLister,
		nestReady: func(socket string) func(ctx context.Context) error {
			return nesthost.Readiness(socket).Ready
		},
		spanExporter:  newOTLPSpanExporter,
		meterProvider: newOTLPMeterProvider,
	}
}

func setTracePropagator() {
	otel.SetTextMapPropagator(propagation.TraceContext{})
}

func parseOTLPBaseURL(endpoint string) (*url.URL, error) {
	trimmed := strings.TrimSpace(endpoint)
	if trimmed == "" {
		return nil, nil //nolint:nilnil // empty endpoint signals disabled OTLP export.
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid OTLP endpoint %q: expected http:// or https:// URL", endpoint)
	}
	return u, nil
}

func normalizeOTLPEndpointURL(endpoint string) (string, error) {
	u, err := parseOTLPBaseURL(endpoint)
	if err != nil || u == nil {
		return "", err
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/v1/traces"
	}
	return u.String(), nil
}

func normalizeOTLPMetricEndpointURL(endpoint string) (string, error) {
	u, err := parseOTLPBaseURL(endpoint)
	if err != nil || u == nil {
		return "", err
	}
	switch {
	case u.Path == "" || u.Path == "/":
		u.Path = "/v1/metrics"
	case strings.HasSuffix(u.Path, "/v1/traces"):
		u.Path = strings.TrimSuffix(u.Path, "/v1/traces") + "/v1/metrics"
	}
	return u.String(), nil
}

func newOTLPSpanExporter(ctx context.Context, endpoint string) (sdktrace.SpanExporter, error) {
	return newOTLPSpanExporterWithOptions(ctx, endpoint)
}

func newOTLPSpanExporterWithOptions(ctx context.Context, endpoint string, extra ...otlptracehttp.Option) (sdktrace.SpanExporter, error) {
	normalized, err := normalizeOTLPEndpointURL(endpoint)
	if err != nil {
		return nil, err
	}
	if normalized == "" {
		return nil, nil //nolint:nilnil // empty endpoint disables external OTLP export without opening a client.
	}
	opts := append([]otlptracehttp.Option{otlptracehttp.WithEndpointURL(normalized)}, extra...)
	return otlptracehttp.New(ctx, opts...)
}

func newOTLPMeterProvider(ctx context.Context, endpoint string) (*sdkmetric.MeterProvider, error) {
	return newOTLPMeterProviderWithOptions(ctx, endpoint)
}

func newOTLPMeterProviderWithOptions(ctx context.Context, endpoint string, extra ...otlpmetrichttp.Option) (*sdkmetric.MeterProvider, error) {
	normalized, err := normalizeOTLPMetricEndpointURL(endpoint)
	if err != nil {
		return nil, err
	}
	if normalized == "" {
		return nil, nil //nolint:nilnil // empty endpoint disables external OTLP metrics without opening a client.
	}
	opts := append([]otlpmetrichttp.Option{otlpmetrichttp.WithEndpointURL(normalized)}, extra...)
	exp, err := otlpmetrichttp.New(ctx, opts...)
	if err != nil {
		return nil, err
	}
	res := resource.NewSchemaless(attribute.String("service.name", "duqcore"))
	return sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exp)),
	), nil
}

func readHostNodeTargetBinary(goos, goarch string) ([]byte, []byte, error) {
	binPath, ok := nodeBinaryPath(runtime.GOOS, runtime.GOARCH, goos, goarch)
	if !ok {
		return nil, nil, os.ErrNotExist
	}
	data, err := os.ReadFile(binPath) //nolint:gosec // path comes from fixed platform map.
	if err != nil {
		return nil, nil, err
	}
	sig, err := os.ReadFile(binPath + release.SignatureSuffix) //nolint:gosec // path comes from fixed platform map.
	if err != nil {
		return nil, nil, err
	}
	return data, sig, nil
}

// maxGRPCMessageBytes bounds internal gRPC messages between core and services (e.g. 20 MiB attachments + overhead).
const maxGRPCMessageBytes = 64 << 20

// dialService returns the connection to the service of the stack served at addr, without TLS: the Compose network is the
// boundary. It connects on the first call.
func (p program) dialService(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient("passthrough:///"+addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(p.open.serviceDial),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxGRPCMessageBytes),
			grpc.MaxCallSendMsgSize(maxGRPCMessageBytes),
		),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                20 * time.Second,
			Timeout:             5 * time.Second,
			PermitWithoutStream: true,
		}),
	)
}

func newNestGRPCServer(lnk *nestlink.Link) *grpc.Server {
	srv := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.StreamInterceptor(lnk.Authenticate),
	)
	srv.RegisterService(lnk.Service())
	return srv
}

func newLinkGRPCServer(creds grpc.ServerOption, lnk *link.Link) *grpc.Server {
	srv := grpc.NewServer(
		creds,
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.StreamInterceptor(lnk.Authenticate),
		grpc.InitialWindowSize(16<<20),
		grpc.InitialConnWindowSize(32<<20),
		grpc.ReadBufferSize(1<<20),
		grpc.WriteBufferSize(1<<20),
		grpc.MaxRecvMsgSize(8<<20),
		grpc.MaxSendMsgSize(8<<20),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             5 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			Time:    15 * time.Second,
			Timeout: 5 * time.Second,
		}),
	)
	srv.RegisterService(lnk.Service())
	nodev1.RegisterNodeVoiceServiceServer(srv, lnk)
	nodev1.RegisterNodeUpdateServiceServer(srv, lnk)
	return srv
}

// public returns the control of a dialer that refuses, on any port, an address of the IANA special-purpose
// registries, in the words the owner reads.
func public() func(network, address string, conn syscall.RawConn) error {
	guardian := ssrf.New(ssrf.WithAnyPort())
	return func(network, address string, conn syscall.RawConn) error {
		if err := guardian.Safe(network, address, conn); err != nil {
			return fmt.Errorf("%s is not a public address: %w", address, err)
		}
		return nil
	}
}

// acmeProfile returns "shortlived" when host is an IP literal (required by Let's Encrypt for IP certificates) and ""
// for a domain name.
func acmeProfile(host string) string {
	if net.ParseIP(host) != nil {
		return "shortlived"
	}
	return ""
}

// listenClientTLS opens a TCP listener at addr wrapped in TLS managed by certmagic for host via TLS-ALPN-01.
func listenClientTLS(ctx context.Context, addr, host, certDir string) (net.Listener, error) {
	cfg := certmagic.NewDefault()
	cfg.Storage = &certmagic.FileStorage{Path: certDir}
	cfg.Issuers = []certmagic.Issuer{
		certmagic.NewACMEIssuer(cfg, certmagic.ACMEIssuer{
			CA:                   certmagic.LetsEncryptProductionCA,
			Agreed:               true,
			DisableHTTPChallenge: true,
			Profile:              acmeProfile(host),
		}),
	}
	if err := cfg.ManageAsync(ctx, []string{host}); err != nil {
		return nil, err
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	tlsCfg := cfg.TLSConfig()
	tlsCfg.NextProtos = append([]string{"h2", "http/1.1"}, tlsCfg.NextProtos...)
	tlsCfg.GetCertificate = wrapClientGetCertificate(host, tlsCfg.GetCertificate)
	return tls.NewListener(l, tlsCfg), nil
}

func wrapClientGetCertificate(host string, base func(*tls.ClientHelloInfo) (*tls.Certificate, error)) func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	return func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if hello.ServerName == "" {
			h := *hello
			h.ServerName = host
			return base(&h)
		}
		return base(hello)
	}
}

// openPostgres returns the core's database in Postgres at dsn, with the store of secrets sealed under storeKey.
func openPostgres(ctx context.Context, dsn, storeKey string) (database, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return database{}, fmt.Errorf("%s: %w", environment.Name(func(c *databaseConfig) *string { return &c.PostgresDSN }), err)
	}
	sealer, err := secretspg.NewSealer(environment.Name(func(c *databaseConfig) *string { return &c.StoreKey }), storeKey)
	if err != nil {
		return database{}, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return database{}, err
	}
	idStore := identitypg.New(pool)
	connected := connectorspg.New(pool)
	journalStore := postgres.New(pool)
	telStore := telemetrypg.New(pool)
	nodesStore := nodespg.New(pool)
	return database{
		identity:        idStore,
		allowlist:       idStore,
		locations:       idStore,
		journal:         journalStore,
		records:         journalStore,
		telemetryWriter: telStore,
		telemetryReader: telStore,
		connectors:      connected,
		decisions:       connected,
		nodes:           nodesStore,
		invites:         nodesStore,
		transfers:       nodesStore,
		secrets:         secretspg.New(pool, sealer),
		skills:          skillspg.New(pool),
		triggers:        triggerspg.New(pool),
		migrate:         func(ctx context.Context) error { return migrations.Up(ctx, pool, sealer.Reseal) },
		ping:            pool.Ping,
		close:           pool.Close,
	}, nil
}
