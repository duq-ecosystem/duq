package agent

import (
	"context"
	"log/slog"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
)

// command is the step of the turn t of a command of the core: it appends turn.started before running the command so a
// restart knows it was begun, runs the command with the words of the input, replying to the address it was called
// from, then appends any fault.noted and turn.finished. An error of the command, whatever it is, is logged and told to
// the owner and is no failure of the turn; the error command returns is the journal's. A command the core's stop cut
// short has ended ctx, in which the journal appends nothing: the next start runs the command again with Again true, so
// its failure, or that of its reply, is then no outcome and is not logged.
func (tr *turns) command(ctx context.Context, t *turn) error {
	again := t.started
	if err := tr.ledger.start(ctx, t); err != nil {
		return err
	}
	name := t.input.Command
	ch := tr.channels[t.input.Channel]
	var records []record
	replyTo := func(replyCtx context.Context, r command.Reply) {
		if err := reply(replyCtx, ch, t.input.Address, name, r); err != nil && ctx.Err() == nil {
			notSent(tr.log, t.origin, err)
			records = append(records, faultNoted.of(faultNotedData{
				Action: "the reply of the command /" + name + " to your owner",
				Error:  err.Error(),
			}))
		}
	}
	if err := tr.commands[name].Run(ctx, command.Call{ID: t.origin, Words: t.input.Words, Again: again, Reply: replyTo}); err != nil && ctx.Err() == nil {
		tr.log.Error("command failed", "request_id", t.origin, "command", name, "error", err)
		records = append(records, faultNoted.of(faultNotedData{
			Action: "the command /" + name,
			Error:  err.Error(),
		}))
		replyTo(ctx, command.Reply{Text: "/" + name + " failed: " + err.Error()})
	}
	records = append(records, turnFinished.of(finishedData{}))
	return tr.ledger.append(ctx, t.seq, records...)
}

// reply sends r, a reply of the command name, to the address in ch: in a channel with choices, its text with its
// choices, if any, as buttons that call the command again; otherwise its text followed by its plain line. The text of
// a command is not Markdown, and is shown as it is written.
func reply(ctx context.Context, ch channel.Channel, address, name string, r command.Reply) error {
	choices, ok := ch.(channel.Choices)
	switch {
	case ok && len(r.Choices) > 0:
		buttons := make([]channel.Choice, 0, len(r.Choices))
		for _, c := range r.Choices {
			buttons = append(buttons, channel.Choice{ID: name + ":" + c.Argument, Label: c.Label})
		}
		return choices.SendChoices(ctx, address, channel.Plain(r.Text), buttons)
	case ok || r.Plain == "":
		return send(ctx, ch, address, channel.Plain(r.Text))
	default:
		return send(ctx, ch, address, channel.Plain(r.Text+"\n"+r.Plain))
	}
}

// notSent logs err, with which a reply of the core to the message or press origin was not sent: the message counts as
// handled.
func notSent(log *slog.Logger, origin string, err error) {
	log.Error("reply not sent", "request_id", origin, "error", err)
}

// send sends text, which no journal records, to the address through ch one message at a time.
func send(ctx context.Context, ch channel.Channel, address, text string) error {
	for part := 0; ; part++ {
		if more, err := ch.Send(ctx, address, text, part); err != nil || !more {
			return err
		}
	}
}
