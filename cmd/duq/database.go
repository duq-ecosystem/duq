package main

import (
	"context"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/environment"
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
	db, err := p.open.database(ctx, cfg.PostgresDSN, cfg.StoreKey)
	if err != nil {
		return database{}, err
	}
	if err := db.ping(ctx); err != nil {
		db.close()
		return database{}, fmt.Errorf("%s: database unreachable: %w", environment.Name(func(c *databaseConfig) *string { return &c.PostgresDSN }), err)
	}
	return db, nil
}

// openStore opens the core's database and applies its migrations, as the core does at its start.
func (p program) openStore(ctx context.Context) (database, error) {
	db, err := p.openDatabase(ctx)
	if err != nil {
		return database{}, err
	}
	if err := db.migrate(ctx); err != nil {
		db.close()
		return database{}, err
	}
	return db, nil
}

// withStore opens the core's database as openStore does, calls use with it and closes it.
func (p program) withStore(ctx context.Context, use func(database) error) error {
	db, err := p.openStore(ctx)
	if err != nil {
		return err
	}
	defer db.close()
	return use(db)
}
