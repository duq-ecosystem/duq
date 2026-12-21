package telegram

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestPipelineAnAddressThatIsNotAChatIdentifierIsRefusedWithoutACall(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, named string
		call        func(c *Channel) error
	}{
		{name: "Send", named: "abc", call: func(c *Channel) error { return c.Send(t.Context(), "abc", "Hi") }},
		{name: "SendChoices", named: "abc", call: func(c *Channel) error {
			return c.SendChoices(t.Context(), "abc", "Hi", []channel.Choice{{ID: "engine:claude", Label: "claude"}})
		}},
		{name: "SendApproval", named: "abc", call: func(c *Channel) error {
			_, err := c.SendApproval(t.Context(), "abc", channel.ApprovalCard{ID: "1-1", Tool: "x"})
			return err
		}},
		{name: "ResolveApproval", named: "abc", call: func(c *Channel) error { return c.ResolveApproval(t.Context(), "abc", "99") }},
		{name: "resolve_approval_of_a_message_that_is_not_a_number", named: "bad", call: func(c *Channel) error {
			return c.ResolveApproval(t.Context(), "4242", "bad")
		}},
		{name: "Draft", named: "abc", call: func(c *Channel) error { return c.Draft(t.Context(), "abc", 7, channel.Draft{Text: "Hi"}) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ch, r := recording(t, sentMessages())
			if err := c.call(ch); err == nil || !strings.Contains(err.Error(), `"`+c.named+`"`) {
				t.Errorf("%s returned %v; want an error that names %q", c.name, err, c.named)
			}
			if calls := r.Calls(); len(calls) != 0 {
				t.Errorf("%s made the calls %+v; want none", c.name, calls)
			}
		})
	}
}
