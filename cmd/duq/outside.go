package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
	"github.com/duq-ecosystem/duq/internal/connectors"
	connectorspg "github.com/duq-ecosystem/duq/internal/connectors/postgres"
	"github.com/duq-ecosystem/duq/internal/connectors/public"
	"github.com/duq-ecosystem/duq/internal/identity"
	identitypg "github.com/duq-ecosystem/duq/internal/identity/postgres"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/postgres"
	"github.com/duq-ecosystem/duq/internal/secrets"
	secretspg "github.com/duq-ecosystem/duq/internal/secrets/postgres"
)

// outside opens what the core uses outside its process.
type outside struct {
	// database opens the core's database of cfg without a call to it.
	database func(ctx context.Context, cfg *pgxpool.Config) (database, error)
	// transport carries the calls of the channel and of the engine.
	transport http.RoundTripper
	// connectors carries the calls of the connectors' servers and of the MCP Registry.
	connectors http.RoundTripper
	// channels returns the channel adapter registered under a name.
	channels func(name string) (channel.Adapter, error)
	// executable returns the path of the running program.
	executable func() (string, error)
	// engineListen listens at the address duq engine serves the engine port at.
	engineListen func(addr string) (net.Listener, error)
	// engineDial connects to the address of a served engine port.
	engineDial func(ctx context.Context, addr string) (net.Conn, error)
}

// database is the core's database as the core uses it.
type database struct {
	identity   identity.Identity
	journal    journal.Journal
	connectors connectors.Store
	// secrets returns the store of secrets, sealed by sealer.
	secrets func(sealer *secretspg.Sealer) secrets.Store
	// prepare checks that the database answers and applies the migrations it does not have yet.
	prepare func(ctx context.Context) error
	// ping checks that the database answers.
	ping  func(ctx context.Context) error
	close func()
}

// realOutside is what the core opens outside its process when it runs: Postgres and the network.
func realOutside() outside {
	return outside{
		database: openPostgres, transport: http.DefaultTransport, connectors: connectorsTransport(), channels: registry.Get,
		executable:   os.Executable,
		engineListen: func(addr string) (net.Listener, error) { return net.Listen("tcp", addr) },
		engineDial: func(ctx context.Context, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		},
	}
}

// connectorsTransport returns the transport of the connectors: the default one, which dials only public addresses
// by connectorsDialer. It has no proxy: through a proxy the dial would check the proxy's address, not the server's.
func connectorsTransport() http.RoundTripper {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		panic("the default HTTP transport is not an *http.Transport")
	}
	t := base.Clone()
	t.Proxy = nil
	t.DialContext = connectorsDialer().DialContext
	return t
}

// dialTimeout and keepAlive are the values of the dialer of net/http's default transport.
const (
	dialTimeout = 30 * time.Second
	keepAlive   = 30 * time.Second
)

// connectorsDialer returns the dialer of net/http's default transport that refuses an address public.Control refuses.
func connectorsDialer() *net.Dialer {
	return &net.Dialer{Timeout: dialTimeout, KeepAlive: keepAlive, Control: public.Control}
}

// openPostgres returns the core's database in Postgres of cfg.
func openPostgres(ctx context.Context, cfg *pgxpool.Config) (database, error) {
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return database{}, err
	}
	return database{
		identity:   identitypg.New(pool),
		journal:    postgres.New(pool),
		connectors: connectorspg.New(pool),
		secrets:    func(sealer *secretspg.Sealer) secrets.Store { return secretspg.New(pool, sealer) },
		prepare:    func(ctx context.Context) error { return prepare(ctx, pool) },
		ping:       pool.Ping,
		close:      pool.Close,
	}, nil
}
