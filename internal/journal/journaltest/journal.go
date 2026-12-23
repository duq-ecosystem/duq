package journaltest

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/journal"
)

// Journal is the journal in memory.
type Journal struct {
	mu     sync.Mutex
	events []journal.Recorded
}

var (
	_ journal.Journal = (*Journal)(nil)
	_ journal.Records = (*Journal)(nil)
)

// New returns an empty journal in memory.
func New() *Journal {
	return &Journal{}
}

// Append adds the events in order, each with the next seq, or none of them when ctx has ended or one has an
// origin the journal holds or an earlier event of the same append has.
func (j *Journal) Append(ctx context.Context, events ...journal.Event) error {
	return j.AppendAt(ctx, time.Now().UTC(), events...)
}

// AppendAt adds the events as Append does, recording each with the UTC timestamp at.
func (j *Journal) AppendAt(ctx context.Context, at time.Time, events ...journal.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	for i, e := range events {
		sameOrigin := func(other journal.Recorded) bool { return other.Origin == e.Origin }
		sameIncoming := func(other journal.Event) bool { return other.Origin == e.Origin }
		if e.Origin != "" && (slices.ContainsFunc(j.events, sameOrigin) || slices.ContainsFunc(events[:i], sameIncoming)) {
			return journal.ErrDuplicate
		}
	}
	utc := at.UTC()
	var batchTurn int64
	for _, e := range events {
		e.Seq = int64(len(j.events)) + 1
		if e.Turn == 0 && e.Type != "input.received" && batchTurn != 0 {
			e.Turn = batchTurn
		}
		if e.Type == "input.received" {
			batchTurn = e.Seq
		}
		j.events = append(j.events, journal.Recorded{Event: e, At: utc})
	}
	return nil
}

// Read returns the events with Seq above after, in order.
func (j *Journal) Read(_ context.Context, after int64) ([]journal.Event, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []journal.Event
	for _, r := range j.events {
		if r.Seq > after {
			out = append(out, r.Event)
		}
	}
	return out, nil
}

// Turns returns the turns matching q, newest first, each with its events in Seq order.
func (j *Journal) Turns(ctx context.Context, q journal.Query) ([]journal.Turn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	roots := j.matchingRoots(q)
	if len(roots) == 0 {
		return nil, nil
	}
	turns := make([]journal.Turn, len(roots))
	index := make(map[int64]int, len(roots))
	for i, root := range roots {
		index[root] = i
	}
	for _, r := range j.events {
		root := r.Turn
		if root == 0 {
			root = r.Seq
		}
		if i, ok := index[root]; ok {
			turns[i].Events = append(turns[i].Events, r)
		}
	}
	return turns, nil
}

// matchingRoots returns the root seqs matching q, newest first.
func (j *Journal) matchingRoots(q journal.Query) []int64 {
	if q.Turn < 0 {
		return nil
	}
	if q.Turn > 0 {
		return j.singleRoot(q.Turn)
	}
	if q.Limit <= 0 {
		return nil
	}
	var roots []int64
	for i := len(j.events) - 1; i >= 0 && len(roots) < q.Limit; i-- {
		if rootMatches(j.events[i], q) {
			roots = append(roots, j.events[i].Seq)
		}
	}
	return roots
}

func (j *Journal) singleRoot(seq int64) []int64 {
	for _, r := range j.events {
		if r.Seq == seq && r.Turn == 0 && r.Type == "input.received" {
			return []int64{r.Seq}
		}
	}
	return nil
}

func rootMatches(r journal.Recorded, q journal.Query) bool {
	if r.Turn != 0 || r.Type != "input.received" {
		return false
	}
	if q.Before > 0 && r.Seq >= q.Before {
		return false
	}
	return q.Until.IsZero() || !r.At.After(q.Until)
}
