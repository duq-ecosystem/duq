package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/duq-ecosystem/cua"
	"github.com/duq-ecosystem/cua/browser"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/ui"
)

const maxCachedSnapshots = 32

var (
	_ nest.Browser       = (*Browser)(nil)
	_ browserTabsBackend = (*browser.Engine)(nil)
	_ browserPageBackend = (*browser.Engine)(nil)
)

type browserTabsBackend interface {
	Tabs(ctx context.Context) ([]browser.Tab, error)
	OpenTab(ctx context.Context, rawURL string) (browser.Tab, error)
	ActivateTab(ctx context.Context, tabID string) error
	CloseTab(ctx context.Context, tabID string) error
	EndSession(ctx context.Context)
}

type browserPageBackend interface {
	Snapshot(ctx context.Context, opts browser.SnapshotOptions) (cua.Snapshot, error)
	Act(ctx context.Context, tabID, snapshotID string, steps []browser.Action, vision bool, hooks browser.Hooks) (browser.ActResult, error)
	Close() error
}

// Browser drives headless Chromium on the nest host via github.com/duq-ecosystem/cua/browser.
type Browser struct {
	mu     sync.Mutex
	closed bool
	tabs   browserTabsBackend
	page   browserPageBackend
	snaps  snapshotCache
}

// NewBrowser returns a managed headless Browser using a profile directory inside dir.
func NewBrowser(dir Installation) *Browser {
	eng := browser.New(browser.Config{
		Mode:        browser.ModeManaged,
		BinaryPath:  findHostBrowserPath(exec.LookPath),
		UserDataDir: filepath.Join(string(dir), "browser-profile"),
		Headless:    true,
	})
	return newBrowserWithBackends(eng, eng)
}

func newBrowserWithBackends(tabs browserTabsBackend, page browserPageBackend) *Browser {
	return &Browser{
		tabs: tabs,
		page: page,
	}
}

// BrowserTabs lists, opens, activates, or closes browser tabs on the nest host.
func (b *Browser) BrowserTabs(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
	if req.EndSession {
		b.mu.Lock()
		tabs := b.tabs
		b.mu.Unlock()
		if tabs != nil {
			tabs.EndSession(ctx)
		}
		return nil, nil
	}
	tabs, _, err := b.backends()
	if err != nil {
		return nil, err
	}
	return runNestBrowserTabs(ctx, tabs, req)
}

func runNestBrowserTabs(ctx context.Context, tabs browserTabsBackend, req ui.TabsRequest) ([]ui.Tab, error) {
	switch req.Op {
	case "", ui.TabsList:
		list, err := tabs.Tabs(ctx)
		if err != nil {
			return nil, mapBrowserErr(err)
		}
		return toUITabs(list), nil
	case ui.TabsOpen:
		return browserOpenTab(ctx, tabs, req.URL)
	case ui.TabsActivate:
		if err := tabs.ActivateTab(ctx, req.TabID); err != nil {
			return nil, mapBrowserErr(err)
		}
	case ui.TabsClose:
		if err := tabs.CloseTab(ctx, req.TabID); err != nil {
			return nil, mapBrowserErr(err)
		}
	default:
		return nil, fmt.Errorf("unsupported browser tabs op %q", req.Op)
	}
	list, err := tabs.Tabs(ctx)
	if err != nil {
		return nil, mapBrowserErr(err)
	}
	return toUITabs(list), nil
}

// BrowserSnapshot captures the accessibility tree and optional JPEG frame of a browser tab.
func (b *Browser) BrowserSnapshot(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
	_, page, err := b.backends()
	if err != nil {
		return ui.Snapshot{}, err
	}
	snap, err := page.Snapshot(ctx, browser.SnapshotOptions{
		TabID:   req.TabID,
		Vision:  req.Vision,
		Marks:   req.Marks,
		MaxEdge: req.MaxEdge,
	})
	if err != nil {
		return ui.Snapshot{}, mapBrowserErr(err)
	}
	out := toUISnapshot(snap)
	b.snaps.store(out)
	return out, nil
}

// BrowserAct runs a batch of UI actions against a browser tab and returns the refreshed snapshot.
func (b *Browser) BrowserAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error) {
	_, page, err := b.backends()
	if err != nil {
		return ui.ActResult{}, err
	}
	steps, err := convertBrowserActions(req.Steps, req.SnapshotID, &b.snaps)
	if err != nil {
		return ui.ActResult{}, err
	}
	res, err := page.Act(ctx, req.TabID, req.SnapshotID, steps, req.Vision, browser.Hooks{})
	out := toUIBrowserActResult(res)
	b.snaps.store(out.Snapshot)
	if err != nil {
		return out, mapBrowserErr(err)
	}
	return out, nil
}

