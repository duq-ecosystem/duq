// Package runner schedules time triggers via context.WithDeadline without polling (A-18), routes inbound MCP
// connector signals across event triggers with optional storm coalescing, and provides Duq's core trigger tools.
package runner

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/triggers"
)

const maxWindowItems = 32

var errAlreadyDisabled = errors.New("trigger already disabled")

// Config configures a trigger Runner.
type Config struct {
	Store          triggers.Store
	Fire           func(ctx context.Context, origin string, t triggers.Trigger, payload string) error
	ResolveTarget  func(ctx context.Context, channel, address string) (resolvedChannel, resolvedAddress string, err error)
	FallbackSignal func(ctx context.Context, connector, uri, content string) error
	Now            func() time.Time
	Log            *slog.Logger
}

type eventWindow struct {
	trigger  triggers.Trigger
	deadline time.Time
	seen     map[[32]byte]struct{}
	items    []string
	overflow int
}

// Runner drives time and event triggers over a triggers.Store.
type Runner struct {
	store         triggers.Store
	fire          func(ctx context.Context, origin string, t triggers.Trigger, payload string) error
	resolveTarget func(ctx context.Context, channel, address string) (string, string, error)
	fallback      func(ctx context.Context, connector, uri, content string) error
	now           func() time.Time
	log           *slog.Logger
	wake          chan struct{}
	mu            sync.Mutex
	windows       map[string]*eventWindow
}

// New returns an event-driven trigger Runner.
func New(cfg Config) *Runner {
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	log := cfg.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Runner{
		store:         cfg.Store,
		fire:          cfg.Fire,
		resolveTarget: cfg.ResolveTarget,
		fallback:      cfg.FallbackSignal,
		now:           nowFn,
		log:           log,
		wake:          make(chan struct{}, 1),
		windows:       make(map[string]*eventWindow),
	}
}

func (r *Runner) nudge() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *Runner) clearWindow(id string) {
	r.mu.Lock()
	delete(r.windows, id)
	r.mu.Unlock()
}

func windowInvalidated(before, updated triggers.Trigger) bool {
	return !updated.Enabled || updated.Kind != triggers.KindEvent || updated.WindowSeconds <= 0 ||
		updated.Connector != before.Connector || updated.URI != before.URI || updated.Match != before.Match ||
		updated.Channel != before.Channel || updated.Address != before.Address
}

func (r *Runner) syncWindow(before, updated triggers.Trigger) {
	r.mu.Lock()
	defer r.mu.Unlock()
	win, ok := r.windows[updated.ID]
	if !ok {
		return
	}
	if windowInvalidated(before, updated) {
		delete(r.windows, updated.ID)
		return
	}
	if updated.WindowSeconds != before.WindowSeconds {
		delta := time.Duration(updated.WindowSeconds-before.WindowSeconds) * time.Second
		win.deadline = win.deadline.Add(delta)
	}
	win.trigger = updated
}

// Run claims due triggers and coalescing windows and parks until the earliest deadline or nudge without polling.
func (r *Runner) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		now := r.now().UTC()
		if err := r.fireDueTime(ctx, now); err != nil {
			return ignoreIfCanceled(ctx, err)
		}
		if err := r.fireDueWindows(ctx, now); err != nil {
			return ignoreIfCanceled(ctx, err)
		}
		earliest, err := r.earliestDeadline(ctx)
		if err != nil {
			return ignoreIfCanceled(ctx, err)
		}
		if !r.waitUntil(ctx, earliest) {
			return nil
		}
	}
	return nil
}

func ignoreIfCanceled(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return nil //nolint:nilerr // context cancellation stops the runner cleanly without reporting an error.
	}
	return err
}

