// Package skillstest provides an in-memory skills.Store double and the port contract test suite.
package skillstest

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/skills"
)

// Memory is an in-memory implementation of skills.Store safe for concurrent use.
type Memory struct {
	mu     sync.Mutex
	now    func() time.Time
	byName map[string]skills.Skill
}

var _ skills.Store = (*Memory)(nil)

// New returns an empty in-memory skills store backed by the wall clock.
func New() *Memory {
	return NewWithClock(time.Now)
}

// NewWithClock returns an empty in-memory skills store using now for timestamps.
func NewWithClock(now func() time.Time) *Memory {
	if now == nil {
		now = time.Now
	}
	return &Memory{
		now:    now,
		byName: make(map[string]skills.Skill),
	}
}

// Save validates, normalizes, and upserts s, preserving CreatedAt on existing skills.
func (m *Memory) Save(_ context.Context, s skills.Skill) (skills.Skill, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	prepared, err := skills.Prepare(s, m.now().UTC())
	if err != nil {
		return skills.Skill{}, err
	}
	if existing, ok := m.byName[prepared.Name]; ok {
		prepared.CreatedAt = existing.CreatedAt
		if prepared.UpdatedAt.Before(prepared.CreatedAt) {
			prepared.UpdatedAt = prepared.CreatedAt
		}
	}
	stored := cloneSkill(prepared)
	m.byName[stored.Name] = stored
	return cloneSkill(stored), nil
}

// Get returns the skill named name or skills.ErrNotFound.
func (m *Memory) Get(_ context.Context, name string) (skills.Skill, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := strings.TrimSpace(name)
	s, ok := m.byName[key]
	if !ok {
		return skills.Skill{}, fmt.Errorf("%w: %q", skills.ErrNotFound, key)
	}
	return cloneSkill(s), nil
}

// List returns summaries of all stored skills ordered ascending by Name.
func (m *Memory) List(_ context.Context) ([]skills.Summary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]skills.Summary, 0, len(m.byName))
	for _, s := range m.byName {
		out = append(out, s.Summary())
	}
	slices.SortFunc(out, func(a, b skills.Summary) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return out, nil
}

// Delete removes name and reports whether a skill existed.
func (m *Memory) Delete(_ context.Context, name string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := strings.TrimSpace(name)
	if _, ok := m.byName[key]; !ok {
		return false, nil
	}
	delete(m.byName, key)
	return true, nil
}

func cloneSkill(s skills.Skill) skills.Skill {
	if len(s.References) == 0 {
		s.References = nil
	} else {
		s.References = maps.Clone(s.References)
	}
	s.CreatedAt = s.CreatedAt.UTC()
	s.UpdatedAt = s.UpdatedAt.UTC()
	return s
}
