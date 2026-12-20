package integration

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/migrations"
)

// schema returns the tables of the public schema with their columns, as "table.column type", in order, and the
// versions goose has recorded.
func schema(t *testing.T, pool *pgxpool.Pool) ([]string, []int64) {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT table_name || '.' || column_name || ' ' || data_type
		FROM information_schema.columns WHERE table_schema = 'public' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	columns, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	rows, err = pool.Query(t.Context(), `SELECT version_id FROM goose_db_version ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	versions, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatal(err)
	}
	return columns, versions
}

// tables returns the names of the tables of the public schema, in order.
func tables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT table_name::text FROM information_schema.tables
		WHERE table_schema = 'public' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestTheSchemaAppliesOnceAndAgainChangesNothing(t *testing.T) {
	t.Parallel()
	pool := newPool(t)

	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	want := []string{"channel_accounts", "connector_tools", "connectors", "events", "goose_db_version", "secrets", "users"}
	if got := tables(t, pool); !slices.Equal(got, want) {
		t.Fatalf("the first run left the tables %v, want %v", got, want)
	}
	columns, versions := schema(t, pool)
	if err := migrations.Up(t.Context(), pool); err != nil {
		t.Fatal(err)
	}

	againColumns, againVersions := schema(t, pool)
	if !slices.Equal(againColumns, columns) || !slices.Equal(againVersions, versions) {
		t.Fatalf("the second run changed the schema from %v and the versions %v to %v and %v",
			columns, versions, againColumns, againVersions)
	}
}

func TestTheSchemaHasNoTableOfCredentials(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	var secrets, credentials *string
	if err := pool.QueryRow(t.Context(), "SELECT to_regclass('secrets')::text, to_regclass('credentials')::text").
		Scan(&secrets, &credentials); err != nil {
		t.Fatal(err)
	}
	if secrets == nil {
		t.Error("the database has no table secrets")
	}
	if credentials != nil {
		t.Errorf("the database has the table %s, want none", *credentials)
	}
}
