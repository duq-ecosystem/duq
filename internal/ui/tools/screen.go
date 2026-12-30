package tools

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/ui"
)

type screenWindowsArgs struct {
	Target        string `json:"target,omitempty" jsonschema:"Target host: omit or \"nest\" for server, or a paired node slug or UUID"`
	FocusWindowID string `json:"focus_window_id,omitempty" jsonschema:"Optional window ID to focus before listing"`
}

type cropRectArg struct {
	X int `json:"x" jsonschema:"Left X coordinate in screen pixels"`
	Y int `json:"y" jsonschema:"Top Y coordinate in screen pixels"`
	W int `json:"w" jsonschema:"Crop width in pixels (must be positive)"`
	H int `json:"h" jsonschema:"Crop height in pixels (must be positive)"`
}

type screenSnapshotArgs struct {
	Target   string       `json:"target,omitempty" jsonschema:"Target host: omit or \"nest\" for server, or a paired node slug or UUID"`
	WindowID string       `json:"window_id,omitempty" jsonschema:"Optional window ID to capture"`
	Vision   bool         `json:"vision,omitempty" jsonschema:"Include a JPEG screenshot alongside the accessibility tree"`
	Marks    *bool        `json:"marks,omitempty" jsonschema:"Overlay Set-of-Marks labels on screenshot (defaults to vision value)"`
	Crop     *cropRectArg `json:"crop,omitempty" jsonschema:"Optional crop rectangle {x, y, w, h}"`
	MaxEdge  int          `json:"max_edge,omitempty" jsonschema:"Optional maximum image edge in pixels (non-negative)"`
}

type screenActArgs struct {
	Target     string                `json:"target,omitempty" jsonschema:"Target host: omit or \"nest\" for server, or a paired node slug or UUID"`
	WindowID   string                `json:"window_id,omitempty" jsonschema:"Optional window ID to target"`
	SnapshotID string                `json:"snapshot_id,omitempty" jsonschema:"Optional snapshot ID from a prior screen_snapshot"`
	Steps      []screenActionStepArg `json:"steps" jsonschema:"Ordered batch of desktop UI interaction steps to execute"`
	Vision     bool                  `json:"vision,omitempty" jsonschema:"Include a post-action JPEG screenshot"`
	Marks      *bool                 `json:"marks,omitempty" jsonschema:"Overlay Set-of-Marks labels on post-action screenshot (defaults to vision value)"`
	MaxEdge    int                   `json:"max_edge,omitempty" jsonschema:"Optional maximum image edge in pixels (non-negative)"`
}

const defaultScreenSettleMs = 220

func screenWindowsTool(cfg Config, schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "screen_windows",
		Description: "List open desktop windows (and optionally focus a window) on the server nest or a paired node.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, reason, err := decodeArgs[screenWindowsArgs](schema, raw)
			if err != nil {
				return tools.Result{}, err
			}
			if reason != "" {
				return failResult(reason)
			}
			req := ui.WindowsRequest{
				RequestID:     "screen_windows:" + rand.Text(),
				FocusWindowID: args.FocusWindowID,
			}
			windows, failReason := callScreen(ctx, cfg, args.Target,
				func(s nest.Screen) ([]ui.Window, error) { return s.ScreenWindows(ctx, req) },
				func(s nodes.Screen, name nodes.Name) ([]ui.Window, error) { return s.ScreenWindows(ctx, name, req) },
			)
			if failReason != "" {
				return failResult(failReason)
			}
			observeWindows(ctx, windows)
			return tools.Result{Content: formatWindows(windows)}, nil
		},
	}
}

