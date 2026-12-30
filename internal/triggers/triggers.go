// Package triggers is the port of persistent time and connector-event triggers: their values, schedule validation,
// cadence advancement, event matching, and 5-method store boundary (A-2, A-4).
package triggers

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Kind identifies how a trigger fires.
type Kind string

const (
	// KindAt fires once at an RFC 3339 timestamp and disables itself.
	KindAt Kind = "at"
	// KindEvery fires repeatedly on a fixed Go duration (>= 1s).
	KindEvery Kind = "every"
	// KindCron fires on a 5-field POSIX cron schedule in an IANA timezone.
	KindCron Kind = "cron"
	// KindEvent fires when an MCP connector emits a matching resource update.
	KindEvent Kind = "event"
)

// ErrNotFound is returned when a trigger ID does not exist in the store.
var ErrNotFound = errors.New("trigger not found")

// Trigger is one persistent time or event trigger.
type Trigger struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Prompt        string     `json:"prompt"`
	Kind          Kind       `json:"kind"`
	Channel       string     `json:"channel,omitempty"`
	Address       string     `json:"address,omitempty"`
	Schedule      string     `json:"schedule,omitempty"`
	Timezone      string     `json:"timezone,omitempty"`
	Connector     string     `json:"connector,omitempty"`
	URI           string     `json:"uri,omitempty"`
	Match         string     `json:"match,omitempty"`
	WindowSeconds int        `json:"window_seconds,omitempty"`
	Once          bool       `json:"once"`
	Enabled       bool       `json:"enabled"`
	NextRunAt     *time.Time `json:"next_run_at,omitempty"`
	LastRunAt     *time.Time `json:"last_run_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// Claimed is a due time trigger claimed from Store.ClaimDue along with the scheduled timestamp it was due at.
type Claimed struct {
	Trigger Trigger
	DueAt   time.Time
}

// Store persists triggers (at most 5 methods per A-4).
type Store interface {
	Create(ctx context.Context, t Trigger) (Trigger, error)
	List(ctx context.Context) ([]Trigger, error)
	Update(ctx context.Context, id string, fn func(Trigger) (Trigger, error)) (Trigger, error)
	Delete(ctx context.Context, id string) (bool, error)
	ClaimDue(ctx context.Context, now time.Time, advance func(Trigger, time.Time) (*time.Time, bool)) ([]Claimed, error)
}

// ValidateAndPrepare normalizes t, checks its fields by Kind, and computes NextRunAt relative to now.
func ValidateAndPrepare(t Trigger, now time.Time) (Trigger, error) {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		return Trigger{}, errors.New("trigger name is required")
	}
	t.Prompt = strings.TrimSpace(t.Prompt)
	if t.Prompt == "" {
		return Trigger{}, errors.New("trigger prompt is required")
	}
	t.Channel = strings.TrimSpace(t.Channel)
	t.Address = strings.TrimSpace(t.Address)
	if (t.Channel == "") != (t.Address == "") {
		return Trigger{}, errors.New("trigger channel and address must be set together")
	}
	t.Schedule = strings.TrimSpace(t.Schedule)
	t.Timezone = strings.TrimSpace(t.Timezone)
	t.Connector = strings.TrimSpace(t.Connector)
	t.URI = strings.TrimSpace(t.URI)
	t.Match = strings.TrimSpace(t.Match)

	switch t.Kind {
	case KindAt:
		return prepareAt(t)
	case KindEvery:
		return prepareEvery(t, now)
	case KindCron:
		return prepareCron(t, now)
	case KindEvent:
		return prepareEvent(t)
	default:
		return Trigger{}, fmt.Errorf("unknown trigger kind %q", t.Kind)
	}
}

func hasEventFields(t Trigger) bool {
	return t.Connector != "" || t.URI != "" || t.Match != "" || t.WindowSeconds != 0
}

func prepareAt(t Trigger) (Trigger, error) {
	if hasEventFields(t) {
		return Trigger{}, errors.New("at trigger cannot set connector, uri, match, or window_seconds")
	}
	if t.Timezone != "" {
		return Trigger{}, errors.New("at trigger schedule carries its own RFC 3339 offset; timezone must be empty")
	}
	at, err := time.Parse(time.RFC3339, t.Schedule)
	if err != nil {
		return Trigger{}, fmt.Errorf("invalid at schedule (must be RFC 3339): %w", err)
	}
	atUTC := at.UTC()
	t.Once = true
	if t.Enabled {
		t.NextRunAt = &atUTC
	} else {
		t.NextRunAt = nil
	}
	return t, nil
}

func prepareEvery(t Trigger, now time.Time) (Trigger, error) {
	if hasEventFields(t) {
		return Trigger{}, errors.New("every trigger cannot set connector, uri, match, or window_seconds")
	}
	if t.Timezone != "" {
		return Trigger{}, errors.New("every trigger does not take a timezone")
	}
	d, err := time.ParseDuration(t.Schedule)
	if err != nil {
		return Trigger{}, fmt.Errorf("invalid every duration: %w", err)
	}
	if d < time.Second {
		return Trigger{}, errors.New("every duration must be at least 1s")
	}
	t.Once = false
	if t.Enabled {
		next := now.UTC().Add(d)
		t.NextRunAt = &next
	} else {
		t.NextRunAt = nil
	}
	return t, nil
}

func prepareCron(t Trigger, now time.Time) (Trigger, error) {
	if hasEventFields(t) {
		return Trigger{}, errors.New("cron trigger cannot set connector, uri, match, or window_seconds")
	}
	if t.Timezone == "" {
		return Trigger{}, errors.New("cron trigger requires an IANA timezone")
	}
	loc, err := time.LoadLocation(t.Timezone)
	if err != nil {
		return Trigger{}, fmt.Errorf("invalid timezone %q: %w", t.Timezone, err)
	}
	next, err := NextCron(t.Schedule, loc, now)
	if err != nil {
		return Trigger{}, err
	}
	if t.Enabled {
		nextUTC := next.UTC()
		t.NextRunAt = &nextUTC
	} else {
		t.NextRunAt = nil
	}
	return t, nil
}

func prepareEvent(t Trigger) (Trigger, error) {
	if t.Connector == "" {
		return Trigger{}, errors.New("event trigger requires connector (\"*\" or connector name)")
	}
	if t.Schedule != "" || t.Timezone != "" {
		return Trigger{}, errors.New("event trigger cannot set schedule or timezone")
	}
	if t.WindowSeconds < 0 {
		return Trigger{}, errors.New("window_seconds must be non-negative")
	}
	t.NextRunAt = nil
	return t, nil
}

// Advance computes the next run timestamp and enabled state after t is claimed at now.
// Missed recurring ticks during downtime coalesce into a single fire while preserving the schedule's cadence.
func Advance(t Trigger, now time.Time) (nextRun *time.Time, enabled bool) {
	if t.Kind == KindAt || t.Once {
		return nil, false
	}
	switch t.Kind {
	case KindEvery:
		return advanceEvery(t, now)
	case KindCron:
		loc, err := time.LoadLocation(t.Timezone)
		if err != nil {
			return nil, false
		}
		next, err := NextCron(t.Schedule, loc, now)
		if err != nil {
			return nil, false
		}
		nextUTC := next.UTC()
		return &nextUTC, true
	case KindAt, KindEvent:
		return nil, false
	default:
		return nil, false
	}
}

func advanceEvery(t Trigger, now time.Time) (*time.Time, bool) {
	d, err := time.ParseDuration(t.Schedule)
	if err != nil || d < time.Second {
		return nil, false
	}
	nowUTC := now.UTC()
	if t.NextRunAt == nil {
		next := nowUTC.Add(d)
		return &next, true
	}
	anchor := t.NextRunAt.UTC()
	if nowUTC.Before(anchor) {
		return &anchor, true
	}
	steps := (nowUTC.Sub(anchor) / d) + 1
	next := anchor.Add(steps * d)
	return &next, true
}

// MatchesEvent reports whether t is an enabled event trigger matching (connector, uri, content).
func (t Trigger) MatchesEvent(connector, uri, content string) bool {
	if !t.Enabled || t.Kind != KindEvent {
		return false
	}
	if t.Connector != "*" && t.Connector != connector {
		return false
	}
	if !matchURI(t.URI, uri) {
		return false
	}
	if t.Match != "" && !strings.Contains(strings.ToLower(content), strings.ToLower(t.Match)) {
		return false
	}
	return true
}

func matchURI(pattern, uri string) bool {
	if pattern == "" || pattern == uri {
		return true
	}
	if prefix, ok := strings.CutSuffix(pattern, "*"); ok {
		return strings.HasPrefix(uri, prefix)
	}
	return false
}
