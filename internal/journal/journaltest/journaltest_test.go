package journaltest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/journal"
)

func TestTheJournalInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) journal.Journal { return New() })
}
