package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/registry"
	"github.com/duq-ecosystem/duq/internal/connectors"
	connectorspg "github.com/duq-ecosystem/duq/internal/connectors/postgres"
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

// connectorsDialer returns the dialer of net/http's default transport that refuses an address publicOnly refuses.
func connectorsDialer() *net.Dialer {
	return &net.Dialer{Timeout: dialTimeout, KeepAlive: keepAlive, Control: publicOnly}
}

// notPublic returns the prefixes of the addresses a connector or the registry is never dialed at.
func notPublic() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{
		"0.0.0.0/8",      // this network, and the unspecified address (RFC 791)
		"10.0.0.0/8",     // private (RFC 1918)
		"100.64.0.0/10",  // shared address space, where some clouds serve their metadata (RFC 6598)
		"127.0.0.0/8",    // loopback (RFC 1122)
		"169.254.0.0/16", // link-local, where clouds serve their metadata (RFC 3927)
		"172.16.0.0/12",  // private (RFC 1918)
		"192.0.0.0/24",   // IETF protocol assignments (RFC 6890)
		"192.168.0.0/16", // private (RFC 1918)
		"198.18.0.0/15",  // benchmarking (RFC 2544)
		"224.0.0.0/4",    // multicast (RFC 5771)
		"240.0.0.0/4",    // reserved, and the limited broadcast 255.255.255.255 (RFC 1112, RFC 919)
		"::/96",          // the unspecified address, loopback and IPv4-compatible addresses (RFC 4291)
		"64:ff9b::/96",   // the well-known prefix of NAT64, which reaches an IPv4 address (RFC 6052)
		"64:ff9b:1::/48", // local-use NAT64 (RFC 8215)
		"2001::/32",      // Teredo, which reaches an IPv4 address (RFC 4380)
		"2002::/16",      // 6to4, which reaches an IPv4 address (RFC 3056)
		"fc00::/7",       // unique local (RFC 4193)
		"fe80::/10",      // link-local (RFC 4291)
		"ff00::/8",       // multicast (RFC 4291)
	} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}

// publicOnly refuses a connection to a remote address with a zone, which no prefix contains, or of a prefix of
// notPublic; an IPv4-mapped IPv6 address is checked as its IPv4 address.
func publicOnly(_, address string, _ syscall.RawConn) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := addrPort.Addr().Unmap()
	if ip.Zone() != "" || slices.ContainsFunc(notPublic(), func(p netip.Prefix) bool { return p.Contains(ip) }) {
		return errors.New(ip.String() + " is not a public address")
	}
	return nil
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
