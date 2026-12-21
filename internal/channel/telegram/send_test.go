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
		{"Send", "abc", func(c *Channel) error { return c.Send(t.Context(), "abc", "Hi") }},
		{"SendChoices", "abc", func(c *Channel) error {
			return c.SendChoices(t.Context(), "abc", "Hi", []channel.Choice{{ID: "engine:claude", Label: "claude"}})
		}},
		{"SendApproval", "abc", func(c *Channel) error {
			_, err := c.SendApproval(t.Context(), "abc", channel.ApprovalCard{ID: "1-1", Tool: "x"})
			return err
		}},
		{"ResolveApproval", "abc", func(c *Channel) error { return c.ResolveApproval(t.Context(), "abc", "99") }},
		{"ResolveApproval of a message that is not a number", "bad", func(c *Channel) error {
			return c.ResolveApproval(t.Context(), "4242", "bad")
		}},
		{"Draft", "abc", func(c *Channel) error { return c.Draft(t.Context(), "abc", 7, channel.Draft{Text: "Hi"}) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ch, r := recording(t, sentMessages())
			if err := c.call(ch); err == nil || !strings.Contains(err.Error(), `"`+c.named+`"`) {
				t.Errorf("the call returned %v, want an error that names %q", err, c.named)
			}
			if calls := r.Calls(); len(calls) != 0 {
				t.Errorf("the calls are %+v, want none", calls)
			}
		})
	}
}
