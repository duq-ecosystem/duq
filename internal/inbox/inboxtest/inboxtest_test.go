package inboxtest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/inbox"
)

func TestTheInboxInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	Contract(t, func(*testing.T) inbox.Inbox { return New() })
}
