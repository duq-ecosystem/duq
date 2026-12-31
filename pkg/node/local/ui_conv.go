package local

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/duq-ecosystem/cua"
	"github.com/duq-ecosystem/cua/browser"
	"github.com/duq-ecosystem/cua/desktop"

	"github.com/duq-ecosystem/duq/internal/node/host"
	"github.com/duq-ecosystem/duq/internal/ui"
)

const maxCachedUISnapshots = 32

type snapshotCache struct {
	mu       sync.Mutex
	latestID string
	order    []string
	snaps    map[string]map[string]cua.Rect
}

func newSnapshotCache() *snapshotCache {
	return &snapshotCache{
		snaps: make(map[string]map[string]cua.Rect),
	}
}

func (c *snapshotCache) record(snap cua.Snapshot) {
	id := strings.TrimSpace(snap.ID)
	if c == nil || id == "" {
		return
	}
	elems := make(map[string]cua.Rect, len(snap.Elements))
	for _, el := range snap.Elements {
		if ref := normalizeRef(el.Ref); ref != "" {
			elems[ref] = el.Bounds
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.snaps[id]; !exists {
		c.order = append(c.order, id)
	}
	c.snaps[id] = elems
	c.latestID = id
	for len(c.order) > maxCachedUISnapshots {
		oldest := c.order[0]
		c.order = c.order[1:]
		delete(c.snaps, oldest)
	}
}

func (c *snapshotCache) lookupBounds(snapshotID, ref string) (cua.Rect, bool) {
	norm := normalizeRef(ref)
	if c == nil || norm == "" {
		return cua.Rect{}, false
	}

	c.mu.Lock()
	sid := strings.TrimSpace(snapshotID)
	if sid == "" {
		sid = c.latestID
	}
	elems := c.snaps[sid]
	c.mu.Unlock()

	if len(elems) == 0 {
		return cua.Rect{}, false
	}
	bounds, ok := elems[norm]
	return bounds, ok
}

func normalizeRef(ref string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ref), "@"))
}

func formatSnapRef(ref string) string {
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" || strings.HasPrefix(trimmed, "@") {
		return trimmed
	}
	return "@" + trimmed
}

func toUIRect(r cua.Rect) ui.Rect {
	return ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
}

func toCUARectPtr(r *ui.Rect) *cua.Rect {
	if r == nil {
		return nil
	}
	return &cua.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
}

func toHudRect(r *cua.Rect) *host.HudRect {
	if r == nil {
		return nil
	}
	return &host.HudRect{X: r.X, Y: r.Y, W: r.W, H: r.H}
}

func toUISnapshot(s cua.Snapshot) ui.Snapshot {
	var elems []ui.Element
	if len(s.Elements) > 0 {
		elems = make([]ui.Element, len(s.Elements))
		for i, el := range s.Elements {
			elems[i] = ui.Element{
				Ref:    formatSnapRef(el.Ref),
				Role:   el.Role,
				Name:   el.Name,
				Value:  el.Value,
				States: slices.Clone(el.States),
				Bounds: toUIRect(el.Bounds),
			}
		}
	}
	return ui.Snapshot{
		ID:       s.ID,
		URL:      s.URL,
		Title:    s.Title,
		Elements: elems,
		JPEG:     bytes.Clone(s.JPEG),
		Width:    s.Width,
		Height:   s.Height,
	}
}

func toUITab(t browser.Tab) ui.Tab {
	return ui.Tab{
		ID:     t.ID,
		URL:    t.URL,
		Title:  t.Title,
		Active: t.Active,
	}
}

func toUITabs(tabs []browser.Tab) []ui.Tab {
	if len(tabs) == 0 {
		return nil
	}
	out := make([]ui.Tab, len(tabs))
	for i, t := range tabs {
		out[i] = toUITab(t)
	}
	return out
}

func toUIWindows(wins []desktop.Window) []ui.Window {
	if len(wins) == 0 {
		return nil
	}
	out := make([]ui.Window, len(wins))
	for i, w := range wins {
		out[i] = ui.Window{
			ID:      w.ID,
			Title:   w.Title,
			App:     w.App,
			Focused: w.Focused,
			Bounds:  toUIRect(w.Bounds),
			Monitor: w.Monitor,
		}
	}
	return out
}

func toUIBrowserActResult(res browser.ActResult, cache *snapshotCache) ui.ActResult {
	cache.record(res.Snapshot)
	return ui.ActResult{
		Completed:       res.Completed,
		Interrupted:     res.Interrupted,
		InterruptReason: res.InterruptReason,
		EvalOutput:      res.EvalOutput,
		Snapshot:        toUISnapshot(res.Snapshot),
	}
}

func toUIDesktopActResult(res cua.ActResult, cache *snapshotCache) ui.ActResult {
	cache.record(res.Snapshot)
	return ui.ActResult{
		Completed:       res.Completed,
		Interrupted:     res.Interrupted,
		InterruptReason: res.InterruptReason,
		Snapshot:        toUISnapshot(res.Snapshot),
	}
}

func normalizeModifier(mod string) string {
	trimmed := strings.TrimSpace(mod)
	switch strings.ToLower(trimmed) {
	case "ctrl", "control":
		return "Ctrl"
	case "alt", "option":
		return "Alt"
	case "shift":
		return "Shift"
	case "meta", "cmd", "command", "super":
		return "Meta"
	default:
		return trimmed
	}
}

func joinKeyChord(mods []string, key string) string {
	parts := make([]string, 0, len(mods)+1)
	for _, m := range mods {
		if norm := normalizeModifier(m); norm != "" {
			parts = append(parts, norm)
		}
	}
	parts = append(parts, key)
	return strings.Join(parts, "+")
}

