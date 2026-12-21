package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
)

// choose runs the command of the press m on a choice in ch, whose identifier is <command>:<argument>, with the
// argument, when the owner, byOwner, pressed it; any other press is ignored.
func (a *Agent) choose(ctx context.Context, ch channel.Channel, m channel.Inbound, byOwner bool) error {
	name, argument, found := strings.Cut(m.Choice.ID, ":")
	if !byOwner || !found {
		return nil
	}
	c, ok := a.commands[name]
	if !ok {
		return a.chooseEngine(ctx, ch, m)
	}
	return a.runCommand(ctx, ch, m, c, []string{argument})
}

// runCommand runs the command c called by the message or press m of the owner in ch with the words, replying to the
// address of m; its error names m and c.
func (a *Agent) runCommand(ctx context.Context, ch channel.Channel, m channel.Inbound, c command.Command, words []string) error {
	err := c.Run(ctx, command.Call{
		ID:    ch.Name() + ":" + m.ID,
		Words: words,
		Reply: func(ctx context.Context, r command.Reply) error { return reply(ctx, ch, m.Address, c.Name(), r) },
	})
	if err != nil {
		return fmt.Errorf("message %s:%s: /%s: %w", ch.Name(), m.ID, c.Name(), err)
	}
	return nil
}

// reply sends r to the address in ch: in a channel with choices, its choices as buttons that call the command name
// again; otherwise its text followed by its plain line.
func reply(ctx context.Context, ch channel.Channel, address, name string, r command.Reply) error {
	if choices, ok := ch.(channel.Choices); ok && len(r.Choices) > 0 {
		buttons := make([]channel.Choice, 0, len(r.Choices))
		for _, c := range r.Choices {
			buttons = append(buttons, channel.Choice{ID: name + ":" + c.Argument, Label: c.Label})
		}
		return choices.SendChoices(ctx, address, r.Text, buttons)
	}
	if r.Plain != "" {
		return ch.Send(ctx, address, r.Text+"\n"+r.Plain)
	}
	return ch.Send(ctx, address, r.Text)
}
