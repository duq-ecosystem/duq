package main

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestTheEngineCredentialsLoadWhatWasSaved(t *testing.T) {
	t.Parallel()
	credentials := engineCredentials(secretstest.NewMemory(), "native")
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
	secret, kept, err := engineCredentials(secretstest.NewMemory(), "native").Load(t.Context())
	if err != nil || kept {
		t.Errorf("Load returns %q, %v, %v; want nothing kept and no error", secret, kept, err)
	}
}

func TestRemovedEngineCredentialsAreNoLongerKept(t *testing.T) {
	t.Parallel()
	credentials := engineCredentials(secretstest.NewMemory(), "native")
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
	store := secretstest.NewMemory()
	if err := store.Put(t.Context(), "channel/telegram", "abc-secret"); err != nil {
		t.Fatal(err)
	}
	credentials := engineCredentials(store, "native")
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
	if value, err := store.Get(t.Context(), "channel/telegram"); err != nil || value != "abc-secret" {
		t.Errorf("channel/telegram is %q, %v; want %q", value, err, "abc-secret")
	}
}