// Close shuts down the managed browser session; subsequent calls are no-ops.
func (b *Browser) Close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	b.tabs = nil
	page := b.page
	b.page = nil
	b.mu.Unlock()
	if page != nil {
		return page.Close()
	}
	return nil
}

func (b *Browser) backends() (browserTabsBackend, browserPageBackend, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, nil, errors.New("browser is closed")
	}
	if b.tabs == nil || b.page == nil {
		return nil, nil, errors.New("browser backend is nil")
	}
	return b.tabs, b.page, nil
}

func browserOpenTab(ctx context.Context, tabs browserTabsBackend, rawURL string) ([]ui.Tab, error) {
	opened, err := tabs.OpenTab(ctx, rawURL)
	if err != nil {
		return nil, mapBrowserErr(err)
	}
	list, err := tabs.Tabs(ctx)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return []ui.Tab{toUITab(opened)}, nil
	}
	out := toUITabs(list)
	if len(out) == 0 {
		return []ui.Tab{toUITab(opened)}, nil
	}
	return overlayOpenedTab(out, toUITab(opened)), nil
}

func overlayOpenedTab(tabs []ui.Tab, opened ui.Tab) []ui.Tab {
	opened.Active = true
	found := false
	for i := range tabs {
		if tabs[i].ID == opened.ID {
			tabs[i] = opened
			found = true
		} else {
			tabs[i].Active = false
		}
	}
	if !found && opened.ID != "" {
		tabs = append(tabs, opened)
	}
	return tabs
}

func mapBrowserErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("%w: %w", ui.ErrUnavailable, err)
	}
	return err
}

func toUITab(t browser.Tab) ui.Tab {
	return ui.Tab{
		ID:     t.ID,
		URL:    t.URL,
		Title:  t.Title,
		Active: t.Active,
	}
}

func toUITabs(raw []browser.Tab) []ui.Tab {
	if len(raw) == 0 {
		return nil
	}
	out := make([]ui.Tab, len(raw))
	for i, t := range raw {
		out[i] = toUITab(t)
	}
	return out
}

