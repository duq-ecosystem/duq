package agent

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
)

// commands runs the commands of the core, each when the runner reaches it in the journal's order.
type commands struct {
	log *slog.Logger
	// commands are the commands of the core by name.
	commands map[string]command.Command
	channels map[string]channel.Channel
	ledger   *ledger
}

// run answers the command c, replying to the address it was called from, and appends its end. An error of the
// command, whatever it is, is logged and told to the owner and ends with the command; the error run returns is the
// journal's, or names a channel the core does not run. A command the core's stop cut short has ended ctx, in which
// the journal appends no end.
func (cs *commands) run(ctx context.Context, c *call) error {
	ch, ok := cs.channels[c.Channel]
	if !ok {
		return fmt.Errorf("command %s names the channel %q, which the core does not run", c.origin, c.Channel)
	}
	replyTo := func(ctx context.Context, r command.Reply) { reply(ctx, cs.log, ch, c.origin, c.Address, c.Command, r) }
	if err := cs.answer(ctx, c, replyTo); err != nil {
		cs.log.Error("command failed", "request_id", c.origin, "command", c.Command, "error", err)
		replyTo(ctx, command.Reply{Text: "/" + c.Command + " failed: " + err.Error()})
	}
	return cs.ledger.end(ctx, c.origin)
}

// answer runs the command c with the words of its call. A command whose words the core does not hold was called
// before the core started: it is not run, and it answers the call itself when it is a command.Resumer, or the owner
// is told that it was not finished.
func (cs *commands) answer(ctx context.Context, c *call, replyTo func(context.Context, command.Reply)) error {
	if words, held := cs.ledger.words(c.origin); held {
		return cs.commands[c.Command].Run(ctx, command.Call{ID: c.origin, Words: words, Reply: replyTo})
	}
	if resumer, ok := cs.commands[c.Command].(command.Resumer); ok {
		return resumer.Resume(ctx, command.Call{ID: c.origin, Reply: replyTo})
	}
	replyTo(ctx, command.Reply{Text: "/" + c.Command + " was not finished: Duq restarted. Send it again."})
	return nil
}

// reply sends r, a reply of the core, to the address in ch of the message or press origin: in a channel with choices,
// its text with its choices, if any, as buttons that call the command name again; otherwise its text followed by its
// plain line. A reply that cannot be sent is logged: the message counts as handled.
func reply(ctx context.Context, log *slog.Logger, ch channel.Channel, origin, address, name string, r command.Reply) {
	var err error
	choices, ok := ch.(channel.Choices)
	switch {
	case ok && len(r.Choices) > 0:
		buttons := make([]channel.Choice, 0, len(r.Choices))
		for _, c := range r.Choices {
			buttons = append(buttons, channel.Choice{ID: name + ":" + c.Argument, Label: c.Label})
		}
		err = choices.SendChoices(ctx, address, r.Text, buttons)
	case ok || r.Plain == "":
		err = send(ctx, ch, address, r.Text)
	default:
		err = send(ctx, ch, address, r.Text+"\n"+r.Plain)
	}
	if err != nil {
		log.Error("reply not sent", "request_id", origin, "error", err)
	}
}

// send sends text, which no journal records, to the address through ch one message at a time.
func send(ctx context.Context, ch channel.Channel, address, text string) error {
	for part := 0; ; part++ {
		if more, err := ch.Send(ctx, address, text, part); err != nil || !more {
			return err
		}
	}
}
