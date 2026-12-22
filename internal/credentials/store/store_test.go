package store_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/credentials/store"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestTheStoreKeepsTheContract(t *testing.T) {
	t.Parallel()
	enginetest.CredentialsContract(t, func(*testing.T) adapter.Credentials { return store.New(secretstest.New(), "example") })
}

func TestTheEngineCredentialsAreTheirRowOfTheStoreAndNoOther(t *testing.T) {
	t.Parallel()
	secretStore := secretstest.New()
	if err := secretStore.Put(t.Context(), secrets.Channel("example"), "abc-secret"); err != nil {
		t.Fatal(err)
	}
	if err := store.New(secretStore, "example").Save(t.Context(), "K"); err != nil {
		t.Fatalf("Save(%q) = %v; want nil", "K", err)
	}
	kept, keptErr := secretStore.Get(t.Context(), secrets.Engine("example"))
	other, otherErr := secretStore.Get(t.Context(), secrets.Channel("example"))
	if keptErr != nil || kept != "K" || otherErr != nil || other != "abc-secret" {
		t.Errorf("after Save, Get(engine/example) = %q, %v and Get(channel/example) = %q, %v; want %q, nil and %q, nil", kept, keptErr, other, otherErr, "K", "abc-secret")
	}
}
