package integration

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/connectors"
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

// Pipeline: The migrations create the table events.
// Pipeline: The migrations create the tables of the people.
// Pipeline: The migrations create the table secrets.
// Pipeline: A migrated database names the migrations it has.
// Pipeline: The migrations apply once.
func TestTheSchemaAppliesOnceAndAgainChangesNothing(t *testing.T) {
	t.Parallel()
	pool := newPool(t)

	if err := migrations.Up(t.Context(), pool, sealer(t).Reseal); err != nil {
		t.Fatalf("the first migrations.Up = %v; want nil", err)
	}
	want := []string{"channel_accounts", "chat_policies", "connector_tools", "connectors", "events", "goose_db_version", "node_invites", "node_transfers", "nodes", "secrets", "skills", "telemetry_spans", "telemetry_usage", "triggers", "users"}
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

// seal keeps "value of <name>" as the secret name in the table secrets as it was before the migration 8, which had
// no column of the connector.
func seal(t *testing.T, pool *pgxpool.Pool, name secrets.Name) {
	t.Helper()
	sealed := sealer(t).Seal(name.String(), "value of "+name.String())
	if _, err := pool.Exec(t.Context(), `INSERT INTO secrets (name, sealed) VALUES ($1, $2)`, name.String(), sealed); err != nil {
		t.Fatalf("the secret %q as it was kept before the migration 8 = %v; want nil", name, err)
	}
}

// A core that ran the isolated agents kept their tables after they were removed.
func TestTheMigrationDropsTheTablesOfTheIsolatedAgents(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	want := tables(t, pool)
	if _, err := pool.Exec(t.Context(), `DELETE FROM goose_db_version WHERE version_id >= 15;
		INSERT INTO goose_db_version (version_id, is_applied) VALUES (12, true);
		CREATE TABLE isolated_sessions (agent text);
		CREATE TABLE isolated_idempotency (agent text);
		CREATE TABLE isolated_usage (agent text)`); err != nil {
		t.Fatalf("the database as it was with the isolated agents = %v; want nil", err)
	}
	if err := migrations.Up(t.Context(), pool, sealer(t).Reseal); err != nil {
		t.Fatalf("migrations.Up over the tables of the isolated agents = %v; want nil", err)
	}
	if got := tables(t, pool); !slices.Equal(got, want) {
		t.Errorf("the tables after the migration = %v; want %v", got, want)
	}
}

func TestPipelineTheMigrationKeepsTheSecretsOfTheKeptConnectorsAndNoOther(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	connected, store := connectorspg.New(pool), newSecrets(t, pool)
	kept, err := connected.Add(t.Context(), connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP})
	if err != nil {
		t.Fatalf("Add(%q) = %v; want nil", "srv", err)
	}
	if _, err := pool.Exec(t.Context(), `DELETE FROM goose_db_version WHERE version_id >= 8;
		ALTER TABLE connectors DROP COLUMN package;
		ALTER TABLE secrets DROP COLUMN connector`); err != nil {
		t.Fatalf("the database as it was before the migration 8 = %v; want nil", err)
	}
	of, stays := []secrets.Name{secrets.Connector(kept.ID), secrets.OAuth(kept.ID)}, secrets.Channel("chat")
	for _, name := range append(slices.Clone(of), secrets.OAuth("gone"), stays) {
		seal(t, pool, name)
	}

	if err := migrations.Up(t.Context(), pool, sealer(t).Reseal); err != nil {
		t.Fatalf("migrations.Up over a connector with its secrets = %v; want nil", err)
	}

	for _, name := range append(slices.Clone(of), stays) {
		if got, err := store.Get(t.Context(), name); err != nil || got != "value of "+name.String() {
			t.Errorf("Get(%q) after the migration = %q, %v; want it as it was, nil", name, got, err)
		}
	}
	if got, err := store.Get(t.Context(), secrets.OAuth("gone")); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("Get(%q) of a secret of no connector after the migration = %q, %v; want %v", "oauth/gone", got, err, secrets.ErrNotFound)
	}
	if err := connected.Remove(t.Context(), kept); err != nil {
		t.Fatalf("Remove(%q) = %v; want nil", "srv", err)
	}
	for _, name := range of {
		if got, err := store.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get(%q) after the removal of its connector = %q, %v; want %v", name, got, err, secrets.ErrNotFound)
		}
	}
	if got, err := store.Get(t.Context(), stays); err != nil || got != "value of channel/chat" {
		t.Errorf("Get(%q) after the removal of a connector = %q, %v; want it as it was, nil", stays, got, err)
	}
}

