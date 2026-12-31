// Package tools provides the built-in browser and desktop screen tools backed by nest and nodes.
package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
	"github.com/duq-ecosystem/duq/internal/ui"
)

// Config wires the built-in browser and screen tools to the server nest, paired client nodes, and CheapEngine.
type Config struct {
	NestBrowser  nest.Browser
	NodesBrowser nodes.Browser
	NestScreen   nest.Screen
	NodesScreen  nodes.Screen
	NestExec     nest.Nest
	NodesExec    nodes.DeviceActions
	// ResolveNode resolves a paired node slug or UUID to its validated nodes.Name; when nil, nodes.ParseName is used.
	ResolveNode func(ctx context.Context, target string) (nodes.Name, error)
	// CheapEngine runs delegated multi-step UI tasks (ui_task) at the cheap model level (A-11, A-22).
	CheapEngine engine.Engine
	// CheapFits reports whether a request fits within CheapEngine's context bound; optional.
	CheapFits func(engine.Request) bool
	// WrapTool optionally wraps each inner UI tool (browser_*, screen_*, host_exec) built for ui_task.
	WrapTool func(tools.Tool) tools.Tool
	// TagStep optionally annotates the context before each CheapEngine.Step call inside ui_task (including fallback retry).
	TagStep func(ctx context.Context) context.Context
	// OnStep optionally records each executed ui_task sub-step with redacted, bounded argument and result summaries.
	OnStep func(ctx context.Context, action, argsSummary, resultSummary string, dur time.Duration, ok bool)
	// Log optionally receives warnings from best-effort ui_task session cleanup calls.
	Log *slog.Logger
}

type actionStepArg struct {
	Kind      string   `json:"kind" jsonschema:"Browser action primitive: click, double_click, right_click, hover, fill, type, press, select, scroll, drag, navigate, eval_js, wait (fixed pause for timeout_ms), or wait_settle (returns as soon as UI stabilizes up to timeout_ms)"`
	Ref       string   `json:"ref,omitempty" jsonschema:"Optional target element reference from snapshot (e.g. @e1)"`
	X         *int     `json:"x,omitempty" jsonschema:"Optional target X coordinate (must be paired with y)"`
	Y         *int     `json:"y,omitempty" jsonschema:"Optional target Y coordinate (must be paired with x)"`
	ToRef     string   `json:"to_ref,omitempty" jsonschema:"Optional drag destination element reference"`
	ToX       *int     `json:"to_x,omitempty" jsonschema:"Optional drag destination X coordinate (must be paired with to_y)"`
	ToY       *int     `json:"to_y,omitempty" jsonschema:"Optional drag destination Y coordinate (must be paired with to_x)"`
	Text      string   `json:"text,omitempty" jsonschema:"Text to fill/type, URL for navigate, JS for eval_js, or option for select"`
	Key       string   `json:"key,omitempty" jsonschema:"Key name for press actions (e.g. Enter, Tab, Escape)"`
	Modifiers []string `json:"modifiers,omitempty" jsonschema:"Optional modifier keys (e.g. Control, Shift, Alt, Meta)"`
	DeltaX    int      `json:"delta_x,omitempty" jsonschema:"Horizontal scroll delta in pixels"`
	DeltaY    int      `json:"delta_y,omitempty" jsonschema:"Vertical scroll delta in pixels"`
	TimeoutMs int      `json:"timeout_ms,omitempty" jsonschema:"Optional duration for wait or maximum settle timeout for wait_settle in milliseconds"`
}

type screenActionStepArg struct {
	Kind      string   `json:"kind" jsonschema:"Desktop GUI action primitive: click, double_click, right_click, hover, fill, type, press, select, scroll, drag, wait (fixed pause for timeout_ms), or wait_settle (returns as soon as UI stabilizes up to timeout_ms)"`
	Ref       string   `json:"ref,omitempty" jsonschema:"Optional target element reference from snapshot (e.g. @e1)"`
	X         *int     `json:"x,omitempty" jsonschema:"Optional target X coordinate (must be paired with y)"`
	Y         *int     `json:"y,omitempty" jsonschema:"Optional target Y coordinate (must be paired with x)"`
	ToRef     string   `json:"to_ref,omitempty" jsonschema:"Optional drag destination element reference"`
	ToX       *int     `json:"to_x,omitempty" jsonschema:"Optional drag destination X coordinate (must be paired with to_y)"`
	ToY       *int     `json:"to_y,omitempty" jsonschema:"Optional drag destination Y coordinate (must be paired with to_x)"`
	Text      string   `json:"text,omitempty" jsonschema:"Text to fill/type or option for select"`
	Key       string   `json:"key,omitempty" jsonschema:"Key name for press actions (e.g. Enter, Tab, Escape)"`
	Modifiers []string `json:"modifiers,omitempty" jsonschema:"Optional modifier keys (e.g. Control, Shift, Alt, Meta)"`
	DeltaX    int      `json:"delta_x,omitempty" jsonschema:"Horizontal scroll delta in pixels"`
	DeltaY    int      `json:"delta_y,omitempty" jsonschema:"Vertical scroll delta in pixels"`
	TimeoutMs int      `json:"timeout_ms,omitempty" jsonschema:"Optional duration for wait or maximum settle timeout for wait_settle in milliseconds"`
}

