package local

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/duq-ecosystem/cua"
	"github.com/duq-ecosystem/cua/desktop"

	"github.com/duq-ecosystem/duq/internal/node/host"
	"github.com/duq-ecosystem/duq/internal/ui"
)

// Screen implements node.ScreenRunner backed by cua/desktop and optional Duck HUD shared-control tracking.
type Screen struct {
	open  func() (desktop.Driver, error)
	hud   *host.HudServer
	cache *snapshotCache

	mu     sync.Mutex
	closed bool
	drv    desktop.Driver
}

// NewScreen returns a Screen runner that lazily opens cua/desktop using stateDir, env, and optional hud.
func NewScreen(stateDir string, env func(string) (string, bool), hud *host.HudServer) *Screen {
	if env == nil {
		env = func(string) (string, bool) { return "", false }
	}
	return newScreenWithOpen(func() (desktop.Driver, error) {
		return desktop.Open(stateDir, env)
	}, hud)
}

func newScreenWithOpen(open func() (desktop.Driver, error), hud *host.HudServer) *Screen {
	return &Screen{
		open:  open,
		hud:   hud,
		cache: newSnapshotCache(),
	}
}

// ScreenWindows lists open desktop windows, optionally focusing FocusWindowID, closing CloseWindowIDs, or ending the screen UI session.
func (s *Screen) ScreenWindows(ctx context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
	if len(req.CloseWindowIDs) > 0 {
		if drv := s.currentDriver(); drv != nil {
			req.CloseWindows(ctx, drv.CloseWindow)
		}
	}
	if req.EndSession {
		if s.hud != nil {
			s.hud.EndActSession(ctx, host.ActDomainScreen)
		}
		return nil, nil
	}
	drv, err := s.ensureDriver()
	if err != nil {
		return nil, err
	}
	if focusID := strings.TrimSpace(req.FocusWindowID); focusID != "" {
		if err := s.focusWindowWithHud(ctx, drv, focusID); err != nil {
			return nil, err
		}
	} else if s.hud != nil {
		s.hud.TouchActSession(ctx, host.ActDomainScreen, "Inspect open windows")
	}
	wins, err := drv.Windows(ctx)
	if err != nil {
		return nil, mapScreenErr(err)
	}
	return toUIWindows(wins), nil
}

func (s *Screen) currentDriver() desktop.Driver {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.drv
}

func (s *Screen) focusWindowWithHud(ctx context.Context, drv desktop.Driver, focusID string) error {
	h := s.beginFocusStep(ctx, "Focus window "+focusID)
	defer h()
	return mapScreenErr(drv.FocusWindow(ctx, focusID))
}

// ScreenSnapshot captures the OS accessibility tree and optional Set-of-Marks or cropped JPEG frame.
func (s *Screen) ScreenSnapshot(ctx context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
	drv, err := s.ensureDriver()
	if err != nil {
		return ui.Snapshot{}, err
	}
	end := s.beginBriefStep(ctx, "Capture screen snapshot")
	defer end()
	snap, err := drv.Snapshot(ctx, desktop.SnapshotOptions{
		WindowID: req.WindowID,
		Vision:   req.Vision,
		Marks:    req.Marks,
		Crop:     toCUARectPtr(req.Crop),
		MaxEdge:  req.MaxEdge,
	})
	if err != nil {
		return ui.Snapshot{}, mapScreenErr(err)
	}
	s.cache.record(snap)
	return toUISnapshot(snap), nil
}

func (s *Screen) beginFocusStep(ctx context.Context, step string) func() {
	if s.hud == nil {
		return func() {}
	}
	h := s.hud.BeginActHandle(ctx, host.ActDomainScreen)
	h.Step(step, nil)
	return h.End
}

func (s *Screen) beginBriefStep(ctx context.Context, step string) func() {
	if s.hud == nil {
		return func() {}
	}
	return s.hud.BeginBriefStep(ctx, host.ActDomainScreen, step)
}