func (r *Runner) waitUntil(ctx context.Context, earliest *time.Time) bool {
	if earliest == nil {
		select {
		case <-r.wake:
			return ctx.Err() == nil
		case <-ctx.Done():
			return false
		}
	}
	waitCtx, cancel := context.WithDeadline(ctx, *earliest)
	defer cancel()
	select {
	case <-waitCtx.Done():
		return ctx.Err() == nil
	case <-r.wake:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

func (r *Runner) fireDueTime(ctx context.Context, now time.Time) error {
	claimed, err := r.store.ClaimDue(ctx, now, triggers.Advance)
	if err != nil {
		return err
	}
	for _, c := range claimed {
		if r.fire == nil {
			continue
		}
		origin := fmt.Sprintf("trigger:%s:%d", c.Trigger.ID, c.DueAt.UTC().Unix())
		if err := r.fire(ctx, origin, c.Trigger, ""); err != nil {
			r.log.Warn("time trigger fire failed", "id", c.Trigger.ID, "name", c.Trigger.Name, "error", err)
		}
	}
	return nil
}

func (r *Runner) fireDueWindows(ctx context.Context, now time.Time) error {
	due := r.popDueWindows(now)
	for _, win := range due {
		saved, ok, err := r.claimEventFire(ctx, win.trigger.ID, now)
		if err != nil {
			return err
		}
		if !ok || r.fire == nil {
			continue
		}
		origin := fmt.Sprintf("trigger:%s:window:%d", saved.ID, win.deadline.UTC().UnixNano())
		payload := formatWindowPayload(win)
		if err := r.fire(ctx, origin, saved, payload); err != nil {
			r.log.Warn("windowed event trigger fire failed", "id", saved.ID, "name", saved.Name, "error", err)
		}
	}
	return nil
}

func (r *Runner) popDueWindows(now time.Time) []*eventWindow {
	r.mu.Lock()
	defer r.mu.Unlock()
	var due []*eventWindow
	for id, win := range r.windows {
		if !win.deadline.After(now) {
			due = append(due, win)
			delete(r.windows, id)
		}
	}
	slices.SortFunc(due, func(a, b *eventWindow) int {
		if c := a.deadline.Compare(b.deadline); c != 0 {
			return c
		}
		return cmp.Compare(a.trigger.ID, b.trigger.ID)
	})
	return due
}

func (r *Runner) earliestDeadline(ctx context.Context) (*time.Time, error) {
	list, err := r.store.List(ctx)
	if err != nil {
		return nil, err
	}
	var earliest *time.Time
	for _, t := range list {
		if t.Enabled && t.NextRunAt != nil {
			earliest = earlierTime(earliest, t.NextRunAt.UTC())
		}
	}
	r.mu.Lock()
	for _, win := range r.windows {
		earliest = earlierTime(earliest, win.deadline)
	}
	r.mu.Unlock()
	return earliest, nil
}

func earlierTime(cur *time.Time, candidate time.Time) *time.Time {
	if cur == nil || candidate.Before(*cur) {
		c := candidate
		return &c
	}
	return cur
}

// OnSignal matches an inbound MCP connector signal against enabled event triggers, coalescing windowed triggers and
// delegating unmatched signals to FallbackSignal.
func (r *Runner) OnSignal(ctx context.Context, connector, uri, content string) {
	list, err := r.store.List(ctx)
	if err != nil {
		r.log.Warn("trigger store list failed on signal", "connector", connector, "uri", uri, "error", err)
		return
	}
	var matched []triggers.Trigger
	for _, t := range list {
		if t.MatchesEvent(connector, uri, content) {
			matched = append(matched, t)
		}
	}
	if len(matched) == 0 {
		if r.fallback != nil {
			if err := r.fallback(ctx, connector, uri, content); err != nil {
				r.log.Warn("fallback connector signal failed", "connector", connector, "uri", uri, "error", err)
			}
		}
		return
	}
	sum := sha256.Sum256([]byte(connector + "\x00" + uri + "\x00" + content))
	item := fmt.Sprintf("connector=%s uri=%s\n%s", connector, uri, content)
	now := r.now().UTC()
	for _, t := range matched {
		r.dispatchMatchedEvent(ctx, t, now, sum, item)
	}
}

func (r *Runner) dispatchMatchedEvent(ctx context.Context, t triggers.Trigger, now time.Time, sum [32]byte, item string) {
	if t.WindowSeconds > 0 {
		if r.bufferWindowEvent(t, now, sum, item) {
			r.nudge()
		}
		return
	}
	saved, ok, err := r.claimEventFire(ctx, t.ID, now)
	if err != nil {
		r.log.Warn("claim event trigger fire failed", "id", t.ID, "error", err)
		return
	}
	if !ok || r.fire == nil {
		return
	}
	origin := fmt.Sprintf("trigger:%s:event:%s", saved.ID, hex.EncodeToString(sum[:8]))
	if err := r.fire(ctx, origin, saved, item); err != nil {
		r.log.Warn("event trigger fire failed", "id", saved.ID, "name", saved.Name, "error", err)
	}
}

func (r *Runner) bufferWindowEvent(t triggers.Trigger, now time.Time, sum [32]byte, item string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	win, exists := r.windows[t.ID]
	if !exists {
		win = &eventWindow{
			trigger:  t,
			deadline: now.Add(time.Duration(t.WindowSeconds) * time.Second),
			seen:     make(map[[32]byte]struct{}),
		}
		r.windows[t.ID] = win
	} else {
		win.trigger = t
	}
	if _, dup := win.seen[sum]; dup {
		return !exists
	}
	win.seen[sum] = struct{}{}
	if len(win.items) < maxWindowItems {
		win.items = append(win.items, item)
	} else {
		win.overflow++
	}
	return !exists
}

func (r *Runner) claimEventFire(ctx context.Context, id string, now time.Time) (triggers.Trigger, bool, error) {
	nowUTC := now.UTC()
	saved, err := r.store.Update(ctx, id, func(cur triggers.Trigger) (triggers.Trigger, error) {
		if !cur.Enabled || cur.Kind != triggers.KindEvent {
			return cur, errAlreadyDisabled
		}
		cur.LastRunAt = &nowUTC
		if cur.Once {
			cur.Enabled = false
			cur.NextRunAt = nil
		}
		return cur, nil
	})
	if errors.Is(err, triggers.ErrNotFound) || errors.Is(err, errAlreadyDisabled) {
		return triggers.Trigger{}, false, nil
	}
	if err != nil {
		return triggers.Trigger{}, false, err
	}
	return saved, true, nil
}

func formatWindowPayload(win *eventWindow) string {
	body := strings.Join(win.items, "\n---\n")
	if win.overflow > 0 {
		return fmt.Sprintf("%s\n(+%d more coalesced events)", body, win.overflow)
	}
	return body
}
