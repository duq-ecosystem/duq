package integration

import (
	"context"
	"testing"

	"github.com/duq-ecosystem/duq/internal/inbox"
	"github.com/duq-ecosystem/duq/internal/inbox/inboxtest"
	"github.com/duq-ecosystem/duq/internal/inbox/jetstream"
)

// TestTheInboxInJetStreamKeepsTheContract runs the contract against the adapter, each test in a stream and a subject
// of its own, which is deleted when the test ends.
func TestTheInboxInJetStreamKeepsTheContract(t *testing.T) {
	t.Parallel()
	inboxtest.Contract(t, func(t *testing.T) inbox.Inbox {
		js := newJetStream(t)
		stream := uniqueName(t, "TEST_INBOX_")
		in := jetstream.New(js, stream, "test.inbox."+stream, discard)
		if err := in.Open(t.Context()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := js.DeleteStream(context.Background(), stream); err != nil {
				t.Error(err)
			}
		})
		return in
	})
}
