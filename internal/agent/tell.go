package agent

import (
	"context"
	"errors"
	"fmt"
)

// Tell sends the text to the owner's account in the default channel, outside any turn and past the journal. Before
// Start has returned it is an error.
func (a *Agent) Tell(ctx context.Context, text string) error {
	if a.started == nil {
		return errors.New("agent: Tell before Start")
	}
	at := a.started.place
	if err := a.channels[at.channel].Send(ctx, at.address, text); err != nil {
		return fmt.Errorf("send the owner a text: %w", err)
	}
	return nil
}
