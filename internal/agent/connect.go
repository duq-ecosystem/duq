package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Connectors runs a command of the core over the connectors with the words after it and returns the text that
// answers it.
type Connectors func(ctx context.Context, command string, words []string) (string, error)

// isConnectorCommand reports whether command is a command of the core over the connectors.
func isConnectorCommand(command string) bool {
	switch command {
	case "connect", "connectors", "key":
		return true
	}
	return false
}

// answerConnectors runs the connectors' command m of the owner in ch with the words after it, and sends the text that
// answers it to the address of m. Nothing of m is kept in the journal.
func (a *Agent) answerConnectors(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	words := strings.Fields(m.Text)
	text, err := a.connectors(ctx, m.Command, words[1:])
	if err != nil {
		return fmt.Errorf("message %s:%s: /%s: %w", ch.Name(), m.ID, m.Command, err)
	}
	return a.tell(ctx, ch, m, text)
}

// tell sends text to the address of the message m of ch.
func (a *Agent) tell(ctx context.Context, ch channel.Channel, m channel.Inbound, text string) error {
	if err := ch.Send(ctx, m.Address, text); err != nil {
		return fmt.Errorf("message %s:%s: send %q: %w", ch.Name(), m.ID, text, err)
	}
	return nil
}

// Tell sends the text to the owner's account in the default channel, outside any turn and past the journal. Start
// must have returned before.
func (a *Agent) Tell(ctx context.Context, text string) error {
	if err := a.channels[a.defaultChannel].Send(ctx, a.address, text); err != nil {
		return fmt.Errorf("send the owner a text: %w", err)
	}
	return nil
}
