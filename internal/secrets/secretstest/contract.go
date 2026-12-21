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
		// want and wantErr are what Get of channel/example returns at the end.
		want    string
		wantErr error
	}{
		{name: "an absent secret is not found", run: func(*testing.T, secrets.Store) {}, wantErr: secrets.ErrNotFound},
		{name: "a put value is read back", run: func(t *testing.T, store secrets.Store) {
			put(t, store, "channel/example", "abc-secret")
		}, want: "abc-secret"},
		{name: "a put replaces the value", run: func(t *testing.T, store secrets.Store) {
			put(t, store, "channel/example", "old")
			put(t, store, "channel/example", "new")
		}, want: "new"},
		{name: "a deleted secret is not found", run: func(t *testing.T, store secrets.Store) {
			put(t, store, "channel/example", "abc-secret")
			remove(t, store, "channel/example")
		}, wantErr: secrets.ErrNotFound},
		{name: "deleting an absent secret is no error", run: func(t *testing.T, store secrets.Store) {
			remove(t, store, "channel/example")
		}, wantErr: secrets.ErrNotFound},
		{name: "put and delete leave another secret unchanged", run: func(t *testing.T, store secrets.Store) {
			put(t, store, "channel/example", "abc-secret")
			put(t, store, "engine/example", "K")
			remove(t, store, "engine/example")
		}, want: "abc-secret"},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			store := newStore(t)
			scenario.run(t, store)
			value, err := store.Get(t.Context(), "channel/example")
			if value != scenario.want || !errors.Is(err, scenario.wantErr) {
				t.Errorf("Get() = %q, %v; want %q, %v", value, err, scenario.want, scenario.wantErr)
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
