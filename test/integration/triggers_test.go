package integration

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/triggers"
	triggerspg "github.com/duq-ecosystem/duq/internal/triggers/postgres"
	"github.com/duq-ecosystem/duq/internal/triggers/triggerstest"
)

// Pipeline: The store of triggers keeps its contract in memory and on Postgres
func TestTheTriggersInPostgresKeepTheContract(t *testing.T) {
	t.Parallel()
	triggerstest.Contract(t, func(t *testing.T) triggers.Store {
		t.Helper()
		return triggerspg.New(migratedPool(t))
	})
}
