package journaltest

import (
	"context"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/journal"
)

// Journal is the journal in memory.
type Journal struct {
	mu     sync.Mutex
	events []journal.Event
}

var _ journal.Journal = (*Journal)(nil)

// New returns an empty journal in memory.
func New() *Journal {
	return &Journal{}
}

// Append adds the events in order, each with the next seq, or none of them when ctx has ended or one has an
// origin the journal holds or an earlier event of the same append has.
func (j *Journal) Append(ctx context.Context, events ...journal.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	for i, e := range events {
		sameOrigin := func(other journal.Event) bool { return other.Origin == e.Origin }
		if e.Origin != "" && (slices.ContainsFunc(j.events, sameOrigin) || slices.ContainsFunc(events[:i], sameOrigin)) {
			return journal.ErrDuplicate
		}
	}
	for _, e := range events {
		e.Seq = int64(len(j.events)) + 1
		j.events = append(j.events, e)
	}
	return nil
}

// Read returns the events with Seq above after, in order.
func (j *Journal) Read(_ context.Context, after int64) ([]journal.Event, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []journal.Event
	for _, e := range j.events {
		if e.Seq > after {
			out = append(out, e)
		}
	}
	return out, nil
}
