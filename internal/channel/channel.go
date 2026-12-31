// Package channel is the port of the places people talk to Duq in. Each platform is an adapter in a package below
// this one. A channel does not know who the owner is.
package channel

import (
	"context"
	"errors"
)

// Inbound is one message to Duq.
type Inbound struct {
	// ID is the platform's own identifier of the message or of the press, unique within the channel for good, never a
	// number of its delivery, which a platform may give again.
	ID string
	// Sender is the platform's identifier of the person who sent it.
	Sender string
	// Address is where an answer to it goes.
	Address string
	// ParentAddress is the address of the parent chat when Address identifies a sub-room or topic within it; empty for top-level chats.
	ParentAddress string
	// Text is the text of the message; empty for a message without text.
	Text string
	// Command is the name of the command of the messenger the message begins with, as its platform marks it, without
	// the slash and without the bot's username; empty for a message that begins with none.
	Command string
	// Words are the words of the text after the command's name; none for a message that begins with no command.
	Words []string
	// Press is the button press the message is, an ApprovalPress or a ChoicePress; nil for a message of text.
	Press Press
	// Voice is the inbound voice attachment, if the message carried one.
	Voice *VoiceAttachment
	// Attachments are inbound photos or files carried by the message.
	Attachments []Attachment
	// AttachmentError describes why an inbound attachment could not be accepted (e.g. size limit exceeded).
	AttachmentError string
	// Language is the platform's IETF language tag of the sender, when the platform provides one.
	Language string
	// Modality is the optional input modality ("text" or "voice") when the channel carries both.
	Modality string
	// Delegated marks an internal background lookup queued on behalf of a live voice turn rather than a direct user message.
	Delegated bool
	// MessageID is the platform's message identifier within Address (e.g. Telegram message_id) for replies, reactions, edits, and pins.
	MessageID string
	// Reply carries replied-to, quoted, or forwarded message provenance when present.
	Reply *ReplyInfo
	// Reaction carries an emoji reaction update on an existing message; nil for normal messages.
	Reaction *ReactionInfo
	// MediaMeta carries a concise descriptor of inbound rich media (sticker emoji/set_name/file_id or animation file_id).
	MediaMeta string
	// ChatKind identifies the conversation kind ("private" or "group"); empty defaults to "private".
	ChatKind string
	// ChatTitle is the human-readable group or topic title when provided by the platform.
	ChatTitle string
	// ChatContext carries optional platform-provided room description or pinned context for group chats.
	ChatContext string
	// SenderName is the human-readable display name or @username of Sender when provided by the platform.
	SenderName string
	// Addressed reports whether the message directly addresses Duq (always true in private chats; in groups true on @bot mention, /command for the bot, or direct reply to a message authored by the bot).
	Addressed bool
	// BotAdmin reports whether Duq currently holds administrator privileges in a group chat.
	BotAdmin bool
	// Membership carries a bot chat-membership transition (e.g. Telegram my_chat_member); nil for normal messages.
	Membership *MembershipChange
	// Location carries an inbound geographic fix or venue pin when the message shared one.
	Location *LocationInfo
}

// LocationInfo holds a geographic fix or venue pin received from a channel.
type LocationInfo struct {
	Latitude       float64
	Longitude      float64
	AccuracyMeters float64
	Live           bool
	LiveEdit       bool
	Title          string
	Address        string
}

// Attachment is an inbound or outbound photo or file.
type Attachment struct {
	Name     string
	MimeType string
	Data     []byte
}

// MediaSender is a channel that can deliver photos and files.
type MediaSender interface {
	// SendPhoto sends an image to address with an optional caption.
	SendPhoto(ctx context.Context, address string, photo Attachment, caption string) error
	// SendDocument sends a file to address with an optional caption.
	SendDocument(ctx context.Context, address string, doc Attachment, caption string) error
}

// VoiceAttachment holds an inbound voice message's audio bytes and MIME type.
type VoiceAttachment struct {
	Audio    []byte
	MimeType string
}

// VoiceSender is a channel that can deliver synthesized voice replies.
type VoiceSender interface {
	// SendVoice sends OGG/Opus audio bytes to address.
	SendVoice(ctx context.Context, address string, oggBytes []byte) error
}

// Press is a button press: an ApprovalPress or a ChoicePress, the only types that implement it.
type Press interface{ press() }

func (ApprovalPress) press() {}

func (ChoicePress) press() {}

