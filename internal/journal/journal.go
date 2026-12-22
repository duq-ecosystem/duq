// Package journal is the port of the journal, the single source of truth of the conversation (A-6).
package journal

import (
	"context"
	"encoding/json"
	"errors"
)

// Event is one fact of the conversation.
type Event struct {
	// Seq is assigned by the journal.
	Seq int64
	// Turn is the Seq of the input.received of the turn; zero on an input.received.
	Turn int64
	Type string
	// Origin is set on an input.received only.
	Origin string
	Data   json.RawMessage
}

// ErrDuplicate reports an event whose origin the journal already holds.
var ErrDuplicate = errors.New("origin already recorded")

// Journal keeps the events in order. Events are never changed or deleted.
type Journal interface {
	// Append adds the events in order, all or none. An event whose Origin the journal holds makes it return
	// ErrDuplicate. In a context that has ended it adds nothing and returns the context's error: what a stop cut
	// short leaves nothing in the journal.
	Append(ctx context.Context, events ...Event) error
	// Read returns the events with Seq above after, in order.
	Read(ctx context.Context, after int64) ([]Event, error)
}