// BrowserTools returns the built-in browser_tabs, browser_snapshot, and browser_act tools (Consequences: false).
func BrowserTools(cfg Config) ([]tools.Tool, error) {
	if cfg.NestBrowser == nil && cfg.NodesBrowser == nil {
		return nil, errors.New("ui tools: nest and nodes browser ports are both nil")
	}
	tabsSchema, e1 := toolschema.For[browserTabsArgs]()
	snapSchema, e2 := toolschema.For[browserSnapshotArgs]()
	actSchema, e3 := toolschema.For[browserActArgs]()
	if err := errors.Join(e1, e2, e3); err != nil {
		return nil, err
	}
	return []tools.Tool{
		browserTabsTool(cfg, tabsSchema),
		browserSnapshotTool(cfg, snapSchema),
		browserActTool(cfg, actSchema),
	}, nil
}

// ScreenTools returns the built-in screen_windows, screen_snapshot, and screen_act tools (Consequences: false).
func ScreenTools(cfg Config) ([]tools.Tool, error) {
	if cfg.NestScreen == nil && cfg.NodesScreen == nil {
		return nil, errors.New("ui tools: nest and nodes screen ports are both nil")
	}
	windowsSchema, e1 := toolschema.For[screenWindowsArgs]()
	snapSchema, e2 := toolschema.For[screenSnapshotArgs]()
	actSchema, e3 := toolschema.For[screenActArgs]()
	if err := errors.Join(e1, e2, e3); err != nil {
		return nil, err
	}
	return []tools.Tool{
		screenWindowsTool(cfg, windowsSchema),
		screenSnapshotTool(cfg, snapSchema),
		screenActTool(cfg, actSchema),
	}, nil
}

func failResult(msg string) (tools.Result, error) {
	return tools.Result{Content: msg, IsError: true}, nil
}

func unmarshalJSON[T any](data json.RawMessage, dst *T) string {
	if err := json.Unmarshal(data, dst); err != nil {
		return err.Error()
	}
	return ""
}

func decodeArgs[T any](schema, raw json.RawMessage) (T, string, error) {
	var args T
	normalized := tools.Arguments(string(raw))
	reason, err := toolschema.Check(schema, normalized)
	if err != nil {
		return args, "", err
	}
	if reason != "" {
		return args, reason, nil
	}
	if reason := unmarshalJSON(normalized, &args); reason != "" {
		return args, reason, nil
	}
	return args, "", nil
}

type targetRoute struct {
	isNest bool
	node   nodes.Name
}

func resolveTarget(ctx context.Context, cfg Config, target string) (targetRoute, string) {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" || trimmed == "nest" {
		return targetRoute{isNest: true}, ""
	}
	resolve := cfg.ResolveNode
	if resolve == nil {
		resolve = func(_ context.Context, raw string) (nodes.Name, error) {
			return nodes.ParseName(raw)
		}
	}
	name, err := resolve(ctx, trimmed)
	if err != nil {
		return targetRoute{}, err.Error()
	}
	return targetRoute{node: name}, ""
}

func routeCall[Res any](
	ctx context.Context,
	cfg Config,
	target, capability string,
	onNest func() (Res, error),
	onNode func(nodes.Name) (Res, error),
) (Res, string) {
	var zero Res
	route, failReason := resolveTarget(ctx, cfg, target)
	if failReason != "" {
		return zero, failReason
	}
	if route.isNest {
		if onNest == nil {
			return zero, capability + " is not configured on nest"
		}
		res, err := onNest()
		if err != nil {
			return zero, err.Error()
		}
		return res, ""
	}
	if onNode == nil {
		return zero, capability + " is not configured for nodes"
	}
	res, err := onNode(route.node)
	if err != nil {
		return zero, err.Error()
	}
	return res, ""
}

