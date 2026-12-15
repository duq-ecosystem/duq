// Package channel is the port of the places the owner talks to Duq in. Each platform is an adapter in a package below
// this one.
package channel

import "context"

// Inbound is one message of the owner.
type Inbound struct {
	// ID is the platform's identifier of the message, unique within the channel.
	ID string
	// Address is where an answer to it goes.
	Address string
	Text    string
}

// Channel is one platform the owner talks to Duq on.
type Channel interface {
	// Name is the channel's name in origins and inputs.
	Name() string
	// Receive hands every inbound message to accept until ctx ends. A message is confirmed to the platform only
	// after accept returned nil; an error of accept ends Receive with that error.
	Receive(ctx context.Context, accept func(context.Context, Inbound) error) error
	// Send delivers text to the address.
	Send(ctx context.Context, address, text string) error
	// Owner is the address of the owner.
	Owner() string
}
