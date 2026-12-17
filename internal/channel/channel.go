// Package channel is the port of the places people talk to Duq in. Each platform is an adapter in a package below
// this one. A channel does not know who the owner is.
package channel

import (
	"context"
	"time"
)

// Inbound is one message to Duq.
type Inbound struct {
	// ID is the platform's identifier of the message, unique within the channel.
	ID string
	// Sender is the platform's identifier of the person who sent it.
	Sender string
	// Address is where an answer to it goes.
	Address string
	Text    string
	// Message is the platform's identifier of the message within its address: what Setup.Delete takes.
	Message string
	// Sent is when the platform says the message was sent.
	Sent time.Time
}

// Channel is one platform people talk to Duq on.
type Channel interface {
	// Name is the channel's name in origins, inputs and accounts.
	Name() string
	// Receive hands every inbound message to accept until ctx ends. A message is confirmed to the platform only
	// after accept returned nil; an error of accept ends Receive with that error.
	Receive(ctx context.Context, accept func(context.Context, Inbound) error) error
	// Send delivers text to the address.
	Send(ctx context.Context, address, text string) error
}

// Setup is a channel that can lead the owner's setup dialogue: besides what every channel does, it deletes a message
// of the owner, so that a secret the owner sent does not stay in the chat. A platform that cannot delete a message of
// its user cannot be the default channel.
type Setup interface {
	Channel
	// Delete deletes the message m that the channel handed over.
	Delete(ctx context.Context, m Inbound) error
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