func callBrowser[Res any](
	ctx context.Context,
	cfg Config,
	target string,
	onNest func(nest.Browser) (Res, error),
	onNode func(nodes.Browser, nodes.Name) (Res, error),
) (Res, string) {
	var nestFn func() (Res, error)
	if cfg.NestBrowser != nil {
		nestFn = func() (Res, error) { return onNest(cfg.NestBrowser) }
	}
	var nodeFn func(nodes.Name) (Res, error)
	if cfg.NodesBrowser != nil {
		nodeFn = func(name nodes.Name) (Res, error) { return onNode(cfg.NodesBrowser, name) }
	}
	return routeCall(ctx, cfg, target, "browser", nestFn, nodeFn)
}

func callScreen[Res any](
	ctx context.Context,
	cfg Config,
	target string,
	onNest func(nest.Screen) (Res, error),
	onNode func(nodes.Screen, nodes.Name) (Res, error),
) (Res, string) {
	var nestFn func() (Res, error)
	if cfg.NestScreen != nil {
		nestFn = func() (Res, error) { return onNest(cfg.NestScreen) }
	}
	var nodeFn func(nodes.Name) (Res, error)
	if cfg.NodesScreen != nil {
		nodeFn = func(name nodes.Name) (Res, error) { return onNode(cfg.NodesScreen, name) }
	}
	return routeCall(ctx, cfg, target, "screen", nestFn, nodeFn)
}

type observationKey struct{}

type uiObservation struct {
	hasSnapshot     bool
	snapshot        ui.Snapshot
	interrupted     bool
	interruptReason string
	hasOpenedTab    bool
	openedTab       ui.Tab
	activeTabID     string
	closedTabID     string
	focusedWindowID string
	windowIDs       []string
	openedWindowID  string
}

func withObservation(ctx context.Context, obs *uiObservation) context.Context {
	return context.WithValue(ctx, observationKey{}, obs)
}

func observeTabs(ctx context.Context, op ui.TabsOp, reqTabID string, tabs []ui.Tab) {
	obs, ok := ctx.Value(observationKey{}).(*uiObservation)
	if !ok || obs == nil {
		return
	}
	switch op {
	case ui.TabsOpen:
		if tab, ok := pickOpenedTab(tabs); ok {
			obs.hasOpenedTab = true
			obs.openedTab = tab
			obs.activeTabID = tab.ID
		}
	case ui.TabsActivate:
		obs.activeTabID = strings.TrimSpace(reqTabID)
	case ui.TabsClose:
		obs.closedTabID = strings.TrimSpace(reqTabID)
	case ui.TabsList:
	}
}

func observeWindows(ctx context.Context, windows []ui.Window) {
	obs, ok := ctx.Value(observationKey{}).(*uiObservation)
	if !ok || obs == nil {
		return
	}
	for _, w := range windows {
		if w.ID == "" {
			continue
		}
		obs.windowIDs = append(obs.windowIDs, w.ID)
		if w.Focused && obs.focusedWindowID == "" {
			obs.focusedWindowID = w.ID
		}
	}
}

func observeOpenedWindow(ctx context.Context, winID string) {
	if obs, ok := ctx.Value(observationKey{}).(*uiObservation); ok && obs != nil {
		obs.openedWindowID = winID
	}
}

func pickOpenedTab(tabs []ui.Tab) (ui.Tab, bool) {
	for i := len(tabs) - 1; i >= 0; i-- {
		if tabs[i].Active && tabs[i].ID != "" {
			return tabs[i], true
		}
	}
	if len(tabs) == 1 && tabs[0].ID != "" {
		return tabs[0], true
	}
	return ui.Tab{}, false
}

func observeSnapshot(ctx context.Context, snap ui.Snapshot) {
	obs, ok := ctx.Value(observationKey{}).(*uiObservation)
	if !ok || obs == nil {
		return
	}
	obs.hasSnapshot = hasSnapshotData(snap)
	obs.snapshot = snap
}

