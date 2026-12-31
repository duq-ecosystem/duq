package channeltest

import (
	"context"
	"fmt"
	"slices"

	"github.com/duq-ecosystem/duq/internal/channel"
)

var (
	_ channel.MediaOptionSender = (*Channel)(nil)
	_ channel.RichActions       = (*Channel)(nil)
	_ channel.StickerSender     = (*Channel)(nil)
	_ channel.ReplySender       = (*Channel)(nil)
	_ channel.MessageDeleter    = (*Channel)(nil)
)

// RecordedReaction captures one React call.
type RecordedReaction struct {
	Address   string
	MessageID string
	Emoji     string
}

// RecordedEdit captures one Edit call.
type RecordedEdit struct {
	Address   string
	MessageID string
	Text      string
}

// RecordedPin captures one Pin call.
type RecordedPin struct {
	Address   string
	MessageID string
	Unpin     bool
}

// RecordedDelete captures one Delete call.
type RecordedDelete struct {
	Address   string
	MessageID string
}

// RecordedPoll captures one SendPoll call.
type RecordedPoll struct {
	Address   string
	Poll      channel.Poll
	MessageID string
}

// RecordedAction captures one SendAction call.
type RecordedAction struct {
	Address string
	Action  string
}

// RecordedSticker captures one SendSticker call.
type RecordedSticker struct {
	Address   string
	FileID    string
	ReplyTo   string
	MessageID string
}

// RecordedAnimation captures one SendAnimation call.
type RecordedAnimation struct {
	Address   string
	Anim      channel.Attachment
	FileID    string
	Caption   string
	ReplyTo   string
	MessageID string
}

// RecordedReply captures one SendReply call.
type RecordedReply struct {
	Address   string
	Reply     channel.Reply
	MessageID string
}

// RecordedPhotoOption captures one SendPhotoOptions call.
type RecordedPhotoOption struct {
	Address string
	Photo   channel.Attachment
	Opts    channel.PhotoOptions
}

// RecordedDocumentOption captures one SendDocumentOptions call.
type RecordedDocumentOption struct {
	Address string
	Doc     channel.Attachment
	Opts    channel.DocumentOptions
}

type richState struct {
	stickerSets map[string][]channel.Sticker
	reactions   []RecordedReaction
	edits       []RecordedEdit
	pins        []RecordedPin
	deletes     []RecordedDelete
	polls       []RecordedPoll
	actions     []RecordedAction
	stickers    []RecordedSticker
	animations  []RecordedAnimation
	replies     []RecordedReply
	photoOpts   []RecordedPhotoOption
	docOpts     []RecordedDocumentOption
}

// Rich returns the channel with approval cards and all optional rich-reply interfaces.
func (c *Channel) Rich() channel.Channel {
	return struct {
		channel.Channel
		channel.Approvals
		channel.MediaSender
		channel.MediaOptionSender
		channel.RichActions
		channel.StickerSender
		channel.ReplySender
		channel.MessageDeleter
		channel.GroupLeaver
	}{c, c, c, c, c, c, c, c, c}
}

func (c *Channel) nextID(prefix string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cards++
	return fmt.Sprintf("%s%d", prefix, c.cards)
}

func refuseEmpty(field, val string) error {
	if val == "" {
		return fmt.Errorf("%w: %s is required", channel.ErrRefused, field)
	}
	return nil
}

// SetStickerSet configures the stickers returned by StickerSet(name).
func (c *Channel) SetStickerSet(name string, stickers []channel.Sticker) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rich.stickerSets == nil {
		c.rich.stickerSets = map[string][]channel.Sticker{}
	}
	c.rich.stickerSets[name] = slices.Clone(stickers)
}

// SendPhotoOptions records the call and enforces address refusal rules.
func (c *Channel) SendPhotoOptions(_ context.Context, address string, photo channel.Attachment, opts channel.PhotoOptions) error {
	if err := refuseEmpty("address", address); err != nil {
		return err
	}
	if err := c.post(message{}, "photo %s: %s (%s, %d bytes) | %s", address, photo.Name, photo.MimeType, len(photo.Data), opts.Caption); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.photoOpts = append(c.rich.photoOpts, RecordedPhotoOption{Address: address, Photo: photo, Opts: opts})
	return nil
}

