package host

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/duq-ecosystem/cua"
	"github.com/duq-ecosystem/cua/desktop"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/ui"
)

var _ nest.Screen = (*Screen)(nil)

// Screen drives the virtual/graphical desktop on the nest host via github.com/duq-ecosystem/cua/desktop.
type Screen struct {
	mu     sync.Mutex
	closed bool
	open   func() (desktop.Driver, error)
	driver desktop.Driver
	snaps  snapshotCache
}

// NewScreen returns a lazily initialized desktop Screen using state under dir and environment entries from environ.
func NewScreen(dir Installation, environ []string) *Screen {
	stateDir := filepath.Join(string(dir), "desktop-state")
	lookup := envFromEnviron(environ)
	return newScreenWithOpen(func() (desktop.Driver, error) {
		return desktop.Open(stateDir, lookup)
	})
}

func newScreenWithOpen(open func() (desktop.Driver, error)) *Screen {
	return &Screen{open: open}
}

// ScreenWindows lists open desktop windows, optionally focusing FocusWindowID, closing CloseWindowIDs, or ending the session.
func (s *Screen) ScreenWindows(ctx context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
	if len(req.CloseWindowIDs) > 0 {
		s.mu.Lock()
		active := s.driver
		s.mu.Unlock()
		if active != nil {
			req.CloseWindows(ctx, active.CloseWindow)
		}
	}
	if req.EndSession {
		return nil, nil
	}
	drv, err := s.ensureDriver()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.FocusWindowID) != "" {
		if err := drv.FocusWindow(ctx, req.FocusWindowID); err != nil {
			return nil, mapScreenErr(err)
		}
	}
	wins, err := drv.Windows(ctx)
	if err != nil {
		return nil, mapScreenErr(err)
	}
	return toUIWindows(wins), nil
}

// ScreenSnapshot captures the OS accessibility tree and optional JPEG screenshot for a window or crop region.
func (s *Screen) ScreenSnapshot(ctx context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
	drv, err := s.ensureDriver()
	if err != nil {
		return ui.Snapshot{}, err
	}
	opts := desktop.SnapshotOptions{
		WindowID: req.WindowID,
		Vision:   req.Vision,
		Marks:    req.Marks,
		MaxEdge:  req.MaxEdge,
	}
	if req.Crop != nil {
		crop := cua.Rect{
			X: req.Crop.X,
			Y: req.Crop.Y,
			W: req.Crop.W,
			H: req.Crop.H,
		}
		opts.Crop = &crop
	}
	snap, err := drv.Snapshot(ctx, opts)
	if err != nil {
		return ui.Snapshot{}, mapScreenErr(err)
	}
	out := toUISnapshot(snap)
	s.snaps.store(out)
	return out, nil
}

// ScreenAct runs a batch of desktop UI actions and returns the refreshed post-action snapshot.
func (s *Screen) ScreenAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	drv, err := s.ensureDriver()
	if err != nil {
		return ui.ActResult{}, err
	}
	steps, err := convertScreenActions(req.Steps, req.SnapshotID, &s.snaps)
	if err != nil {
		return ui.ActResult{}, err
	}
	if strings.TrimSpace(req.WindowID) != "" {
		if err := drv.FocusWindow(ctx, req.WindowID); err != nil {
			return ui.ActResult{}, mapScreenErr(err)
		}
	}
	res, err := drv.Act(ctx, req.SnapshotID, steps, req.Vision, cua.Hooks{})
	out := toUIScreenActResult(res)
	s.snaps.store(out.Snapshot)
	if err != nil {
		return out, mapScreenErr(err)
	}
	return out, nil
}

// Close closes any initialized desktop driver; subsequent calls are no-ops.
func (s *Screen) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	drv := s.driver
	s.driver = nil
	s.mu.Unlock()
	if drv != nil {
		return drv.Close()
	}
	return nil
}

func (s *Screen) ensureDriver() (desktop.Driver, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errors.New("screen is closed")
	}
	if s.driver != nil {
		return s.driver, nil
	}
	if s.open == nil {
		return nil, errors.New("screen opener is nil")
	}
	drv, err := s.open()
	if err != nil {
		return nil, mapScreenErr(err)
	}
	s.driver = drv
	return drv, nil
}

func envFromEnviron(environ []string) func(string) (string, bool) {
	if len(environ) == 0 {
		return func(string) (string, bool) {
			return "", false
		}
	}
	values := make(map[string]string, len(environ))
	for _, entry := range environ {
		key, val, ok := strings.Cut(entry, "=")
		if !ok || key == "" || strings.HasPrefix(key, "DUQ_") || strings.HasPrefix(key, "COMPOSE_") {
			continue
		}
		values[key] = val
	}
	return func(key string) (string, bool) {
		val, ok := values[key]
		return val, ok
	}
}

func mapScreenErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, desktop.ErrNoDisplay) {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, err)
	}
	return err
}

func toUIWindows(raw []desktop.Window) []ui.Window {
	if len(raw) == 0 {
		return nil
	}
	out := make([]ui.Window, len(raw))
	for i, w := range raw {
		out[i] = ui.Window{
			ID:      w.ID,
			Title:   w.Title,
			App:     w.App,
			Focused: w.Focused,
			Monitor: w.Monitor,
			Bounds: ui.Rect{
				X: w.Bounds.X,
				Y: w.Bounds.Y,
				W: w.Bounds.W,
				H: w.Bounds.H,
			},
		}
	}
	return out
}
