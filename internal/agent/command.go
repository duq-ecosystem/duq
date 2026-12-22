package agent

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
)

// commands runs the commands of the core, each when the runner reaches its turn in the journal's order.
type commands struct {
	log *slog.Logger
	// commands are the commands of the core by name.
	commands map[string]command.Command
	channels map[string]channel.Channel
	ledger   *ledger
}

// run is the step of the turn t of a command of the core: it starts the turn, runs the command with the words of
// the input, replying to the address it was called from, and finishes the turn. A turn that was started already was
// started by a core that ended, and its command is told that it is run again. An error of the command, whatever it
// is, is logged and told to the owner and is no failure of the turn; the error run returns is the journal's, or
// names a channel the core does not run or a command it does not have. A command the core's stop cut short has ended
// ctx, in which the journal appends no end: the next start runs the turn again.
func (cs *commands) run(ctx context.Context, t *turn) error {
	name := t.input.Command
	ch, ok := cs.channels[t.input.Channel]
	if !ok {
		return fmt.Errorf("turn %s names the channel %q, which the core does not run", t.origin, t.input.Channel)
	}
	c, ok := cs.commands[name]
	if !ok {
		return fmt.Errorf("turn %s names the command %q, which the core does not have", t.origin, name)
	}
	again := t.started
	if err := cs.ledger.start(ctx, t); err != nil {
		return err
	}
	replyTo := func(ctx context.Context, r command.Reply) { reply(ctx, cs.log, ch, t.origin, t.input.Address, name, r) }
	if err := c.Run(ctx, command.Call{ID: t.origin, Words: t.input.Words, Again: again, Reply: replyTo}); err != nil {
		cs.log.Error("command failed", "request_id", t.origin, "command", name, "error", err)
		replyTo(ctx, command.Reply{Text: "/" + name + " failed: " + err.Error()})
	}
	return cs.ledger.append(ctx, t.seq, turnFinished.of(finishedData{}))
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
