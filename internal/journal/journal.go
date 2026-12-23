// Package journal is the port of the journal, the single source of truth of the conversation (A-6).
package journal

import (
	"context"
	"encoding/json"
	"errors"
	"time"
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

// Records reads turns of the journal, newest first, with the time each event was recorded.
type Records interface {
	// Turns returns the turns matching q, newest first, each with its events in Seq order.
	Turns(ctx context.Context, q Query) ([]Turn, error)
}

// Query bounds which turns Records.Turns returns.
type Query struct {
	// Turn, when above zero, asks for that one turn alone.
	Turn int64
	// Before, when above zero, asks for turns whose root Seq is below Before.
	Before int64
	// Until, when non-zero, asks for turns whose root was recorded at or before Until.
	Until time.Time
	// Limit is the most turns to return when Turn is zero; zero or less returns none.
	Limit int
}

// Turn is one turn of the journal: its input.received and every event of it, in Seq order.
type Turn struct {
	Events []Recorded
}

// Recorded is an Event with the UTC time the journal recorded it.
type Recorded struct {
	Event
	At time.Time
}
