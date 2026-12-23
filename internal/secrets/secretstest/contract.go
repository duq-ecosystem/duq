package secretstest

import (
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// Contract runs the contract of secrets.Store, each case on an empty store that newStore returns, of a database that
// keeps no connector.
func Contract(t *testing.T, newStore func(t *testing.T) secrets.Store) {
	t.Helper()
	scenarios := []struct {
		name string
		run  func(t *testing.T, store secrets.Store)
		// want and wantErr are what Get of the credential of the channel example returns at the end.
		want    string
		wantErr error
	}{
		{name: "an_absent_secret_is_not_found", run: func(*testing.T, secrets.Store) {}, wantErr: secrets.ErrNotFound},
		{name: "a_put_value_is_read_back", run: func(t *testing.T, store secrets.Store) {
			put(t, store, secrets.Channel("example"), "abc-secret")
		}, want: "abc-secret"},
		{name: "a_put_replaces_the_value", run: func(t *testing.T, store secrets.Store) {
			put(t, store, secrets.Channel("example"), "old")
			put(t, store, secrets.Channel("example"), "new")
		}, want: "new"},
		{name: "a_deleted_secret_is_not_found", run: func(t *testing.T, store secrets.Store) {
			put(t, store, secrets.Channel("example"), "abc-secret")
			remove(t, store, secrets.Channel("example"))
		}, wantErr: secrets.ErrNotFound},
		{name: "deleting_an_absent_secret_is_no_error", run: func(t *testing.T, store secrets.Store) {
			remove(t, store, secrets.Channel("example"))
		}, wantErr: secrets.ErrNotFound},
		{name: "put_and_delete_leave_another_secret_unchanged", run: func(t *testing.T, store secrets.Store) {
			put(t, store, secrets.Channel("example"), "abc-secret")
			put(t, store, secrets.Engine("example"), "K")
			remove(t, store, secrets.Engine("example"))
		}, want: "abc-secret"},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			store := newStore(t)
			scenario.run(t, store)
			value, err := store.Get(t.Context(), secrets.Channel("example"))
			if value != scenario.want || !errors.Is(err, scenario.wantErr) {
				t.Errorf("Get(%q) = %q, %v; want %q, %v", secrets.Channel("example"), value, err, scenario.want, scenario.wantErr)
			}
		})
	}
	t.Run("the_secret_of_a_connector_that_is_not_kept_is_refused", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		for _, name := range []secrets.Name{secrets.Connector("a"), secrets.OAuth("a")} {
			if err := store.Put(t.Context(), name, "value"); !errors.Is(err, secrets.ErrNoConnector) {
				t.Errorf("Put(%q) with no connector kept = %v; want %v", name, err, secrets.ErrNoConnector)
			}
			if value, err := store.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
				t.Errorf("Get(%q) after the refused Put = %q, %v; want %v", name, value, err, secrets.ErrNotFound)
			}
		}
	})
}

func put(t *testing.T, store secrets.Store, name secrets.Name, value string) {
	t.Helper()
	if err := store.Put(t.Context(), name, value); err != nil {
		t.Fatalf("Put(%q, %q) = %v; want nil", name, value, err)
	}
}

func remove(t *testing.T, store secrets.Store, name secrets.Name) {
	t.Helper()
	if err := store.Delete(t.Context(), name); err != nil {
		t.Fatalf("Delete(%q) = %v; want nil", name, err)
	}
}