func screenSnapshotTool(cfg Config, schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "screen_snapshot",
		Description: "Capture the desktop OS accessibility tree and optional Set-of-Marks or cropped JPEG screenshot on the server nest or a paired node.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, reason, err := decodeArgs[screenSnapshotArgs](schema, raw)
			if err != nil {
				return tools.Result{}, err
			}
			if reason != "" {
				return failResult(reason)
			}
			if reason := validateScreenSnapshotArgs(args); reason != "" {
				return failResult(reason)
			}
			var crop *ui.Rect
			if args.Crop != nil {
				crop = &ui.Rect{X: args.Crop.X, Y: args.Crop.Y, W: args.Crop.W, H: args.Crop.H}
			}
			req := ui.ScreenSnapshotRequest{
				RequestID: "screen_snapshot:" + rand.Text(),
				WindowID:  args.WindowID,
				Vision:    args.Vision,
				Marks:     resolveMarks(args.Vision, args.Marks),
				Crop:      crop,
				MaxEdge:   args.MaxEdge,
			}
			snap, failReason := callScreen(ctx, cfg, args.Target,
				func(s nest.Screen) (ui.Snapshot, error) { return s.ScreenSnapshot(ctx, req) },
				func(s nodes.Screen, name nodes.Name) (ui.Snapshot, error) { return s.ScreenSnapshot(ctx, name, req) },
			)
			if failReason != "" {
				return failResult(failReason)
			}
			observeSnapshot(ctx, snap)
			return snapshotResult(snap), nil
		},
	}
}

func screenActTool(cfg Config, schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "screen_act",
		Description: "Execute an ordered batch of desktop GUI interaction steps locally on the server nest or a paired node and return the updated snapshot.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, reason, err := decodeArgs[screenActArgs](schema, raw)
			if err != nil {
				return tools.Result{}, err
			}
			if reason != "" {
				return failResult(reason)
			}
			if args.MaxEdge < 0 {
				return failResult("max_edge must be non-negative")
			}
			steps, reason := convertScreenSteps(args.Steps)
			if reason != "" {
				return failResult(reason)
			}
			execSteps, userCount := withImplicitSettle(steps)
			req := ui.ActRequest{
				RequestID:  "screen_act:" + rand.Text(),
				WindowID:   args.WindowID,
				SnapshotID: args.SnapshotID,
				Steps:      execSteps,
				Vision:     args.Vision,
				Marks:      resolveMarks(args.Vision, args.Marks),
				MaxEdge:    args.MaxEdge,
			}
			res, failReason := callScreen(ctx, cfg, args.Target,
				func(s nest.Screen) (ui.ActResult, error) { return s.ScreenAct(ctx, req) },
				func(s nodes.Screen, name nodes.Name) (ui.ActResult, error) { return s.ScreenAct(ctx, name, req) },
			)
			if failReason != "" {
				return failResult(failReason)
			}
			res.Completed = min(res.Completed, userCount)
			observeAct(ctx, res)
			return actResult(res), nil
		},
	}
}

func withImplicitSettle(steps []ui.Action) ([]ui.Action, int) {
	userCount := len(steps)
	if !needsPostInputSettle(steps) {
		return steps, userCount
	}
	settled := append(slices.Clone(steps), ui.Action{Kind: ui.ActionWaitSettle, TimeoutMs: defaultScreenSettleMs})
	return settled, userCount
}

func needsPostInputSettle(steps []ui.Action) bool {
	if len(steps) == 0 {
		return false
	}
	last := steps[len(steps)-1].Kind
	return last != ui.ActionWait && last != ui.ActionWaitSettle && last != ui.ActionHover
}

func validateScreenSnapshotArgs(args screenSnapshotArgs) string {
	if args.Crop != nil && (args.Crop.W <= 0 || args.Crop.H <= 0) {
		return "crop w and h must be positive"
	}
	if args.MaxEdge < 0 {
		return "max_edge must be non-negative"
	}
	return ""
}

func formatWindows(windows []ui.Window) string {
	if len(windows) == 0 {
		return "no open desktop windows"
	}
	lines := make([]string, 0, len(windows))
	for _, w := range windows {
		lines = append(lines, fmt.Sprintf("id=%s focused=%t app=%q title=%q monitor=%d bounds=(%d,%d %dx%d)",
			w.ID, w.Focused, w.App, w.Title, w.Monitor, w.Bounds.X, w.Bounds.Y, w.Bounds.W, w.Bounds.H))
	}
	return strings.Join(lines, "\n")
}
