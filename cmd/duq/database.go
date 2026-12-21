package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// databaseConfig names the core's database and the key of the store of secrets in it.
type databaseConfig struct {
	PostgresDSN string `env:"DUQ_POSTGRES_DSN,required,notEmpty"`
	StoreKey    string `env:"DUQ_STORE_KEY,required,notEmpty"`
}

// openDatabase opens the core's database, with the store of secrets in it sealed under DUQ_STORE_KEY, and checks that
// it answers.
func (p program) openDatabase(ctx context.Context) (database, error) {
	var cfg databaseConfig
	if err := environment.Parse(p.env, &cfg); err != nil {
		return database{}, err
	}
	pgConfig, err := pgxpool.ParseConfig(cfg.PostgresDSN)
	if err != nil {
		return database{}, fmt.Errorf("DUQ_POSTGRES_DSN: %w", err)
	}
	db, err := p.open.database(ctx, pgConfig, cfg.StoreKey)
	if err != nil {
		return database{}, err
	}
	if err := db.ping(ctx); err != nil {
		db.close()
		// The driver's error spans several lines; the core reports one.
		return database{}, fmt.Errorf("DUQ_POSTGRES_DSN: database unreachable: %s", strings.Join(strings.Fields(err.Error()), " "))
	}
	return db, nil
}

// openStore opens the core's database and applies its migrations, as the core does at its start, and returns it with
// the store of secrets in it.
func (p program) openStore(ctx context.Context) (database, secrets.Store, error) {
	db, err := p.openDatabase(ctx)
	if err != nil {
		return database{}, nil, err
	}
	if err := db.migrate(ctx); err != nil {
		db.close()
		return database{}, nil, err
	}
	return db, db.secrets, nil
}
