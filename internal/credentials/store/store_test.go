package store_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/credentials/store"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestTheEngineCredentialsLoadWhatWasSaved(t *testing.T) {
	t.Parallel()
	credentials := store.New(secretstest.New(), "native")
	if err := credentials.Save(t.Context(), "K"); err != nil {
		t.Fatal(err)
	}
	secret, kept, err := credentials.Load(t.Context())
	if err != nil || !kept || secret != "K" {
		t.Errorf("Load returns %q, %v, %v; want %q kept", secret, kept, err, "K")
	}
}

func TestTheEngineCredentialsOfAnEmptyStoreReportThatNothingIsKept(t *testing.T) {
	t.Parallel()
	secret, kept, err := store.New(secretstest.New(), "native").Load(t.Context())
	if err != nil || kept {
		t.Errorf("Load returns %q, %v, %v; want nothing kept and no error", secret, kept, err)
	}
}

func TestRemovedEngineCredentialsAreNoLongerKept(t *testing.T) {
	t.Parallel()
	credentials := store.New(secretstest.New(), "native")
	if err := credentials.Save(t.Context(), "K"); err != nil {
		t.Fatal(err)
	}
	if err := credentials.Remove(t.Context()); err != nil {
		t.Fatal(err)
	}
	if secret, kept, err := credentials.Load(t.Context()); err != nil || kept {
		t.Errorf("Load after Remove returns %q, %v, %v; want nothing kept", secret, kept, err)
	}
}

func TestTheEngineCredentialsAreOneRowOfTheStore(t *testing.T) {
	t.Parallel()
	secretStore := secretstest.New()
	if err := secretStore.Put(t.Context(), "channel/telegram", "abc-secret"); err != nil {
		t.Fatal(err)
	}
	credentials := store.New(secretStore, "native")
	if err := credentials.Save(t.Context(), "K"); err != nil {
		t.Fatal(err)
	}
	if secret, kept, err := credentials.Load(t.Context()); err != nil || !kept || secret != "K" {
		t.Errorf("the first Load returns %q, %v, %v; want %q kept", secret, kept, err, "K")
	}
	if err := credentials.Remove(t.Context()); err != nil {
		t.Fatal(err)
	}
	if secret, kept, err := credentials.Load(t.Context()); err != nil || kept {
		t.Errorf("the second Load returns %q, %v, %v; want nothing kept", secret, kept, err)
	}
	if value, err := secretStore.Get(t.Context(), "channel/telegram"); err != nil || value != "abc-secret" {
		t.Errorf("channel/telegram is %q, %v; want %q", value, err, "abc-secret")
	}
}
