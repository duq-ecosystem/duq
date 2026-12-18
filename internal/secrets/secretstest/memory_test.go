package secretstest_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

func TestMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	secretstest.Run(t, func(*testing.T) secrets.Store { return secretstest.NewMemory() })
}
