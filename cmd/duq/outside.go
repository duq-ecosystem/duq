package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
	"github.com/duq-ecosystem/duq/internal/connectors"
	connectorspg "github.com/duq-ecosystem/duq/internal/connectors/postgres"
	"github.com/duq-ecosystem/duq/internal/identity"
	identitypg "github.com/duq-ecosystem/duq/internal/identity/postgres"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/postgres"
	"github.com/duq-ecosystem/duq/internal/migrations"
	"github.com/duq-ecosystem/duq/internal/secrets"
	secretspg "github.com/duq-ecosystem/duq/internal/secrets/postgres"
)

// outside opens what the core uses outside its process.
type outside struct {
	// database opens the core's database of cfg, with the store of secrets in it sealed under storeKey, without a
	// call to it.
	database func(ctx context.Context, cfg *pgxpool.Config, storeKey string) (database, error)
	// transport carries the calls of the channel and of the engine.
	transport http.RoundTripper
	// connectors carries the calls of the connected MCP servers and of the MCP Registry.
	connectors http.RoundTripper
	// channels returns the channel adapter registered under a name.
	channels func(name string) (channel.Adapter, error)
	// executable returns the path of the running program.
	executable func() (string, error)
	// engineListen listens on the network at the address duq engine serves the engine port at.
	engineListen func(ctx context.Context, network, addr string) (net.Listener, error)
	// engineDial connects to the address of a served engine port.
	engineDial func(ctx context.Context, addr string) (net.Conn, error)
}

// database is the core's database as the core uses it.
type database struct {
	identity   identity.Identity
	journal    journal.Journal
	connectors connectors.Store
	// connectorTools keeps the tools of the connectors.
	connectorTools connectors.ToolStore
	secrets        secrets.Store
	// migrate applies the migrations the database does not have yet.
	migrate func(ctx context.Context) error
	// ping checks that the database answers.
	ping  func(ctx context.Context) error
	close func()
}

// realOutside is what the core opens outside its process when it runs: Postgres and the network.
func realOutside() outside {
	return outside{
		database: openPostgres, transport: http.DefaultTransport, channels: registry.Get,
		connectors:   &http.Transport{DialContext: (&net.Dialer{Control: public}).DialContext, ForceAttemptHTTP2: true},
		executable:   os.Executable,
		engineListen: (&net.ListenConfig{}).Listen,
		engineDial: func(ctx context.Context, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		},
	}
}

// public refuses a connection to an address that is loopback, private, link-local, unspecified or multicast.
func public(_, address string, _ syscall.RawConn) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	a := addrPort.Addr().Unmap()
	if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsUnspecified() || a.IsMulticast() {
		return fmt.Errorf("%s is not a public address", a)
	}
	return nil
}

// openPostgres returns the core's database in Postgres of cfg, with the store of secrets sealed under storeKey.
func openPostgres(ctx context.Context, cfg *pgxpool.Config, storeKey string) (database, error) {
	sealer, err := secretspg.NewSealer(storeKey)
	if err != nil {
		return database{}, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return database{}, err
	}
	connected := connectorspg.New(pool)
	return database{
		identity:       identitypg.New(pool),
		journal:        postgres.New(pool),
		connectors:     connected,
		connectorTools: connected,
		secrets:        secretspg.New(pool, sealer),
		migrate:        func(ctx context.Context) error { return migrations.Up(ctx, pool) },
		ping:           pool.Ping,
		close:          pool.Close,
	}, nil
}
