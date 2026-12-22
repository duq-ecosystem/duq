package agent

import (
	"context"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Tell sends the text to the owner's account in the default channel, outside any turn and past the journal. Before
// Start has returned it is an error.
func (a *Agent) Tell(ctx context.Context, text string) error {
	if a.started == nil {
		return errNotStarted
	}
	at := a.started.place
	if err := send(ctx, a.channels[at.channel], at.address, text); err != nil {
		return fmt.Errorf("send the owner a text: %w", err)
	}
	return nil
}

// send sends text, which no journal records, to the address through ch one message at a time.
func send(ctx context.Context, ch channel.Channel, address, text string) error {
	for part := 0; ; part++ {
		if more, err := ch.Send(ctx, address, text, part); err != nil || !more {
			return err
		}
	}
}