func toUISnapshot(s cua.Snapshot) ui.Snapshot {
	var elems []ui.Element
	if len(s.Elements) > 0 {
		elems = make([]ui.Element, len(s.Elements))
		for i, el := range s.Elements {
			elems[i] = ui.Element{
				Ref:    normalizeRef(el.Ref),
				Role:   el.Role,
				Name:   el.Name,
				Value:  el.Value,
				States: slices.Clone(el.States),
				Bounds: ui.Rect{
					X: el.Bounds.X,
					Y: el.Bounds.Y,
					W: el.Bounds.W,
					H: el.Bounds.H,
				},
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

func toUIBrowserActResult(r browser.ActResult) ui.ActResult {
	return ui.ActResult{
		Completed:       r.Completed,
		Interrupted:     r.Interrupted,
		InterruptReason: r.InterruptReason,
		EvalOutput:      r.EvalOutput,
		Snapshot:        toUISnapshot(r.Snapshot),
	}
}

func toUIScreenActResult(r cua.ActResult) ui.ActResult {
	return ui.ActResult{
		Completed:       r.Completed,
		Interrupted:     r.Interrupted,
		InterruptReason: r.InterruptReason,
		Snapshot:        toUISnapshot(r.Snapshot),
	}
}

func normalizeRef(ref string) string {
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" || strings.HasPrefix(trimmed, "@") {
		return trimmed
	}
	return "@" + trimmed
}

func stripRefPrefix(ref string) string {
	return strings.TrimPrefix(strings.TrimSpace(ref), "@")
}

type snapshotCache struct {
	mu       sync.Mutex
	latestID string
	order    []string
	byID     map[string]map[string]ui.Rect
}

func (c *snapshotCache) store(s ui.Snapshot) {
	if s.ID == "" {
		return
	}
	bounds := make(map[string]ui.Rect, len(s.Elements))
	for _, el := range s.Elements {
		if key := stripRefPrefix(el.Ref); key != "" {
			bounds[key] = el.Bounds
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byID == nil {
		c.byID = make(map[string]map[string]ui.Rect)
	}
	if _, exists := c.byID[s.ID]; !exists {
		c.order = append(c.order, s.ID)
	}
	c.byID[s.ID] = bounds
	c.latestID = s.ID
	for len(c.order) > maxCachedSnapshots {
		evict := c.order[0]
		c.order = c.order[1:]
		delete(c.byID, evict)
	}
}

func (c *snapshotCache) bounds(snapID, ref string) (ui.Rect, bool) {
	key := stripRefPrefix(ref)
	if key == "" {
		return ui.Rect{}, false
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	targetID := strings.TrimSpace(snapID)
	if targetID == "" {
		targetID = c.latestID
	}
	if targetID == "" {
		return ui.Rect{}, false
	}
	r, ok := c.byID[targetID][key]
	return r, ok
}

func convertBrowserActions(steps []ui.Action, snapID string, cache *snapshotCache) ([]browser.Action, error) {
	out := make([]browser.Action, len(steps))
	for i, act := range steps {
		mapped, err := convertBrowserAction(act, snapID, cache)
		if err != nil {
			return nil, fmt.Errorf("step %d: %w", i, err)
		}
		out[i] = mapped
	}
	return out, nil
}

func convertBrowserAction(act ui.Action, snapID string, cache *snapshotCache) (browser.Action, error) {
	if !act.Kind.Valid() {
		return browser.Action{}, fmt.Errorf("unsupported browser action kind %q", act.Kind)
	}
	toRef, toX, toY, err := resolveDragTarget(act, snapID, cache)
	if err != nil {
		return browser.Action{}, err
	}
	return browser.Action{
		Kind:      browser.ActionKind(act.Kind),
		Ref:       act.Ref,
		X:         act.X,
		Y:         act.Y,
		ToRef:     toRef,
		ToX:       toX,
		ToY:       toY,
		Text:      act.Text,
		Key:       resolveActionKey(act),
		DeltaX:    act.DeltaX,
		DeltaY:    act.DeltaY,
		TimeoutMs: act.TimeoutMs,
	}, nil
}

func convertScreenActions(steps []ui.Action, snapID string, cache *snapshotCache) ([]cua.Action, error) {
	out := make([]cua.Action, len(steps))
	for i, act := range steps {
		mapped, err := convertScreenAction(act, snapID, cache)
		if err != nil {
			return nil, fmt.Errorf("step %d: %w", i, err)
		}
		out[i] = mapped
	}
	return out, nil
}

func convertScreenAction(act ui.Action, snapID string, cache *snapshotCache) (cua.Action, error) {
	if !act.Kind.ValidScreen() {
		return cua.Action{}, fmt.Errorf("unsupported desktop action kind %q", act.Kind)
	}
	toRef, toX, toY, err := resolveDragTarget(act, snapID, cache)
	if err != nil {
		return cua.Action{}, err
	}
	return cua.Action{
		Kind:      cua.ActionKind(act.Kind),
		Ref:       act.Ref,
		X:         act.X,
		Y:         act.Y,
		ToRef:     toRef,
		ToX:       toX,
		ToY:       toY,
		Text:      act.Text,
		Key:       resolveActionKey(act),
		DeltaX:    act.DeltaX,
		DeltaY:    act.DeltaY,
		TimeoutMs: act.TimeoutMs,
	}, nil
}

func resolveDragTarget(act ui.Action, snapID string, cache *snapshotCache) (string, int, int, error) {
	if act.Kind == ui.ActionDrag && strings.TrimSpace(act.ToRef) != "" && !act.HasToXY && act.ToX == 0 && act.ToY == 0 {
		bounds, ok := cache.bounds(snapID, act.ToRef)
		if !ok {
			return "", 0, 0, fmt.Errorf("unknown drag target ref %q", act.ToRef)
		}
		return strings.TrimSpace(act.ToRef), bounds.X + bounds.W/2, bounds.Y + bounds.H/2, nil
	}
	return "", act.ToX, act.ToY, nil
}

func resolveActionKey(act ui.Action) string {
	baseKey := act.Key
	if len(act.Modifiers) > 0 && strings.TrimSpace(baseKey) == "" && act.Kind == ui.ActionPress {
		baseKey = act.Text
	}
	return formatActionKey(act.Modifiers, baseKey)
}

func formatActionKey(modifiers []string, key string) string {
	trimmedKey := strings.TrimSpace(key)
	if len(modifiers) == 0 || trimmedKey == "" {
		return key
	}
	parts := make([]string, 0, len(modifiers)+1)
	for _, raw := range modifiers {
		if norm := normalizeModifier(raw); norm != "" {
			parts = append(parts, norm)
		}
	}
	if len(parts) == 0 {
		return key
	}
	parts = append(parts, trimmedKey)
	return strings.Join(parts, "+")
}

func normalizeModifier(raw string) string {
	trimmed := strings.TrimSpace(raw)
	switch strings.ToLower(trimmed) {
	case "":
		return ""
	case "ctrl", "control":
		return "Ctrl"
	case "cmd", "command", "meta", "super":
		return "Meta"
	case "alt", "option":
		return "Alt"
	case "shift":
		return "Shift"
	default:
		return trimmed
	}
}