// Channel is one platform people talk to Duq on.
type Channel interface {
	// Name is the channel's name in origins, inputs and accounts.
	Name() string
	// Receive hands every inbound message to accept until ctx ends, and then returns the error of ctx. A message is
	// confirmed to the platform only after accept returned nil; an error of accept ends Receive with that error.
	Receive(ctx context.Context, accept func(context.Context, Inbound) error) error
	// Send posts to the address the message numbered part, from zero, of the messages the platform shows text as, and
	// reports whether text has a message after it. text is Markdown (CommonMark with GitHub's tables, strikethrough,
	// task lists and bare links); the adapter shows its formatting as the platform can, never as the characters of its
	// marks. Its error names one of two outcomes. An error that is ErrRefused is a message refused for good: the
	// platform answered that it will not take it, the address is none of its addresses, or part is not a message of
	// text, which names the part and the count; nothing was posted, and the same send would be refused again. Any
	// other error is a message that did not arrive: the platform did not answer, cannot take it now, or ctx ended; the
	// same send may arrive later, and the message may have been posted.
	Send(ctx context.Context, address, text string, part int) (more bool, err error)
}

// ErrRefused is the error of a message its platform refused for good.
var ErrRefused = errors.New("the platform refused the message")

// Recovery tells when a platform that did not answer answers again.
type Recovery interface {
	// Recovered returns a channel that receives once each time the platform answered after a call of Receive to it had
	// failed. It holds at most one signal.
	Recovered() <-chan struct{}
}

// Draft is an answer while it is written: whether earlier turns are compacted, the model's thinking so far, and its
// text so far.
type Draft struct {
	// Text is Markdown as Send takes it; empty while the model has written no words of the answer.
	Text string
	// Thinking is the model's reasoning so far, or its summarising progress while Compacting is true; shown above Text.
	Thinking string
	// Compacting reports that Duq is compacting earlier conversation history before answering the turn.
	Compacting bool
}

// Drafts shows answers at an address while they are written.
type Drafts interface {
	// Draft shows d as the draft id at the address, in place of the last draft of that id; a message sent to the
	// address ends it. A draft is a convenience and has no outcome: one the platform does not show, whatever the
	// reason, is the adapter's to log, and the answer is sent all the same.
	Draft(ctx context.Context, address string, id int64, d Draft)
}

// ApprovalCard is a confirmation prompt for a tool call awaiting the owner's decision.
type ApprovalCard struct {
	// ID is the approval's identifier. It holds no ':'; an adapter may rely on it.
	ID          string
	Tool        string
	Description string
	Arguments   string
	// Text is what Duq says with the card, Markdown as Send takes it; empty when the card comes without words.
	Text string
}

// ApprovalPress is the owner's button press on an approval card.
type ApprovalPress struct {
	ID       string
	Approved bool
}

// Approvals shows confirmation cards with decision buttons and clears them once decided.
type Approvals interface {
	// SendApproval delivers card to address as one message and returns the platform's identifier of it. A card has no
	// parts: of arguments or a text longer than one message of its platform the adapter shows what the message
	// holds and says how much it left out.
	SendApproval(ctx context.Context, address string, card ApprovalCard) (messageID string, err error)
	// ResolveApproval removes the decision buttons from messageID at address.
	ResolveApproval(ctx context.Context, address, messageID string) error
}

// Choice is one button under a message.
type Choice struct{ ID, Label string }

// ChoicePress is a press on a choice button.
type ChoicePress struct{ ID string }

// Choices sends messages with choice buttons.
type Choices interface {
	// SendChoices delivers text to the address with one button per choice.
	SendChoices(ctx context.Context, address, text string, choices []Choice) error
}

// Command is one command people can send Duq: its name, without the slash, and what it does, in a line.
type Command struct{ Name, Description string }

// Menu shows people the commands they can send Duq.
type Menu interface {
	// SetMenu makes commands, in their order, all the commands the platform offers people: whatever it offered
	// before is replaced, and no command leaves it offering none.
	SetMenu(ctx context.Context, commands []Command) error
}

// Clients opens and offers the client on platforms that support Mini Apps.
type Clients interface {
	// SendClient delivers text to address with one button labelled label that opens url in the client.
	SendClient(ctx context.Context, address, text, label, url string) error
	// SetClient sets the chat's menu button at address to open url in the client under label.
	SetClient(ctx context.Context, address, label, url string) error
}

// Peer is the person who sent a message.
type Peer struct {
	// ExternalID is the platform's identifier of the person.
	ExternalID string
	// Address is where an answer to the person goes.
	Address string
	// Name is the name the person shows on the platform.
	Name string
	// Language is the platform's IETF language tag of the person, when provided.
	Language string
}

// Pairing finds the person who holds a pairing code.
type Pairing interface {
	// Link returns the address a person opens to send the code to Duq.
	Link(ctx context.Context, code string) (string, error)
	// Paired waits for the first private message that carries the code and returns its sender. Every other message
	// that arrives meanwhile is confirmed to the platform and ignored.
	Paired(ctx context.Context, code string) (Peer, error)
}
