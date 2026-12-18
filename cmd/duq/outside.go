package main

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"github.com/duq-ecosystem/duq/internal/bus"
	credentials "github.com/duq-ecosystem/duq/internal/credentials/postgres"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
	identitypg "github.com/duq-ecosystem/duq/internal/identity/postgres"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/postgres"
)

// outside opens what the core uses outside its process.
type outside struct {
	// database opens the core's database of cfg without a call to it.
	database func(ctx context.Context, cfg *pgxpool.Config) (database, error)
	// bus connects to the bus at url as the program name; connected is called at every connection.
	bus func(url, name string, log *slog.Logger, connected func()) (*nats.Conn, error)
	// transport carries the calls of the channel and of the engine.
	transport http.RoundTripper
}

// database is the core's database as the core uses it.
type database struct {
	identity identity.Identity
	journal  journal.Journal
	// credentials returns the store of what the sign-in of the engine adapter named engine hands to Duq.
	credentials func(engine string) engine.Credentials
	// prepare checks that the database answers and applies the migrations it does not have yet.
	prepare func(ctx context.Context) error
	// ping checks that the database answers.
	ping  func(ctx context.Context) error
	close func()
}

// realOutside is what the core opens outside its process when it runs: Postgres, NATS and the network.
func realOutside() outside {
	return outside{database: openPostgres, bus: bus.Connect, transport: http.DefaultTransport}
}

// openPostgres returns the core's database in Postgres of cfg.
func openPostgres(ctx context.Context, cfg *pgxpool.Config) (database, error) {
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return database{}, err
	}
	return database{
		identity:    identitypg.New(pool),
		journal:     postgres.New(pool),
		credentials: func(engine string) engine.Credentials { return credentials.New(pool, engine) },
		prepare:     func(ctx context.Context) error { return prepare(ctx, pool) },
		ping:        pool.Ping,
		close:       pool.Close,
	}, nil
}
