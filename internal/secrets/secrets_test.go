package secrets_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// TestTheNamesOfTheSecretsAreTheStoredOnes shows Pipeline: The names of the secrets are the stored ones.
func TestTheNamesOfTheSecretsAreTheStoredOnes(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ call, got, want string }{
		{call: `Channel("telegram")`, got: secrets.Channel("telegram"), want: "channel/telegram"},
		{call: `Engine("native")`, got: secrets.Engine("native"), want: "engine/native"},
		{call: `Node("home")`, got: secrets.Node("home"), want: "node/home"},
		{call: `Connector("notion")`, got: secrets.Connector("notion"), want: "connector/notion"},
		{call: `OAuth("notion")`, got: secrets.OAuth("notion"), want: "oauth/notion"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q; want %q", c.call, c.got, c.want)
		}
	}
}