func observeAct(ctx context.Context, res ui.ActResult) {
	obs, ok := ctx.Value(observationKey{}).(*uiObservation)
	if !ok || obs == nil {
		return
	}
	obs.interrupted = res.Interrupted
	obs.interruptReason = res.InterruptReason
	if hasSnapshotData(res.Snapshot) {
		obs.hasSnapshot = true
		obs.snapshot = res.Snapshot
	}
}

func hasSnapshotData(snap ui.Snapshot) bool {
	return snap.ID != "" || snap.URL != "" || snap.Title != "" || len(snap.Elements) > 0 || len(snap.JPEG) > 0
}

func resolveMarks(vision bool, marks *bool) bool {
	if marks != nil {
		return *marks
	}
	return vision
}

func snapshotResult(snap ui.Snapshot) tools.Result {
	text := snap.Text()
	if text == "" {
		text = "(empty snapshot)"
	}
	res := tools.Result{Content: text}
	if len(snap.JPEG) > 0 {
		res.Blobs = []tools.Blob{{Name: "snapshot.jpg", MimeType: "image/jpeg", Data: snap.JPEG}}
	}
	return res
}

func actResult(res ui.ActResult) tools.Result {
	var b strings.Builder
	fmt.Fprintf(&b, "completed=%d interrupted=%t", res.Completed, res.Interrupted)
	if res.InterruptReason != "" {
		fmt.Fprintf(&b, " interrupt_reason=%q", res.InterruptReason)
	}
	if res.Error != "" {
		fmt.Fprintf(&b, " error=%q", res.Error)
	}
	if res.EvalOutput != "" {
		b.WriteString("\neval_output:\n")
		b.WriteString(res.EvalOutput)
	}
	if snapText := res.Snapshot.Text(); snapText != "" {
		b.WriteString("\nsnapshot:\n")
		b.WriteString(snapText)
	}
	out := tools.Result{Content: b.String(), IsError: res.Error != ""}
	if len(res.Snapshot.JPEG) > 0 {
		out.Blobs = []tools.Blob{{Name: "snapshot.jpg", MimeType: "image/jpeg", Data: res.Snapshot.JPEG}}
	}
	return out
}

func convertSteps(raw []actionStepArg) ([]ui.Action, string) {
	if len(raw) == 0 {
		return nil, "steps must contain at least one action"
	}
	steps := make([]ui.Action, 0, len(raw))
	for i, step := range raw {
		act, reason := convertStep(i, step)
		if reason != "" {
			return nil, reason
		}
		steps = append(steps, act)
	}
	return steps, ""
}

func convertScreenSteps(raw []screenActionStepArg) ([]ui.Action, string) {
	if len(raw) == 0 {
		return nil, "steps must contain at least one action"
	}
	steps := make([]ui.Action, 0, len(raw))
	for i, step := range raw {
		if !ui.ActionKind(step.Kind).ValidScreen() {
			return nil, fmt.Sprintf("step %d: invalid desktop action kind %q", i, step.Kind)
		}
		act, reason := convertStep(i, actionStepArg(step))
		if reason != "" {
			return nil, reason
		}
		steps = append(steps, act)
	}
	return steps, ""
}

func convertStep(index int, step actionStepArg) (ui.Action, string) {
	kind := ui.ActionKind(step.Kind)
	if !kind.Valid() {
		return ui.Action{}, fmt.Sprintf("step %d: invalid action kind %q", index, step.Kind)
	}
	if (step.X == nil) != (step.Y == nil) {
		return ui.Action{}, fmt.Sprintf("step %d: x and y must be provided together", index)
	}
	if (step.ToX == nil) != (step.ToY == nil) {
		return ui.Action{}, fmt.Sprintf("step %d: to_x and to_y must be provided together", index)
	}
	if step.TimeoutMs < 0 {
		return ui.Action{}, fmt.Sprintf("step %d: timeout_ms must be non-negative", index)
	}
	act := ui.Action{
		Kind:      kind,
		Ref:       step.Ref,
		ToRef:     step.ToRef,
		Text:      step.Text,
		Key:       step.Key,
		Modifiers: slices.Clone(step.Modifiers),
		DeltaX:    step.DeltaX,
		DeltaY:    step.DeltaY,
		TimeoutMs: step.TimeoutMs,
	}
	if step.X != nil {
		act.HasXY = true
		act.X = *step.X
		act.Y = *step.Y
	}
	if step.ToX != nil {
		act.HasToXY = true
		act.ToX = *step.ToX
		act.ToY = *step.ToY
	}
	return act, ""
}
