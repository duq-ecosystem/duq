package secrets_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

// TestTheNamesOfTheSecretsAreKindSlashName holds the names the rows of an installation are already kept under.
func TestTheNamesOfTheSecretsAreKindSlashName(t *testing.T) {
	t.Parallel()
	for got, want := range map[string]string{
		secrets.Channel("telegram"): "channel/telegram", secrets.Engine("native"): "engine/native",
		secrets.Node("server"): "node/server", secrets.Connector("docs"): "connector/docs", secrets.OAuth("docs"): "oauth/docs",
	} {
		if got != want {
			t.Errorf("the name is %q, want %q", got, want)
		}
	}
}
