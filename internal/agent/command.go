package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
)

// choose runs the command of the press p on a choice in ch, which arrived as m, whose identifier is
// <command>:<argument>, with the argument, when the owner, byOwner, pressed it; any other press is ignored.
func (in *intake) choose(ctx context.Context, ch channel.Channel, m channel.Inbound, p channel.ChoicePress, byOwner bool) error {
	name, argument, found := strings.Cut(p.ID, ":")
	if c, ok := in.commands[name]; byOwner && found && ok {
		return in.runCommand(ctx, ch, m, c, []string{argument})
	}
	return nil
}

// runCommand runs the command c called by the message or press m of the owner in ch with the words, replying to the
// address of m; its error names m and c.
func (in *intake) runCommand(ctx context.Context, ch channel.Channel, m channel.Inbound, c command.Command, words []string) error {
	id := origin(ch, m.ID)
	replyTo := func(ctx context.Context, r command.Reply) error { return in.reply(ctx, ch, m, c.Name(), r) }
	if err := c.Run(ctx, command.Call{ID: id, Words: words, Reply: replyTo}); err != nil {
		return fmt.Errorf("message %s: /%s: %w", id, c.Name(), err)
	}
	return nil
}

// reply sends r, a reply of the core, to the address of the message m of ch, and logs a reply that cannot be sent: the
// message counts as handled, and nil is returned.
func (in *intake) reply(ctx context.Context, ch channel.Channel, m channel.Inbound, name string, r command.Reply) error {
	if err := sendReply(ctx, ch, m.Address, name, r); err != nil {
		in.log.Error("reply not sent", "request_id", origin(ch, m.ID), "error", err)
	}
	return nil
}

// sendReply sends r to the address in ch: in a channel with choices, its text with its choices, if any, as buttons
// that call the command name again; otherwise its text followed by its plain line.
func sendReply(ctx context.Context, ch channel.Channel, address, name string, r command.Reply) error {
	choices, ok := ch.(channel.Choices)
	switch {
	case ok && len(r.Choices) > 0:
		buttons := make([]channel.Choice, 0, len(r.Choices))
		for _, c := range r.Choices {
			buttons = append(buttons, channel.Choice{ID: name + ":" + c.Argument, Label: c.Label})
		}
		return choices.SendChoices(ctx, address, r.Text, buttons)
	case ok || r.Plain == "":
		return send(ctx, ch, address, r.Text)
	}
	return send(ctx, ch, address, r.Text+"\n"+r.Plain)
}

// send sends text, which no journal records, to the address through ch one message at a time.
func send(ctx context.Context, ch channel.Channel, address, text string) error {
	for part := 0; ; part++ {
		if more, err := ch.Send(ctx, address, text, part); err != nil || !more {
			return err
		}
	}
}