// ScreenAct executes a batch of desktop GUI actions with Duck HUD step highlights and human takeover detection.
func (s *Screen) ScreenAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	drv, err := s.ensureDriver()
	if err != nil {
		return ui.ActResult{}, err
	}
	steps, err := toDesktopSteps(req.Steps, req.SnapshotID, s.cache)
	if err != nil {
		return ui.ActResult{}, err
	}
	if winID := strings.TrimSpace(req.WindowID); winID != "" {
		if err := drv.FocusWindow(ctx, winID); err != nil {
			return ui.ActResult{}, mapScreenErr(err)
		}
	}

	hooks, noteInterrupt, end := s.buildScreenHooks(ctx, steps)
	defer end()

	res, actErr := drv.Act(ctx, req.SnapshotID, steps, req.Vision, hooks)
	if res.Interrupted && res.InterruptReason != "" {
		noteInterrupt(res.InterruptReason)
	}
	return toUIDesktopActResult(res, s.cache), mapScreenErr(actErr)
}

// Close shuts down the underlying desktop driver and rejects subsequent operations.
func (s *Screen) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	drv := s.drv
	s.drv = nil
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
	if s.drv != nil {
		return s.drv, nil
	}
	if s.open == nil {
		return nil, fmt.Errorf("%w: desktop opener is nil", ui.ErrUnavailable)
	}
	drv, err := s.open()
	if err != nil {
		return nil, mapScreenErr(err)
	}
	if drv == nil {
		return nil, fmt.Errorf("%w: desktop driver is nil", ui.ErrUnavailable)
	}
	s.drv = drv
	return drv, nil
}

func (s *Screen) buildScreenHooks(ctx context.Context, steps []cua.Action) (cua.Hooks, func(string), func()) {
	if s.hud == nil {
		return cua.Hooks{}, func(string) {}, func() {}
	}
	h := s.hud.BeginActHandle(ctx, host.ActDomainScreen)
	total := len(steps)
	hooks := cua.Hooks{
		OnStep: func(idx int, act cua.Action, bounds *cua.Rect) {
			label := fmt.Sprintf("Step %d/%d: %s", idx+1, total, formatStepLabel(act))
			h.Step(label, toHudRect(bounds))
		},
		OnPause:         h.Pause,
		ShouldInterrupt: h.ShouldInterrupt,
	}
	return hooks, h.NoteInterrupt, h.End
}

func agentCursorTarget(act cua.Action, bounds *cua.Rect) (int, int, bool) {
	switch act.Kind {
	case cua.ActDrag:
		return act.ToX, act.ToY, true
	case cua.ActClick, cua.ActDoubleClick, cua.ActRightClick, cua.ActHover:
		x, y := resolvePoint(act, bounds)
		return x, y, true
	case cua.ActScroll, cua.ActFill, cua.ActType, cua.ActPress, cua.ActSelect:
		if strings.TrimSpace(act.Ref) == "" && act.X == 0 && act.Y == 0 {
			return 0, 0, false
		}
		x, y := resolvePoint(act, bounds)
		return x, y, true
	case cua.ActWaitSettle, cua.ActWait:
		return 0, 0, false
	default:
		return 0, 0, false
	}
}

func resolvePoint(act cua.Action, bounds *cua.Rect) (int, int) {
	if bounds != nil {
		return bounds.X + bounds.W/2, bounds.Y + bounds.H/2
	}
	return act.X, act.Y
}

func formatStepLabel(act cua.Action) string {
	if ref := strings.TrimSpace(act.Ref); ref != "" {
		return fmt.Sprintf("%s %s", act.Kind, formatSnapRef(ref))
	}
	if act.Kind == cua.ActPress && strings.TrimSpace(act.Key) != "" {
		return "press " + strings.TrimSpace(act.Key)
	}
	if act.Kind == cua.ActDrag {
		return fmt.Sprintf("drag (%d,%d)->(%d,%d)", act.X, act.Y, act.ToX, act.ToY)
	}
	if (act.Kind == cua.ActWaitSettle || act.Kind == cua.ActWait) && act.TimeoutMs > 0 {
		return fmt.Sprintf("%s %dms", act.Kind, act.TimeoutMs)
	}
	if act.X != 0 || act.Y != 0 {
		return fmt.Sprintf("%s (%d,%d)", act.Kind, act.X, act.Y)
	}
	return string(act.Kind)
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
