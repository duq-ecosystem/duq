package integration

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/duq-ecosystem/duq/internal/secrets"
	secretspg "github.com/duq-ecosystem/duq/internal/secrets/postgres"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// storeKey is the DUQ_STORE_KEY of these tests.
var storeKey = strings.Repeat("0123456789abcdef", 4)

// sealer returns the sealer of storeKey.
func sealer(t *testing.T) *secretspg.Sealer {
	t.Helper()
	sealer, err := secretspg.NewSealer("DUQ_STORE_KEY", storeKey)
	if err != nil {
		t.Fatal(err)
	}
	return sealer
}

// newSecrets returns the store of secrets on the database of pool.
func newSecrets(t *testing.T, pool *pgxpool.Pool) *secretspg.Store {
	t.Helper()
	return secretspg.New(pool, sealer(t))
}

// Pipeline: The secrets' contract holds for the double and for Postgres.
func TestTheSecretsInPostgresKeepTheContract(t *testing.T) {
	t.Parallel()
	secretstest.Contract(t, func(t *testing.T) secrets.Store {
		t.Helper()
		return newSecrets(t, migratedPool(t))
	})
}

// Pipeline: A value is read back and is not stored readable.
func TestAValueIsReadBackAndIsNotStoredReadable(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	store := newSecrets(t, pool)
	if err := store.Put(t.Context(), secrets.Channel("example"), "abc-secret"); err != nil {
		t.Fatal(err)
	}
	value, err := store.Get(t.Context(), secrets.Channel("example"))
	if err != nil || value != "abc-secret" {
		t.Errorf("Get(%q) = %q, %v; want %q, nil", secrets.Channel("example"), value, err, "abc-secret")
	}
	var sealed []byte
	if err := pool.QueryRow(t.Context(), `SELECT sealed FROM secrets WHERE name = 'channel/example'`).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("abc-secret")) {
		t.Errorf("the column sealed of channel/example after Put = %q; want it without the value", sealed)
	}
}