func resolveStepFields(act ui.Action, snapshotID string, cache *snapshotCache) (key, toRef string, toX, toY int, err error) {
	key = strings.TrimSpace(act.Key)
	if len(act.Modifiers) > 0 {
		baseKey := key
		if baseKey == "" && act.Kind == ui.ActionPress {
			baseKey = strings.TrimSpace(act.Text)
		}
		if baseKey != "" {
			key = joinKeyChord(act.Modifiers, baseKey)
		}
	}

	toX, toY = act.ToX, act.ToY
	if act.Kind == ui.ActionDrag && strings.TrimSpace(act.ToRef) != "" && !act.HasToXY && toX == 0 && toY == 0 {
		bounds, ok := cache.lookupBounds(snapshotID, act.ToRef)
		if !ok {
			return "", "", 0, 0, fmt.Errorf("unknown drag target ref %q", act.ToRef)
		}
		toRef = strings.TrimSpace(act.ToRef)
		toX = bounds.X + bounds.W/2
		toY = bounds.Y + bounds.H/2
	}
	return key, toRef, toX, toY, nil
}

func toBrowserAction(act ui.Action, snapshotID string, cache *snapshotCache) (browser.Action, error) {
	if !act.Kind.Valid() {
		return browser.Action{}, fmt.Errorf("unsupported browser action kind %q", act.Kind)
	}
	key, toRef, toX, toY, err := resolveStepFields(act, snapshotID, cache)
	if err != nil {
		return browser.Action{}, err
	}
	return browser.Action{
		Kind:      browser.ActionKind(act.Kind),
		Ref:       strings.TrimSpace(act.Ref),
		X:         act.X,
		Y:         act.Y,
		ToRef:     toRef,
		ToX:       toX,
		ToY:       toY,
		Text:      act.Text,
		Key:       key,
		DeltaX:    act.DeltaX,
		DeltaY:    act.DeltaY,
		TimeoutMs: act.TimeoutMs,
	}, nil
}

func toBrowserSteps(steps []ui.Action, snapshotID string, cache *snapshotCache) ([]browser.Action, error) {
	out := make([]browser.Action, 0, len(steps))
	for i, step := range steps {
		converted, err := toBrowserAction(step, snapshotID, cache)
		if err != nil {
			return nil, fmt.Errorf("step %d: %w", i, err)
		}
		out = append(out, converted)
	}
	return out, nil
}

func toDesktopAction(act ui.Action, snapshotID string, cache *snapshotCache) (cua.Action, error) {
	if !act.Kind.ValidScreen() {
		return cua.Action{}, fmt.Errorf("unsupported desktop action kind %q", act.Kind)
	}
	key, toRef, toX, toY, err := resolveStepFields(act, snapshotID, cache)
	if err != nil {
		return cua.Action{}, err
	}
	return cua.Action{
		Kind:      cua.ActionKind(act.Kind),
		Ref:       strings.TrimSpace(act.Ref),
		X:         act.X,
		Y:         act.Y,
		ToRef:     toRef,
		ToX:       toX,
		ToY:       toY,
		Text:      act.Text,
		Key:       key,
		DeltaX:    act.DeltaX,
		DeltaY:    act.DeltaY,
		TimeoutMs: act.TimeoutMs,
	}, nil
}

func toDesktopSteps(steps []ui.Action, snapshotID string, cache *snapshotCache) ([]cua.Action, error) {
	out := make([]cua.Action, 0, len(steps))
	for i, step := range steps {
		converted, err := toDesktopAction(step, snapshotID, cache)
		if err != nil {
			return nil, fmt.Errorf("step %d: %w", i, err)
		}
		out = append(out, converted)
	}
	return out, nil
}

func executeTabsOp(ctx context.Context, backend *browserBackend, req ui.TabsRequest) ([]ui.Tab, error) {
	op := req.Op
	if op == "" {
		op = ui.TabsList
	}
	switch op {
	case ui.TabsList:
		tabs, err := backend.tabs(ctx)
		if err != nil {
			return nil, err
		}
		return toUITabs(tabs), nil
	case ui.TabsOpen:
		return openAndListTabs(ctx, backend, req.URL)
	case ui.TabsActivate:
		if err := backend.activateTab(ctx, req.TabID); err != nil {
			return nil, err
		}
		tabs, err := backend.tabs(ctx)
		if err != nil {
			return nil, err
		}
		return toUITabs(tabs), nil
	case ui.TabsClose:
		if err := backend.closeTab(ctx, req.TabID); err != nil {
			return nil, err
		}
		tabs, err := backend.tabs(ctx)
		if err != nil {
			return nil, err
		}
		return toUITabs(tabs), nil
	default:
		return nil, fmt.Errorf("unsupported browser tabs operation %q", req.Op)
	}
}

func openAndListTabs(ctx context.Context, backend *browserBackend, rawURL string) ([]ui.Tab, error) {
	opened, err := backend.openTab(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	openedUI := toUITab(opened)
	openedUI.Active = true
	tabs, err := backend.tabs(ctx)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return []ui.Tab{openedUI}, nil
	}
	if len(tabs) == 0 {
		return []ui.Tab{openedUI}, nil
	}

	out := make([]ui.Tab, 0, len(tabs)+1)
	found := false
	for _, t := range tabs {
		uiTab := toUITab(t)
		if t.ID == opened.ID {
			found = true
			uiTab.URL = opened.URL
			uiTab.Title = opened.Title
			uiTab.Active = true
		} else {
			uiTab.Active = false
		}
		out = append(out, uiTab)
	}
	if !found && openedUI.ID != "" {
		out = append(out, openedUI)
	}
	return out, nil
}
