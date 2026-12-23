package journaltest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/journal"
)

// Pipeline: An event that holds the escape of the zero character is appended and read back.
// Pipeline: An append with a held origin adds none of its events.
// Pipeline: An append in an ended context appends nothing and returns the context's error.
// Pipeline: The double of every port of core keeps its contract.
// Pipeline: The doubles keep their contracts and serve their consumers as before.
func TestTheJournalInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) journal.Journal { return New() })
}
