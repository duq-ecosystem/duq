package main

import (
	"context"
	"fmt"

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
	db, err := p.open.database(ctx, cfg.PostgresDSN, cfg.StoreKey)
	if err != nil {
		return database{}, err
	}
	if err := db.ping(ctx); err != nil {
		db.close()
		return database{}, fmt.Errorf("DUQ_POSTGRES_DSN: database unreachable: %w", err)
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

// lazyStore returns the function that opens the core's database, as openStore does, when it is first asked for its
// store of secrets, and the function that closes what it opened.
func (p program) lazyStore(ctx context.Context) (func() (secrets.Store, error), func()) {
	closeDatabase := func() {}
	return func() (secrets.Store, error) {
		db, err := p.openStore(ctx)
		if err != nil {
			return nil, err
		}
		closeDatabase = db.close
		return db.secrets, nil
	}, func() { closeDatabase() }
}
