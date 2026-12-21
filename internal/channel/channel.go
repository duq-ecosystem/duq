// Package channel is the port of the places people talk to Duq in. Each platform is an adapter in a package below
// this one. A channel does not know who the owner is.
package channel

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
)

// Inbound is one message to Duq.
type Inbound struct {
	// ID is the platform's identifier of the message, unique within the channel.
	ID string
	// Sender is the platform's identifier of the person who sent it.
	Sender string
	// Address is where an answer to it goes.
	Address string
	// Text is the text of the message; empty for a message without text.
	Text string
	// Command is the name of the command of the messenger the message begins with, as its platform marks it, without
	// the slash and without the bot's username; empty for a message that begins with none.
	Command string
	// Words are the words of the text after the command's name; none for a message that begins with no command.
	Words []string
	// Approval is the button press on an approval card; nil for a text message.
	Approval *ApprovalPress
	// Choice is the button press on a choice; nil for anything else.
	Choice *ChoicePress
}

// Channel is one platform people talk to Duq on.
type Channel interface {
	// Name is the channel's name in origins, inputs and accounts.
	Name() string
	// Receive hands every inbound message to accept until ctx ends. A message is confirmed to the platform only
	// after accept returned nil; an error of accept ends Receive with that error.
	Receive(ctx context.Context, accept func(context.Context, Inbound) error) error
	// Send delivers text to the address. text is Markdown (CommonMark with GitHub's tables, strikethrough, task lists
	// and bare links); the adapter shows its formatting as the platform can, never as the characters of its marks.
	Send(ctx context.Context, address, text string) error
	// Check makes sure the platform accepts the channel's credential; an error names the credential.
	Check(ctx context.Context) error
}

// Draft is an answer while it is written: the model's thinking so far and its text so far.
type Draft struct {
	// Text is Markdown as Send takes it; empty while the model has written no words of the answer.
	Text string
	// Thinking is the model's reasoning so far; shown above Text.
	Thinking string
}

// Drafts shows answers at an address while they are written.
type Drafts interface {
	// Draft shows d as the draft id at the address, in place of the last draft of that id; a message sent to the
	// address ends it. It returns ErrDraftLater, having shown nothing, when the platform's limits allow no draft now.
	Draft(ctx context.Context, address string, id int64, d Draft) error
}

// ErrDraftLater is the outcome of a draft the platform's limits do not allow now; a later one may be shown.
var ErrDraftLater = errors.New("the platform allows no draft now")

// ApprovalStatus is the terminal state of an approval card.
type ApprovalStatus string

// The terminal states of an approval card.
const (
	ApprovalApproved   ApprovalStatus = "approved"
	ApprovalRejected   ApprovalStatus = "rejected"
	ApprovalUnanswered ApprovalStatus = "unanswered"
)

// ApprovalCard is a confirmation prompt for a tool call awaiting the owner's decision.
type ApprovalCard struct {
	ID          string
	Tool        string
	Description string
	Arguments   string
}

// ApprovalPress is the owner's button press on an approval card.
type ApprovalPress struct {
	ID       string
	Approved bool
}

// Approvals shows confirmation cards with decision buttons and clears them once decided.
type Approvals interface {
	// SendApproval delivers card to address and returns the platform's identifier of the sent message.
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

// Peer is the person who sent a message.
type Peer struct {
	// ExternalID is the platform's identifier of the person.
	ExternalID string
	// Address is where an answer to the person goes.
	Address string
	// Name is the name the person shows on the platform.
	Name string
}

// Pairing finds the person who holds a pairing code.
type Pairing interface {
	// Link returns the address a person opens to send the code to Duq.
	Link(ctx context.Context, code string) (string, error)
	// Paired waits for the first private message that carries the code and returns its sender. Every other message
	// that arrives meanwhile is confirmed to the platform and ignored.
	Paired(ctx context.Context, code string) (Peer, error)
}

// Adapter is one channel adapter.
type Adapter struct {
	// New returns the channel, configured from the adapter's own variables of the environment that lookup returns and
	// from its kept credential, without a call to the platform; its calls to the platform go through transport. An
	// error names the variable or the credential.
	New func(lookup func(key string) (string, bool), credential string, transport http.RoundTripper, log *slog.Logger) (Channel, error)
	// Install is what the installer needs to pair the owner in the channel and make it the default one; nil for an
	// adapter whose channel does not implement the pairing. With it, New returns a channel that is also a Pairing.
	Install *Install
}

// Install is how the installer offers a channel and sets it up.
type Install struct {
	// Description is the channel's line in the menu: what it is and what it needs.
	Description string
	Credential  Credential
	Texts       Texts
	// OldOwner is the variable in which a configuration older than the pairing named the owner's identifier in the
	// channel; empty for none.
	OldOwner string
}

// Credential is the secret the channel needs from the owner, kept in the store of secrets.
type Credential struct {
	// Variable is the variable under which the installer finds the credential in its own environment.
	Variable string
	// Title and Description are the question on a terminal; Prompt is the question as a line.
	Title       string
	Description string
	Prompt      string
	// Check returns the line to show when the platform refuses answer, and an error when it cannot tell. value returns
	// another variable of the configuration.
	Check func(ctx context.Context, answer string, value func(ctx context.Context, key string) (string, error), transport http.RoundTripper) (string, error)
}

// Texts are what the installer and the pairing say about the channel.
type Texts struct {
	// Link is the prompt of the pairing's link.
	Link string
	// Waiting is the line while the pairing waits for the owner.
	Waiting string
	// Written is the installer's closing line: where Duq has written to the owner.
	Written string
}
