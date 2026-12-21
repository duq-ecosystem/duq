package agent

import (
	"context"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/identity"
)

// stranger is the reply to a message of anybody but the owner.
const stranger = "This is a private assistant. It does not talk to strangers."

// onlyText is the reply to a message of the owner that has no text.
const onlyText = "Only text messages are supported."

// intake takes what arrives from the channels: it keeps the inputs of the owner in the journal, answers a stranger,
// and runs the commands of the core.
type intake struct {
	identity identity.Identity
	// commands are the commands of the core by name.
	commands map[string]command.Command
	place    place
	ledger   *ledger
}

// receive hands every message of the channel to accept.
func (in *intake) receive(ctx context.Context, ch channel.Channel) error {
	return ch.Receive(ctx, func(ctx context.Context, m channel.Inbound) error { return in.accept(ctx, ch, m) })
}

// accept resolves the sender of the message of the channel. A message of the owner is appended to the journal with
// the owner as its user and the name of its command, but a command of the core, which runs past the journal with the
// words of the message, and a message without text, which is answered by the fixed reply and not kept; anybody else
// is sent the stranger's reply, and nothing of the message is kept. A press on an approval card of the owner is
// appended to the journal addressed to the owner in the default channel, where the cards are; a press on a choice is
// answered by choose; a stranger's press is ignored. A reply that cannot be sent is an error, so that the message is
// not confirmed.
func (in *intake) accept(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	user, known, err := in.identity.Resolve(ctx, ch.Name(), m.Sender)
	if err != nil {
		return err
	}
	byOwner := known && user.Owner
	switch {
	case m.Approval != nil && byOwner:
		return in.ledger.put(ctx, origin(ch, m.ID), inputData{
			Kind: kindApproval, Channel: in.place.channel, Address: in.place.address, User: user.ID,
			ApprovalID: m.Approval.ID, Approved: m.Approval.Approved,
		})
	case m.Approval != nil:
		return nil
	case m.Choice != nil:
		return in.choose(ctx, ch, m, byOwner)
	case !byOwner:
		return answer(ctx, ch, m, stranger, "the stranger's reply")
	case m.Text == "":
		return answer(ctx, ch, m, onlyText, "the fixed reply")
	}
	if c, ok := in.commands[m.Command]; ok {
		return in.runCommand(ctx, ch, m, c, m.Words)
	}
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind: kindMessage, Channel: ch.Name(), Address: m.Address, User: user.ID, Command: m.Command,
		Message: dialog.TextMessage(dialog.User, m.Text),
	})
}

// answer sends text, named what, to the address of the message m of the channel ch.
func answer(ctx context.Context, ch channel.Channel, m channel.Inbound, text, what string) error {
	if err := ch.Send(ctx, m.Address, text); err != nil {
		return fmt.Errorf("message %s:%s: send %s: %w", ch.Name(), m.ID, what, err)
	}
	return nil
}

// origin returns the origin of the inbound message id of the channel ch: <channel>:<message id>.
func origin(ch channel.Channel, id string) string {
	return ch.Name() + ":" + id
}
