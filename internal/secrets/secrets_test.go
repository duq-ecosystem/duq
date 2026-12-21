package secrets_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

func TestTheNamesOfTheSecretsAreTheStoredOnes(t *testing.T) {
	t.Parallel()
	for _, name := range []struct{ got, want string }{
		{secrets.Channel("telegram"), "channel/telegram"},
		{secrets.Engine("native"), "engine/native"},
		{secrets.Node("home"), "node/home"},
		{secrets.Connector("notion"), "connector/notion"},
		{secrets.OAuth("notion"), "oauth/notion"},
	} {
		if name.got != name.want {
			t.Errorf("name %q, want %q", name.got, name.want)
		}
	}
}
