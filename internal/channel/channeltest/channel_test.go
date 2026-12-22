package channeltest_test

import (
	"fmt"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
)

func TestAPartOutsideTheTextIsAnErrorWithoutACall(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		messages, part int
	}{{messages: 1, part: 1}, {messages: 1, part: -1}, {messages: 2, part: 2}} {
		ch := channeltest.New("example")
		ch.Messages("Hi", c.messages)
		_, err := ch.Send(t.Context(), "4242", "Hi", c.part)
		if want := fmt.Sprintf("part %d is not a message of a text of %d", c.part, c.messages); err == nil || err.Error() != want {
			t.Errorf("Send of the part %d of a text of %d = %v; want %s", c.part, c.messages, err, want)
		}
		if calls := ch.Calls(); len(calls) != 0 {
			t.Errorf("Send of the part %d made the calls %q; want none", c.part, calls)
		}
	}
}
