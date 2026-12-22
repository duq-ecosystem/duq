package main

import (
	"context"
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
)

// unprepared is an identity whose tables exist only once the migrations are applied.
type unprepared struct {
	identity.Identity
	prepared *bool
}

func (u unprepared) Owner(ctx context.Context) (identity.User, []identity.Account, bool, error) {
	if !*u.prepared {
		return identity.User{}, nil, false, errors.New(`relation "users" does not exist`)
	}
	return u.Identity.Owner(ctx)
}

// Pipeline: Pairing status on a database nothing has prepared.
func TestPairingStatusOnADatabaseNothingHasPrepared(t *testing.T) {
	t.Parallel()
	prepared := false
	open := inMemory(unprepared{Identity: identitytest.New(), prepared: &prepared}, keptCredential(t))
	inMemoryDatabase := open.database
	open.database = func(ctx context.Context, dsn, storeKey string) (database, error) {
		db, err := inMemoryDatabase(ctx, dsn, storeKey)
		db.migrate = func(context.Context) error {
			prepared = true
			return nil
		}
		return db, err
	}

	if r := runCoreWith(t, open, "rev", coreEnvironment(t), "pair", "--status"); r != (ran{code: 3}) {
		t.Errorf("duq pair --status on a database without its tables left %+v; want 3 and nothing printed", r)
	}
}
