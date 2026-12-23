package journaltest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/journal"
)

// Pipeline: An event that holds the escape of the zero character is appended and read back.
func TestTheJournalInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) journal.Journal { return New() })
}
