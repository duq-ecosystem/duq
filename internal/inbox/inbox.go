// Package inbox is the port of the one durable entrance of everything that starts a turn (A-7).
package inbox

import (
	"context"
	"errors"
)

// Input is one thing that starts a turn.
type Input struct {
	// Origin identifies the input among all inputs: an input with a known origin is a repeat.
	Origin  string
	Channel string
	Address string
	// User is the identifier of the person the input comes from.
	User string
	Text string
}

// ErrInvalid is returned by a handler for an input that can never be handled.
var ErrInvalid = errors.New("invalid input")

// Inbox stores inputs until they are handled.
type Inbox interface {
	// Put stores the input durably.
	Put(ctx context.Context, in Input) error
	// Consume hands every input to handle until ctx ends and removes it once handle returned nil. An input that
	// cannot be decoded, has no origin, or for which handle returns ErrInvalid is dropped. Any other error of
	// handle ends Consume with that error.
	Consume(ctx context.Context, handle func(context.Context, Input) error) error
}
