package channel

import "context"

// ReplyInfo describes the message an Inbound message replies to, quotes, or forwards.
type ReplyInfo struct {
	MessageID     string
	Sender        string
	Text          string
	Quote         string
	ForwardedFrom string
}

// ReactionInfo describes a user's emoji reaction update on an existing message.
type ReactionInfo struct {
	MessageID string
	Emoji     string
}

// Poll describes a native poll posted to a chat.
type Poll struct {
	Question  string
	Options   []string
	Anonymous bool
	Multiple  bool
	ReplyTo   string
}

// Sticker describes one sticker in a platform sticker set.
type Sticker struct {
	FileID   string
	Emoji    string
	SetName  string
	Animated bool
	Video    bool
}

// SayChoicePrefix prefixes Choice.ID values whose press routes back into conversation as a user-spoken choice label.
const SayChoicePrefix = "say:"

// Reply describes a formatted text reply with optional target message, quote excerpt, and inline choice buttons.
type Reply struct {
	Text    string
	ReplyTo string
	Quote   string
	Choices []Choice
	Effect  string
}

// PhotoOptions carries optional delivery settings for outbound photos.
type PhotoOptions struct {
	Caption string
	Spoiler bool
	ReplyTo string
}

// DocumentOptions carries optional delivery settings for outbound documents.
type DocumentOptions struct {
	Caption string
	ReplyTo string
}

// MediaOptionSender is an optional extension for channels supporting spoiler and reply-targeted media uploads (2 methods).
type MediaOptionSender interface {
	SendPhotoOptions(ctx context.Context, address string, photo Attachment, opts PhotoOptions) error
	SendDocumentOptions(ctx context.Context, address string, doc Attachment, opts DocumentOptions) error
}

// RichActions is an optional extension for channels supporting reactions, edits, pins, polls, and chat actions (5 methods).
type RichActions interface {
	React(ctx context.Context, address, messageID, emoji string) error
	Edit(ctx context.Context, address, messageID, text string) error
	Pin(ctx context.Context, address, messageID string, unpin bool) error
	SendPoll(ctx context.Context, address string, poll Poll) (messageID string, err error)
	SendAction(ctx context.Context, address, action string) error
}

// StickerSender is an optional extension for channels supporting sticker sets, stickers, and animations (3 methods).
type StickerSender interface {
	StickerSet(ctx context.Context, name string) ([]Sticker, error)
	SendSticker(ctx context.Context, address, fileID, replyTo string) (messageID string, err error)
	SendAnimation(ctx context.Context, address string, anim Attachment, fileID, caption, replyTo string) (messageID string, err error)
}

// ReplySender is an optional extension for channels supporting targeted quoted and inline-button replies (1 method).
type ReplySender interface {
	SendReply(ctx context.Context, address string, reply Reply) (messageID string, err error)
}

// MessageDeleter is an optional extension for channels supporting message deletion (1 method).
type MessageDeleter interface {
	Delete(ctx context.Context, address, messageID string) error
}
