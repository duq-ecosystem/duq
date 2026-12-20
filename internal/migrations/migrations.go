// Package migrations holds the schema of the core's database as goose migrations: SQL ones embedded in the build,
// and the Go ones a migration needs a rule of the core for.
package migrations

import (
	"context"
	"embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed *.sql
var files embed.FS

// Up applies, in order, every migration the database does not have yet.
func Up(ctx context.Context, pool *pgxpool.Pool) error {
	db := stdlib.OpenDBFromPool(pool)
	provider, err := goose.NewProvider(goose.DialectPostgres, db, files,
		goose.WithGoMigrations(connectorToolsSchema()))
	if err == nil {
		_, err = provider.Up(ctx)
	}
	if err = errors.Join(err, db.Close()); err != nil {
		return fmt.Errorf("migrate the database: %w", err)
	}
	return nil
}
