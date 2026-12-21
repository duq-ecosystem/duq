package store_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/credentials/store"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestTheEngineCredentialsLoadWhatWasSaved(t *testing.T) {
	t.Parallel()
	credentials := store.New(secretstest.New(), "example")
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
	secret, kept, err := store.New(secretstest.New(), "example").Load(t.Context())
	if err != nil || kept {
		t.Errorf("Load returns %q, %v, %v; want nothing kept and no error", secret, kept, err)
	}
}

func TestRemovedEngineCredentialsAreNoLongerKept(t *testing.T) {
	t.Parallel()
	credentials := store.New(secretstest.New(), "example")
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
	if err := secretStore.Put(t.Context(), "channel/example", "abc-secret"); err != nil {
		t.Fatal(err)
	}
	credentials := store.New(secretStore, "example")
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
	if value, err := secretStore.Get(t.Context(), "channel/example"); err != nil || value != "abc-secret" {
		t.Errorf("channel/example is %q, %v; want %q", value, err, "abc-secret")
	}
}
