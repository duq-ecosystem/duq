package secretstest_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// Pipeline: A deleted secret is not found.
// Pipeline: The secret of a connector that is not kept is refused.
func TestMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	secretstest.Contract(t, func(*testing.T) secrets.Store { return secretstest.New() })
}
