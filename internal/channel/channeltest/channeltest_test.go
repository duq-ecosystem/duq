package channeltest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/channel"
)

func TestPipelineTheChannelInMemoryKeepsTheContract(t *testing.T) {
	t.Parallel()
	for name, view := range map[string]func(*Channel) channel.Channel{
		"plain": (*Channel).Plain, "approvals": (*Channel).Approvals, "choices": (*Channel).Choices, "drafts": (*Channel).Drafts,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			Contract(t, func(*testing.T) (channel.Channel, Platform) {
				c := New("memory")
				return view(c), c
			})
		})
	}
}
