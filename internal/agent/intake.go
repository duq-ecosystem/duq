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
// appended to the journal addressed to where the card was pressed; a press on a choice is
// answered by choose; a stranger's press is ignored. A reply that cannot be sent is an error, so that the message is
// not confirmed.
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
		return in.choose(ctx, ch, m, p, byOwner)
	}
	switch {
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
	if err := send(ctx, ch, m.Address, text, 0, nil); err != nil {
		return fmt.Errorf("message %s: send %s: %w", origin(ch, m.ID), what, err)
	}
	return nil
}

// origin returns the origin of the inbound message id of the channel ch: <channel>:<message id>.
func origin(ch channel.Channel, id string) string {
	return ch.Name() + ":" + id
}