// SendDocumentOptions records the call and enforces address refusal rules.
func (c *Channel) SendDocumentOptions(_ context.Context, address string, doc channel.Attachment, opts channel.DocumentOptions) error {
	if err := refuseEmpty("address", address); err != nil {
		return err
	}
	if err := c.post(message{}, "document %s: %s (%s, %d bytes) | %s", address, doc.Name, doc.MimeType, len(doc.Data), opts.Caption); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.docOpts = append(c.rich.docOpts, RecordedDocumentOption{Address: address, Doc: doc, Opts: opts})
	return nil
}

// React records "react <address> <messageID>: <emoji>".
func (c *Channel) React(_ context.Context, address, messageID, emoji string) error {
	if err := refuseEmpty("address", address); err != nil {
		return err
	}
	if err := refuseEmpty("message_id", messageID); err != nil {
		return err
	}
	if err := c.call("react %s %s: %s", address, messageID, emoji); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.reactions = append(c.rich.reactions, RecordedReaction{Address: address, MessageID: messageID, Emoji: emoji})
	return nil
}

// Edit records "edit <address> <messageID>: <text>".
func (c *Channel) Edit(_ context.Context, address, messageID, text string) error {
	if err := refuseEmpty("address", address); err != nil {
		return err
	}
	if err := refuseEmpty("message_id", messageID); err != nil {
		return err
	}
	if err := c.call("edit %s %s: %s", address, messageID, text); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.edits = append(c.rich.edits, RecordedEdit{Address: address, MessageID: messageID, Text: text})
	return nil
}

// Pin records "pin <address> <messageID> unpin=<unpin>".
func (c *Channel) Pin(_ context.Context, address, messageID string, unpin bool) error {
	if err := refuseEmpty("address", address); err != nil {
		return err
	}
	if err := refuseEmpty("message_id", messageID); err != nil {
		return err
	}
	if err := c.call("pin %s %s unpin=%t", address, messageID, unpin); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.pins = append(c.rich.pins, RecordedPin{Address: address, MessageID: messageID, Unpin: unpin})
	return nil
}

// Delete records "delete <address> <messageID>".
func (c *Channel) Delete(_ context.Context, address, messageID string) error {
	if err := refuseEmpty("address", address); err != nil {
		return err
	}
	if err := refuseEmpty("message_id", messageID); err != nil {
		return err
	}
	if err := c.call("delete %s %s", address, messageID); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.deletes = append(c.rich.deletes, RecordedDelete{Address: address, MessageID: messageID})
	return nil
}

// SendPoll records "poll <address>: <question>" and returns a generated message ID.
func (c *Channel) SendPoll(_ context.Context, address string, poll channel.Poll) (string, error) {
	if err := refuseEmpty("address", address); err != nil {
		return "", err
	}
	if err := refuseEmpty("question", poll.Question); err != nil {
		return "", err
	}
	if len(poll.Options) == 0 {
		return "", fmt.Errorf("%w: poll options are required", channel.ErrRefused)
	}
	id := c.nextID("poll")
	if err := c.post(message{id: id}, "poll %s: %s", address, poll.Question); err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.polls = append(c.rich.polls, RecordedPoll{Address: address, Poll: poll, MessageID: id})
	return id, nil
}

// SendAction records "action <address>: <action>".
func (c *Channel) SendAction(_ context.Context, address, action string) error {
	if err := refuseEmpty("address", address); err != nil {
		return err
	}
	if err := refuseEmpty("action", action); err != nil {
		return err
	}
	if err := c.call("action %s: %s", address, action); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.actions = append(c.rich.actions, RecordedAction{Address: address, Action: action})
	return nil
}

