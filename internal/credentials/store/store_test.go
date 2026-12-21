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

func TestTheEngineCredentialsAreTheirRowOfTheStoreAndNoOther(t *testing.T) {
	t.Parallel()
	secretStore := secretstest.New()
	if err := secretStore.Put(t.Context(), "channel/example", "abc-secret"); err != nil {
		t.Fatal(err)
	}
	if err := store.New(secretStore, "example").Save(t.Context(), "K"); err != nil {
		t.Fatal(err)
	}
	kept, keptErr := secretStore.Get(t.Context(), "engine/example")
	other, otherErr := secretStore.Get(t.Context(), "channel/example")
	if keptErr != nil || kept != "K" || otherErr != nil || other != "abc-secret" {
		t.Errorf("engine/example is %q, %v and channel/example %q, %v; want %q and %q", kept, keptErr, other, otherErr, "K", "abc-secret")
	}
}
