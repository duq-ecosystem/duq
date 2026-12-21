package secrets_test

import (
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets"
)

func TestTheNamesOfTheSecretsAreTheStoredOnes(t *testing.T) {
	t.Parallel()
	got := []string{secrets.Channel("telegram"), secrets.Engine("native"), secrets.Node("home"), secrets.Connector("notion"), secrets.OAuth("notion")}
	if want := []string{"channel/telegram", "engine/native", "node/home", "connector/notion", "oauth/notion"}; !slices.Equal(got, want) {
		t.Errorf("names %q, want %q", got, want)
	}
}