func TestPipelineTheMigrationKeepsNoConnectionAndNoSecretOfOne(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	if _, err := pool.Exec(t.Context(), `DELETE FROM goose_db_version WHERE version_id >= 7;
		ALTER TABLE secrets DROP COLUMN connector;
		DROP TABLE connector_tools;
		CREATE TABLE connector_tools (
			connector text NOT NULL REFERENCES connectors (name) ON DELETE CASCADE, position integer NOT NULL, name text NOT NULL,
			description text NOT NULL, input_schema json NOT NULL, state text NOT NULL, PRIMARY KEY (connector, position));
		INSERT INTO connectors (name, title, url, transport, headers, connected_at) VALUES ('srv', 'Srv', 'https://srv.test/mcp', 'streamable-http', '[]', now());
		INSERT INTO connector_tools VALUES ('srv', 0, 'find', 'Finds', '{"type":"object"}', 'free');
		INSERT INTO users (owner) VALUES (true)`); err != nil {
		t.Fatalf("the database as it was before the migration 7 = %v; want nil", err)
	}
	kept, err := connectorspg.New(pool).Get(t.Context(), "srv")
	if err != nil {
		t.Fatalf("Get(%q) = %v; want nil", "srv", err)
	}
	store := newSecrets(t, pool)
	for _, name := range []secrets.Name{secrets.Connector(kept.ID), secrets.OAuth(kept.ID), secrets.Channel("chat")} {
		seal(t, pool, name)
	}

	if err := migrations.Up(t.Context(), pool, sealer(t).Reseal); err != nil {
		t.Fatalf("migrations.Up over a connector kept before = %v; want nil", err)
	}

	if list, err := connectorspg.New(pool).List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() of the connectors = %+v, %v; want none, nil", list, err)
	}
	columns, _ := schema(t, pool)
	want := []string{"connector_tools.connector text", "connector_tools.name text", "connector_tools.state text"}
	if got := slices.DeleteFunc(slices.Clone(columns), func(c string) bool { return !strings.HasPrefix(c, "connector_tools.") }); !slices.Equal(got, want) {
		t.Errorf("the columns of connector_tools = %v; want %v", got, want)
	}
	for _, name := range []secrets.Name{secrets.Connector(kept.ID), secrets.OAuth(kept.ID)} {
		if got, err := store.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get(%q) of the secrets = %q, %v; want %v", name, got, err, secrets.ErrNotFound)
		}
	}
	if got, err := store.Get(t.Context(), secrets.Channel("chat")); err != nil || got != "value of channel/chat" {
		t.Errorf("Get(%q) of the secrets = %q, %v; want it as it was, nil", "channel/chat", got, err)
	}
	if users := column[int64](t, pool, `SELECT count(*) FROM users WHERE owner`); !slices.Equal(users, []int64{1}) {
		t.Errorf("the owners after the migration are %v; want the one kept before", users)
	}
}

func TestPipelineMigration19AddsLanguageToUsersWithoutLosingExistingOwners(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	if _, err := pool.Exec(t.Context(), `DELETE FROM goose_db_version WHERE version_id >= 19;
		ALTER TABLE users DROP COLUMN language;
		INSERT INTO users (owner) VALUES (true)`); err != nil {
		t.Fatalf("the database before migration 19 = %v; want nil", err)
	}

	if err := migrations.Up(t.Context(), pool, sealer(t).Reseal); err != nil {
		t.Fatalf("migrations.Up over existing owner = %v; want nil", err)
	}

	var id, lang string
	if err := pool.QueryRow(t.Context(), `SELECT id::text, language FROM users WHERE owner`).Scan(&id, &lang); err != nil {
		t.Fatalf("query owner after migration 19 = %v; want nil", err)
	}
	if lang != "" {
		t.Errorf("owner language immediately after migration 19 = %q; want empty", lang)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE users SET language = 'ru' WHERE id = $1::uuid`, id); err != nil {
		t.Fatalf("update language = %v; want nil", err)
	}
	if err := pool.QueryRow(t.Context(), `SELECT language FROM users WHERE id = $1::uuid`, id).Scan(&lang); err != nil || lang != "ru" {
		t.Errorf("persisted language = %q, %v; want ru, nil", lang, err)
	}
}
