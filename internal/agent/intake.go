package agent

import (
	"context"
	"log/slog"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/identity"
)

// stranger is the reply to a message of anybody but the owner.
const stranger = "This is a private assistant. It does not talk to strangers."

// onlyText is the reply to a message of the owner that has no text.
const onlyText = "Only text messages are supported."

// intake takes what arrives from the channels: it keeps the inputs of the owner, the commands of the core among
// them, in the journal and answers a stranger. It runs nothing.
type intake struct {
	log      *slog.Logger
	identity identity.Identity
	// commands are the commands of the core by name.
	commands map[string]command.Command
	ledger   *ledger
}

// accept resolves the sender of the message of the channel. A message of the owner is appended to the journal with
// the owner as its user and the name of its command, a command of the core as an input of its own kind, but a
// message without text, which is answered by the fixed reply and not kept; anybody else is sent the stranger's
// reply, and nothing of the message is kept. A press on an approval card of the owner is appended to the journal
// addressed to where the card was pressed; a press of the owner on a choice, whose identifier is
// <command>:<argument>, is the command of the core with the argument as its one word; any other press is ignored.
func (in *intake) accept(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	user, known, err := in.identity.Resolve(ctx, ch.Name(), m.Sender)
	if err != nil {
		return err
	}
	byOwner := known && user.Owner
	switch p := m.Press.(type) {
	case channel.ApprovalPress:
		if !byOwner {
			return nil
		}
		return in.ledger.put(ctx, origin(ch, m.ID), inputData{
			Kind: kindApproval, Channel: ch.Name(), Address: m.Address, User: user.ID,
			ApprovalID: p.ID, Approved: p.Approved,
		})
	case channel.ChoicePress:
		name, argument, found := strings.Cut(p.ID, ":")
		if c, ok := in.commands[name]; byOwner && found && ok {
			return in.command(ctx, ch, m, user, c, []string{argument})
		}
		return nil
	}
	switch {
	case !byOwner:
		in.tell(ctx, ch, m, stranger)
		return nil
	case m.Text == "":
		in.tell(ctx, ch, m, onlyText)
		return nil
	}
	if c, ok := in.commands[m.Command]; ok {
		return in.command(ctx, ch, m, user, c, m.Words)
	}
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind: kindMessage, Channel: ch.Name(), Address: m.Address, User: user.ID, Command: m.Command,
		Message: dialog.TextMessage(dialog.User, m.Text),
	})
}

// tell sends text, the whole answer to the message m, to its address in ch. A text that cannot be sent is logged,
// whatever the cause: no core sends it again.
func (in *intake) tell(ctx context.Context, ch channel.Channel, m channel.Inbound, text string) {
	if err := send(ctx, ch, m.Address, text); err != nil {
		notSent(in.log, origin(ch, m.ID), err)
	}
}

// command appends to the journal the call of the command c of the core with the words, made by the message or press
// m of the owner user in ch. A command that keeps a secret is given the words first, and the journal the words it
// returned: no secret of a call reaches the journal.
func (in *intake) command(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User, c command.Command, words []string) error {
	if keeper, ok := c.(command.Keeper); ok {
		var err error
		if words, err = keeper.Keep(ctx, words); err != nil {
			return err
		}
	}
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind: kindCommand, Channel: ch.Name(), Address: m.Address, User: user.ID, Command: c.Name(), Words: words,
	})
}

// origin returns the origin of the inbound message id of the channel ch: <channel>:<message id>.
func origin(ch channel.Channel, id string) string {
	return ch.Name() + ":" + id
}
