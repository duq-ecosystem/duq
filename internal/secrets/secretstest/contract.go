package secretstest

import (
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Contract runs the contract of secrets.Store, each case on an empty store that newStore returns.
func Contract(t *testing.T, newStore func(t *testing.T) secrets.Store) {
	t.Helper()
	scenarios := []struct {
		name string
		run  func(t *testing.T, store secrets.Store)
		// want is the value Get of channel/example returns at the end, "" for ErrNotFound.
		want string
	}{
		{"an absent secret is not found", func(*testing.T, secrets.Store) {}, ""},
		{"a put value is read back", func(t *testing.T, store secrets.Store) {
			put(t, store, "channel/example", "abc-secret")
		}, "abc-secret"},
		{"a put replaces the value", func(t *testing.T, store secrets.Store) {
			put(t, store, "channel/example", "old")
			put(t, store, "channel/example", "new")
		}, "new"},
		{"a deleted secret is not found", func(t *testing.T, store secrets.Store) {
			put(t, store, "channel/example", "abc-secret")
			remove(t, store, "channel/example")
		}, ""},
		{"deleting an absent secret is no error", func(t *testing.T, store secrets.Store) {
			remove(t, store, "channel/example")
		}, ""},
		{"put and delete leave another secret unchanged", func(t *testing.T, store secrets.Store) {
			put(t, store, "channel/example", "abc-secret")
			put(t, store, "engine/example", "K")
			remove(t, store, "engine/example")
		}, "abc-secret"},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			store := newStore(t)
			scenario.run(t, store)
			value, err := store.Get(t.Context(), "channel/example")
			if scenario.want == "" && !errors.Is(err, secrets.ErrNotFound) || scenario.want != "" && (err != nil || value != scenario.want) {
				t.Errorf("Get returns %q, %v; want %q (ErrNotFound for none)", value, err, scenario.want)
			}
		})
	}
}

func put(t *testing.T, store secrets.Store, name, value string) {
	t.Helper()
	if err := store.Put(t.Context(), name, value); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, store secrets.Store, name string) {
	t.Helper()
	if err := store.Delete(t.Context(), name); err != nil {
		t.Fatal(err)
	}
}
