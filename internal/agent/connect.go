package agent

import (
	"context"
	"fmt"
)

// Tell sends the text to the owner's account in the default channel, outside any turn and past the journal. Start
// must have returned before.
func (a *Agent) Tell(ctx context.Context, text string) error {
	if err := a.channels[a.place.channel].Send(ctx, a.place.address, text); err != nil {
		return fmt.Errorf("send the owner a text: %w", err)
	}
	return nil
}