// StickerSet records "stickerset <name>" and returns configured stickers for name.
func (c *Channel) StickerSet(_ context.Context, name string) ([]channel.Sticker, error) {
	if err := refuseEmpty("name", name); err != nil {
		return nil, err
	}
	if err := c.call("stickerset %s", name); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.stickerSets[name]), nil
}

// SendSticker records "sticker <address>: <fileID>" and returns a generated message ID.
func (c *Channel) SendSticker(_ context.Context, address, fileID, replyTo string) (string, error) {
	if err := refuseEmpty("address", address); err != nil {
		return "", err
	}
	if err := refuseEmpty("file_id", fileID); err != nil {
		return "", err
	}
	id := c.nextID("stk")
	if err := c.post(message{id: id}, "sticker %s: %s", address, fileID); err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.stickers = append(c.rich.stickers, RecordedSticker{Address: address, FileID: fileID, ReplyTo: replyTo, MessageID: id})
	return id, nil
}

// SendAnimation records "animation <address>: <fileID>" and returns a generated message ID.
func (c *Channel) SendAnimation(_ context.Context, address string, anim channel.Attachment, fileID, caption, replyTo string) (string, error) {
	if err := refuseEmpty("address", address); err != nil {
		return "", err
	}
	if fileID == "" && len(anim.Data) == 0 {
		return "", fmt.Errorf("%w: animation file_id or data is required", channel.ErrRefused)
	}
	id := c.nextID("anim")
	if err := c.post(message{id: id}, "animation %s: %s", address, fileID); err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.animations = append(c.rich.animations, RecordedAnimation{
		Address: address, Anim: anim, FileID: fileID, Caption: caption, ReplyTo: replyTo, MessageID: id,
	})
	return id, nil
}

// SendReply records "reply <address>: <text>" and returns a generated message ID.
func (c *Channel) SendReply(_ context.Context, address string, reply channel.Reply) (string, error) {
	if err := refuseEmpty("address", address); err != nil {
		return "", err
	}
	labels := make([]string, 0, len(reply.Choices))
	for _, ch := range reply.Choices {
		labels = append(labels, ch.Label)
	}
	id := c.nextID("r")
	if err := c.post(message{id: id, buttons: labels}, "reply %s: %s", address, reply.Text); err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rich.replies = append(c.rich.replies, RecordedReply{Address: address, Reply: reply, MessageID: id})
	return id, nil
}

// RecordedReactions returns all recorded React calls.
func (c *Channel) RecordedReactions() []RecordedReaction {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.reactions)
}

// RecordedEdits returns all recorded Edit calls.
func (c *Channel) RecordedEdits() []RecordedEdit {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.edits)
}

// RecordedPins returns all recorded Pin calls.
func (c *Channel) RecordedPins() []RecordedPin {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.pins)
}

// RecordedDeletes returns all recorded Delete calls.
func (c *Channel) RecordedDeletes() []RecordedDelete {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.deletes)
}

// RecordedPolls returns all recorded SendPoll calls.
func (c *Channel) RecordedPolls() []RecordedPoll {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.polls)
}

// RecordedActions returns all recorded SendAction calls.
func (c *Channel) RecordedActions() []RecordedAction {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.actions)
}

// RecordedStickers returns all recorded SendSticker calls.
func (c *Channel) RecordedStickers() []RecordedSticker {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.stickers)
}

// RecordedAnimations returns all recorded SendAnimation calls.
func (c *Channel) RecordedAnimations() []RecordedAnimation {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.animations)
}

// RecordedReplies returns all recorded SendReply calls.
func (c *Channel) RecordedReplies() []RecordedReply {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.replies)
}

// RecordedPhotoOptions returns all recorded SendPhotoOptions calls.
func (c *Channel) RecordedPhotoOptions() []RecordedPhotoOption {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.photoOpts)
}

// RecordedDocumentOptions returns all recorded SendDocumentOptions calls.
func (c *Channel) RecordedDocumentOptions() []RecordedDocumentOption {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.rich.docOpts)
}
