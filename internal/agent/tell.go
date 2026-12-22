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
	if err := send(ctx, a.channels[at.channel], at.address, text, 0, nil); err != nil {
		return fmt.Errorf("send the owner a text: %w", err)
	}
	return nil
}

// send sends text to the address through ch one message at a time, from the message from on, and has sent, when it is
// not nil, take each message that has a later one before the next is sent.
func send(ctx context.Context, ch channel.Channel, address, text string, from int, sent func() error) error {
	for part := from; ; part++ {
		more, err := ch.Send(ctx, address, text, part)
		if err != nil || !more {
			return err
		}
		if sent != nil {
			if err := sent(); err != nil {
				return err
			}
		}
	}
}
