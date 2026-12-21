package enginetest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// CredentialsContract runs the contract of adapter.Credentials on keepers that newCredentials returns, each keeping
// nothing.
func CredentialsContract(t *testing.T, newCredentials func(t *testing.T) adapter.Credentials) {
	t.Helper()
	for _, c := range []struct {
		name string
		// saved is saved before the removal, when it is not empty.
		saved   string
		removed bool
		want    string
		kept    bool
	}{
		{name: "nothing is kept"},
		{name: "a saved secret is loaded", saved: "T", want: "T", kept: true},
		{name: "a removed secret is no longer kept", saved: "T", removed: true},
		{name: "a removal of nothing is no error", removed: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			credentials := newCredentials(t)
			if c.saved != "" {
				if err := credentials.Save(t.Context(), c.saved); err != nil {
					t.Fatalf("Save: %v", err)
				}
			}
			if c.removed {
				if err := credentials.Remove(t.Context()); err != nil {
					t.Fatalf("Remove: %v", err)
				}
			}
			secret, kept, err := credentials.Load(t.Context())
			if err != nil || kept != c.kept || secret != c.want {
				t.Errorf("Load = %q, %v, %v; want %q, %v, nil", secret, kept, err, c.want, c.kept)
			}
		})
	}
}
