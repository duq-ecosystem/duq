package agent

import (
	"context"
	"log/slog"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/said"
	"github.com/duq-ecosystem/duq/internal/speech"
)

// stranger is the reply to a message of anybody but the owner.
const stranger = "This is a private assistant. It does not talk to strangers."

// onlyText is the reply to a message of the owner that has no text.
const onlyText = "Only text messages are supported."

// minAutoEnrollVoiceprintMs is the minimum speech duration (1.5s) required to auto-enroll the owner's voiceprint.
const minAutoEnrollVoiceprintMs uint32 = 1500

// intake takes what arrives from the channels: it keeps the inputs of the owner, the commands of the core among
// them, in the journal and answers a stranger. It runs nothing.
type intake struct {
	log      *slog.Logger
	identity identity.Identity
	speech   speech.Speech
	// commands are the commands of the core by name.
	commands map[string]command.Command
	place    place
	ledger   *ledger
}

// accept resolves the sender of the message of the channel. A message of the owner is appended to the journal with
// the owner as its user and the name of its command, a command of the core as an input of its own kind, but a
// message without text, which is answered by the fixed reply and not kept; anybody else is sent the stranger's
// reply, and nothing of the message is kept. A press on an approval card of the owner is appended to the journal
// addressed to where the card was pressed; a press of the owner on a choice, whose identifier is
// <command>:<argument>, is the command of the core with the argument as its one word; any other press is ignored.
func (in *intake) accept(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	if ch.Name() == "node" {
		return in.acceptNode(ctx, ch, m)
	}
	user, known, err := in.identity.Resolve(ctx, ch.Name(), m.Sender)
	if err != nil {
		return err
	}
	byOwner := known && user.Owner
	if err := in.noteOwnerLanguage(ctx, user, byOwner, m.Language); err != nil {
		return err
	}
	if m.Press != nil {
		return in.acceptPress(ctx, ch, m, user, byOwner)
	}
	if !byOwner {
		// A stranger must not be able to start a model call.
		if err := send(ctx, ch, m.Address, stranger); err != nil {
			notSent(in.log, origin(ch, m.ID), err)
		}
		return nil
	}
	return in.acceptOwner(ctx, ch, m, user)
}

func (in *intake) acceptNode(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	user := identity.User{ID: in.place.owner, Owner: true}
	if m.Voice != nil {
		if in.speech == nil {
			return nil
		}
		text, err := in.speech.Transcribe(ctx, m.Voice.Audio, m.Voice.MimeType)
		if err != nil {
			return err
		}
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return in.ledger.put(ctx, origin(ch, m.ID), inputData{
			Kind: kindMessage, Channel: "node", Address: m.Address, Node: m.Address, User: user.ID, Modality: "voice",
			Message: dialog.TextMessage(dialog.User, text),
		})
	}
	if m.Text == "" && len(m.Attachments) == 0 {
		return nil
	}
	text, err := in.redacted(ctx, m.Text)
	if err != nil {
		return err
	}
	mod := m.Modality
	if mod == "" {
		mod = "voice"
	}
	k := kindMessage
	if m.Delegated {
		k = kindTask
	}
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind: k, Channel: "node", Address: m.Address, Node: m.Address, User: user.ID, Modality: mod,
		Message: inboundMessage(text, m.Attachments),
	})
}

func (in *intake) acceptOwner(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User) error {
	switch {
	case m.Voice != nil:
		return in.acceptVoice(ctx, ch, m, user)
	case m.Reaction != nil:
		return in.ledger.put(ctx, origin(ch, m.ID), inputData{
			Kind:      kindMessage,
			Channel:   ch.Name(),
			Address:   m.Address,
			User:      user.ID,
			Modality:  "text",
			MessageID: m.MessageID,
			Reaction:  toReactionData(m.Reaction),
			Message:   dialog.TextMessage(dialog.User, ""),
		})
	case m.AttachmentError != "":
		return in.tellReply(ctx, ch, m, m.AttachmentError)
	case m.Text == "" && len(m.Attachments) == 0 && m.MediaMeta == "":
		return in.tellOnlyText(ctx, ch, m)
	}
	if c, ok := in.commands[m.Command]; m.Command != "" && ok {
		return in.command(ctx, ch, m, user, c, m.Words)
	}
	text, err := in.redacted(ctx, m.Text)
	if err != nil {
		return err
	}
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind:      kindMessage,
		Channel:   ch.Name(),
		Address:   m.Address,
		User:      user.ID,
		Modality:  "text",
		Command:   m.Command,
		MessageID: m.MessageID,
		Reply:     toReplyData(m.Reply),
		MediaMeta: m.MediaMeta,
		Message:   inboundMessage(text, m.Attachments),
	})
}

