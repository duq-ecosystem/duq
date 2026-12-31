package integration

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	identitypg "github.com/duq-ecosystem/duq/internal/identity/postgres"
)

// Pipeline: The identity's contract holds for the double and for Postgres.
func TestTheIdentityInPostgresKeepsTheContract(t *testing.T) {
	t.Parallel()
	identitytest.Contract(t, func(t *testing.T) identity.Identity {
		t.Helper()
		return identitypg.New(migratedPool(t))
	})
}

// Pipeline: The allowlist's contract holds for the double and for Postgres.
func TestTheAllowlistInPostgresKeepsTheContract(t *testing.T) {
	t.Parallel()
	identitytest.AllowlistContract(t, func(t *testing.T) identity.Allowlist {
		t.Helper()
		return identitypg.New(migratedPool(t))
	})
}

func TestTheLocationsInPostgresKeepsTheContract(t *testing.T) {
	t.Parallel()
	identitytest.LocationsContract(t, func(t *testing.T) (identity.Locations, string) {
		t.Helper()
		store := identitypg.New(migratedPool(t))
		if err := store.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
			t.Fatal(err)
		}
		owner, _, ok, err := store.Owner(t.Context())
		if err != nil || !ok {
			t.Fatalf("Owner() = (%+v, %v, %v)", owner, ok, err)
		}
		return store, owner.ID
	})
}

// Pipeline: The database refuses a second owner.
func TestTheDatabaseRefusesASecondOwner(t *testing.T) {
	t.Parallel()
	pool := migratedPool(t)
	if err := identitypg.New(pool).PairOwner(t.Context(), identity.Account{Channel: "example", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(t.Context(), `INSERT INTO users (owner) VALUES (true)`); err == nil {
		t.Error("Exec(INSERT INTO users (owner) VALUES (true)) after PairOwner = nil; want the refusal of a second owner")
	}
	var owners int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM users WHERE owner`).Scan(&owners); err != nil {
		t.Fatal(err)
	}
	if owners != 1 {
		t.Errorf("SELECT count(*) FROM users WHERE owner = %d; want 1", owners)
	}
}
