package triggerstest_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/triggers"
	"github.com/duq-ecosystem/duq/internal/triggers/triggerstest"
)

// Pipeline: The store of triggers keeps its contract in memory and on Postgres
func TestMemoryStoreContract(t *testing.T) {
	t.Parallel()
	triggerstest.Contract(t, func(t *testing.T) triggers.Store {
		t.Helper()
		return triggerstest.New()
	})
}