func inboundMessage(text string, attachments []channel.Attachment) dialog.Message {
	if len(attachments) == 0 {
		return dialog.TextMessage(dialog.User, text)
	}
	parts := make([]dialog.Part, 0, len(attachments)+1)
	if text != "" {
		parts = append(parts, dialog.Part{Type: dialog.Text, Content: text})
	}
	for _, a := range attachments {
		parts = append(parts, dialog.Part{
			Type:     dialog.Blob,
			Name:     a.Name,
			MimeType: a.MimeType,
			Data:     a.Data,
		})
	}
	return dialog.Message{Role: dialog.User, Parts: parts}
}

// redacted returns the text of a message that calls no command without the secrets of the commands, which keep them.
func (in *intake) redacted(ctx context.Context, text string) (string, error) {
	for _, c := range in.commands {
		if r, ok := c.(command.Redactor); ok {
			var err error
			if text, err = r.Redact(ctx, text); err != nil {
				return "", err
			}
		}
	}
	return text, nil
}

func (in *intake) acceptVoice(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User) error {
	if in.speech == nil {
		return in.tellOnlyText(ctx, ch, m)
	}
	text, err := in.speech.Transcribe(ctx, m.Voice.Audio, m.Voice.MimeType)
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return in.tellOnlyText(ctx, ch, m)
	}
	in.maybeAutoEnrollVoiceprint(ctx, m.Voice.Audio, m.Voice.MimeType, user)
	return in.ledger.put(ctx, origin(ch, m.ID), inputData{
		Kind: kindMessage, Channel: ch.Name(), Address: m.Address, User: user.ID, Modality: "voice",
		MessageID: m.MessageID, Reply: toReplyData(m.Reply),
		Message: dialog.TextMessage(dialog.User, text),
	})
}

func (in *intake) maybeAutoEnrollVoiceprint(ctx context.Context, audio []byte, mimeType string, user identity.User) {
	if len(user.Voiceprint) > 0 || in.speech == nil {
		return
	}
	emb, durMs, err := in.speech.ExtractVoiceprint(ctx, audio, mimeType, "")
	if err != nil {
		in.log.Warn("auto-enroll owner voiceprint extract failed", "error", err)
		return
	}
	if len(emb) == 0 || durMs < minAutoEnrollVoiceprintMs {
		return
	}
	if err := in.identity.SetVoiceprint(ctx, user.ID, speech.EncodeVoiceprint(emb)); err != nil {
		in.log.Warn("auto-enroll owner voiceprint save failed", "error", err)
		return
	}
	if _, err := in.speech.SetOwnerVoiceprint(ctx, emb, 0); err != nil {
		in.log.Warn("auto-enroll owner voiceprint sync failed", "error", err)
	}
}

func (in *intake) acceptPress(ctx context.Context, ch channel.Channel, m channel.Inbound, user identity.User, byOwner bool) error {
	if !byOwner {
		return nil
	}
	switch p := m.Press.(type) {
	case channel.ApprovalPress:
		return in.ledger.put(ctx, origin(ch, m.ID), inputData{
			Kind: kindApproval, Channel: ch.Name(), Address: m.Address, User: user.ID,
			ApprovalID: p.ID, Approved: p.Approved,
		})
	case channel.ChoicePress:
		name, argument, found := strings.Cut(p.ID, ":")
		if c, ok := in.commands[name]; found && ok {
			return in.command(ctx, ch, m, user, c, []string{argument})
		}
		if label, ok := strings.CutPrefix(p.ID, "say:"); ok && strings.TrimSpace(label) != "" {
			return in.ledger.put(ctx, origin(ch, m.ID), inputData{
				Kind:      kindMessage,
				Channel:   ch.Name(),
				Address:   m.Address,
				User:      user.ID,
				Modality:  "text",
				MessageID: m.MessageID,
				Message:   dialog.TextMessage(dialog.User, "[button press: "+strings.TrimSpace(label)+"]"),
			})
		}
	}
	return nil
}

// tellOnlyText sends the fixed onlyText reply to the owner and, if that fails, notes it in the journal so the model
// decides what to do next.
func (in *intake) tellOnlyText(ctx context.Context, ch channel.Channel, m channel.Inbound) error {
	return in.tellReply(ctx, ch, m, onlyText)
}

func (in *intake) tellReply(ctx context.Context, ch channel.Channel, m channel.Inbound, reply string) error {
	err := send(ctx, ch, m.Address, reply)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return err
	}
	notSent(in.log, origin(ch, m.ID), err)
	text := said.Text{
		said.Ours(`The reply "` + reply + `" to a message of your owner was not sent: `),
		said.Theirs(err.Error()),
	}.Framed()
	return in.ledger.put(ctx, failureOrigin+origin(ch, m.ID), in.place.input(kindNotice, text))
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

func (in *intake) noteOwnerLanguage(ctx context.Context, user identity.User, byOwner bool, raw string) error {
	if !byOwner {
		return nil
	}
	lang := strings.TrimSpace(raw)
	if lang == "" || lang == user.Language {
		return nil
	}
	if err := in.identity.SetLanguage(ctx, user.ID, lang); err != nil {
		return err
	}
	in.ledger.setOwnerLanguage(lang)
	return nil
}
