package secretstest

import (
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Contract runs the contract of secrets.Store, each case on an empty store that newStore returns.
func Contract(t *testing.T, newStore func(t *testing.T) secrets.Store) {
	t.Helper()
	t.Run("an absent secret is not found", func(t *testing.T) {
		t.Parallel()
		value, err := newStore(t).Get(t.Context(), "channel/telegram")
		if !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get of an absent secret returns %q, %v; want ErrNotFound", value, err)
		}
	})
	t.Run("a put value is read back", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		put(t, store, "channel/telegram", "abc-secret")
		expect(t, store, "channel/telegram", "abc-secret")
	})
	t.Run("a put replaces the value", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		put(t, store, "channel/telegram", "old")
		put(t, store, "channel/telegram", "new")
		expect(t, store, "channel/telegram", "new")
	})
	t.Run("a deleted secret is not found", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		put(t, store, "channel/telegram", "abc-secret")
		if err := store.Delete(t.Context(), "channel/telegram"); err != nil {
			t.Fatal(err)
		}
		if value, err := store.Get(t.Context(), "channel/telegram"); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get of a deleted secret returns %q, %v; want ErrNotFound", value, err)
		}
	})
	t.Run("deleting an absent secret is no error", func(t *testing.T) {
		t.Parallel()
		if err := newStore(t).Delete(t.Context(), "channel/telegram"); err != nil {
			t.Errorf("Delete of an absent secret returns %v", err)
		}
	})
	t.Run("put and delete leave another secret unchanged", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		put(t, store, "channel/telegram", "abc-secret")
		put(t, store, "engine/native", "K")
		if err := store.Delete(t.Context(), "engine/native"); err != nil {
			t.Fatal(err)
		}
		expect(t, store, "channel/telegram", "abc-secret")
	})
}

func put(t *testing.T, store secrets.Store, name, value string) {
	t.Helper()
	if err := store.Put(t.Context(), name, value); err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, store secrets.Store, name, want string) {
	t.Helper()
	value, err := store.Get(t.Context(), name)
	if err != nil || value != want {
		t.Errorf("Get(%q) returns %q, %v; want %q", name, value, err, want)
	}
}
