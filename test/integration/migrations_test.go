package integration

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	connectorspg "github.com/duq-ecosystem/duq/internal/connectors/postgres"
	"github.com/duq-ecosystem/duq/internal/migrations"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// column returns the one column the query selects.
func column[T any](t *testing.T, pool *pgxpool.Pool, query string) []T {
	t.Helper()
	rows, err := pool.Query(t.Context(), query)
	if err != nil {
		t.Fatal(err)
	}
	values, err := pgx.CollectRows(rows, pgx.RowTo[T])
	if err != nil {
		t.Fatal(err)
	}
	return values
}

// schema returns the tables of the public schema with their columns, as "table.column type", in order, and the
// versions goose has recorded.
func schema(t *testing.T, pool *pgxpool.Pool) ([]string, []int64) {
	t.Helper()
	return column[string](t, pool, `SELECT table_name || '.' || column_name || ' ' || data_type
		FROM information_schema.columns WHERE table_schema = 'public' ORDER BY 1`),
		column[int64](t, pool, `SELECT version_id FROM goose_db_version ORDER BY id`)
}

// tables returns the names of the tables of the public schema, in order.
func tables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	return column[string](t, pool, `SELECT table_name::text FROM information_schema.tables WHERE table_schema = 'public' ORDER BY 1`)
}

func TestTheSchemaAppliesOnceAndAgainChangesNothing(t *testing.T) {
	t.Parallel()
	pool := newPool(t)

	if err := migrations.Up(t.Context(), pool, sealer(t).Reseal); err != nil {
		t.Fatalf("the first migrations.Up = %v; want nil", err)
	}
	want := []string{"channel_accounts", "connector_tools", "connectors", "events", "goose_db_version", "secrets", "users"}
	if got := tables(t, pool); !slices.Equal(got, want) {
		t.Errorf("the tables after the first migrations.Up = %v; want %v", got, want)
	}
	columns, versions := schema(t, pool)
	events := []string{
		"events.created_at timestamp with time zone", "events.data json", "events.origin text", "events.seq bigint",
		"events.turn bigint", "events.type text",
	}
	if got := slices.DeleteFunc(slices.Clone(columns), func(c string) bool { return !strings.HasPrefix(c, "events.") }); !slices.Equal(got, events) {
		t.Errorf("the columns of events after the first migrations.Up = %v; want %v", got, events)
	}
	files, err := filepath.Glob(filepath.Join(repoRoot, "internal", "migrations", "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != len(files)+2 || versions[0] != 0 {
		t.Errorf("goose_db_version after the first migrations.Up holds the versions %v; want 0, one for each of %v, and the one of Go", versions, files)
	}
	if err := migrations.Up(t.Context(), pool, sealer(t).Reseal); err != nil {
		t.Fatalf("the second migrations.Up = %v; want nil", err)
	}

	againColumns, againVersions := schema(t, pool)
	if !slices.Equal(againColumns, columns) || !slices.Equal(againVersions, versions) {
		t.Errorf("the second migrations.Up changed the columns %v and the versions %v to %v and %v; want them unchanged",
			columns, versions, againColumns, againVersions)
	}
}

func TestPipelineTheSecretsOfTheConnectorsKeptBeforeAreSealedUnderTheirIdentities(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	if _, err := pool.Exec(t.Context(), `DELETE FROM goose_db_version WHERE version_id = 6;
		ALTER TABLE connectors DROP COLUMN id;
		INSERT INTO connectors (name, title, url, transport, headers) VALUES ('srv', 'Srv', 'https://srv.test/mcp', 'streamable-http', '[]')`); err != nil {
		t.Fatalf("the database as it was before the identity = %v; want nil", err)
	}
	store := newSecrets(t, pool)
	before := map[secrets.Name]string{
		secrets.Connector("srv"): `{"X-Key":"k"}`, secrets.OAuth("srv"): `{"token":"t"}`, secrets.Connector("gone"): `{"X-Key":"left"}`,
	}
	for name, value := range before {
		if err := store.Put(t.Context(), name, value); err != nil {
			t.Fatalf("Put(%q) = %v; want nil", name, err)
		}
	}

	if err := migrations.Up(t.Context(), pool, sealer(t).Reseal); err != nil {
		t.Fatalf("migrations.Up over a connector kept before = %v; want nil", err)
	}

	kept, err := connectorspg.New(pool).Get(t.Context(), "srv")
	if err != nil || kept.ID == "" || kept.ID == "srv" {
		t.Fatalf("Get(%q) = %+v, %v; want the connector with an identity that is not its name, nil", "srv", kept, err)
	}
	for name, want := range map[secrets.Name]string{
		secrets.Connector(kept.ID): before[secrets.Connector("srv")], secrets.OAuth(kept.ID): before[secrets.OAuth("srv")],
	} {
		if got, err := store.Get(t.Context(), name); err != nil || got != want {
			t.Errorf("Get(%q) of the secrets = %q, %v; want %q, nil", name, got, err, want)
		}
	}
	for _, name := range []secrets.Name{secrets.Connector("srv"), secrets.OAuth("srv"), secrets.Connector("gone")} {
		if got, err := store.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get(%q) of the secrets = %q, %v; want %v", name, got, err, secrets.ErrNotFound)
		}
	}
}
