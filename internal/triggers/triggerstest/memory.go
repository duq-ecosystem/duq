// Package triggerstest provides an in-memory triggers.Store double and the port contract test suite.
package triggerstest

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/triggers"
)

// Memory is an in-memory implementation of triggers.Store safe for concurrent use.
type Memory struct {
	mu      sync.Mutex
	seq     uint64
	records map[string]triggers.Trigger
	lists   int
}

var _ triggers.Store = (*Memory)(nil)

// New returns an empty in-memory triggers store.
func New() *Memory {
	return &Memory{records: make(map[string]triggers.Trigger)}
}

// ListCalls returns the number of List invocations recorded by Memory.
func (m *Memory) ListCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lists
}

// Create persists t, assigning a UUID and CreatedAt when unset.
func (m *Memory) Create(_ context.Context, t triggers.Trigger) (triggers.Trigger, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := cloneTrigger(t)
	if cp.ID == "" {
		m.seq++
		cp.ID = fmt.Sprintf("00000000-0000-7000-8000-%012x", m.seq)
	}
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	} else {
		cp.CreatedAt = cp.CreatedAt.UTC()
	}
	m.records[cp.ID] = cp
	return cloneTrigger(cp), nil
}

// List returns all triggers ordered by CreatedAt then ID.
func (m *Memory) List(_ context.Context) ([]triggers.Trigger, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lists++
	out := make([]triggers.Trigger, 0, len(m.records))
	for _, r := range m.records {
		out = append(out, cloneTrigger(r))
	}
	slices.SortFunc(out, func(a, b triggers.Trigger) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out, nil
}

// Update atomically reads id, applies fn, and stores the updated trigger (preserving ID and CreatedAt).
func (m *Memory) Update(_ context.Context, id string, fn func(triggers.Trigger) (triggers.Trigger, error)) (triggers.Trigger, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.records[id]
	if !ok {
		return triggers.Trigger{}, triggers.ErrNotFound
	}
	updated, err := fn(cloneTrigger(cur))
	if err != nil {
		return triggers.Trigger{}, err
	}
	cp := cloneTrigger(updated)
	cp.ID = cur.ID
	cp.CreatedAt = cur.CreatedAt
	m.records[id] = cp
	return cloneTrigger(cp), nil
}

// Delete removes id and reports whether a trigger existed.
func (m *Memory) Delete(_ context.Context, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.records[id]; !ok {
		return false, nil
	}
	delete(m.records, id)
	return true, nil
}

// ClaimDue atomically claims all enabled triggers with NextRunAt <= now ordered by NextRunAt then ID,
// updates each row using advance, and returns the claimed triggers with their original DueAt timestamps.
func (m *Memory) ClaimDue(_ context.Context, now time.Time, advance func(triggers.Trigger, time.Time) (*time.Time, bool)) ([]triggers.Claimed, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	nowUTC := now.UTC()
	var due []triggers.Trigger
	for _, r := range m.records {
		if r.Enabled && r.NextRunAt != nil && !r.NextRunAt.After(nowUTC) {
			due = append(due, cloneTrigger(r))
		}
	}
	slices.SortFunc(due, func(a, b triggers.Trigger) int {
		if c := a.NextRunAt.Compare(*b.NextRunAt); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	claimed := make([]triggers.Claimed, 0, len(due))
	for _, cur := range due {
		dueAt := cur.NextRunAt.UTC()
		nextRun, enabled := advance(cloneTrigger(cur), nowUTC)
		cur.NextRunAt = cloneTimePtr(nextRun)
		cur.LastRunAt = cloneTimePtr(&nowUTC)
		cur.Enabled = enabled
		m.records[cur.ID] = cur
		claimed = append(claimed, triggers.Claimed{
			Trigger: cloneTrigger(cur),
			DueAt:   dueAt,
		})
	}
	return claimed, nil
}

func cloneTrigger(t triggers.Trigger) triggers.Trigger {
	t.NextRunAt = cloneTimePtr(t.NextRunAt)
	t.LastRunAt = cloneTimePtr(t.LastRunAt)
	return t
}

func cloneTimePtr(p *time.Time) *time.Time {
	if p == nil {
		return nil
	}
	u := p.UTC()
	return &u
}
