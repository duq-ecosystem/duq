package enginetest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine/adapter"
)

// CredentialsContract runs the contract of adapter.Credentials on credentials, which keep nothing, as one sequence of
// steps, each followed by what is then loaded.
func CredentialsContract(t *testing.T, credentials adapter.Credentials) {
	t.Helper()
	ctx := t.Context()
	for _, step := range []struct {
		name string
		do   func() error
		want string
	}{
		{name: "nothing_kept", do: func() error { return nil }},
		{name: "removal_of_nothing", do: func() error { return credentials.Remove(ctx) }},
		{name: "saved_secret_loaded", do: func() error { return credentials.Save(ctx, "T") }, want: "T"},
		{name: "removed_secret_not_kept", do: func() error { return credentials.Remove(ctx) }},
	} {
		if err := step.do(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		secret, kept, err := credentials.Load(ctx)
		if err != nil || kept != (step.want != "") || secret != step.want {
			t.Fatalf("%s: Load() = %q, %v, %v; want %q, %v, nil", step.name, secret, kept, err, step.want, step.want != "")
		}
	}
}
