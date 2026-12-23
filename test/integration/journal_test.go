package integration

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/journal/postgres"
)

// Pipeline: Events appended in one call read back in rising order.
// Pipeline: The journal's contract holds for the double and for Postgres.
// Pipeline: Turns returns turns newest first and by single turn.
func TestTheJournalInPostgresKeepsTheContract(t *testing.T) {
	t.Parallel()
	journaltest.Contract(t, func(t *testing.T) journal.Journal {
		t.Helper()
		return postgres.New(migratedPool(t))
	})
}
