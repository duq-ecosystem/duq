package tools

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/ui"
)

type browserTabsArgs struct {
	Target string `json:"target,omitempty" jsonschema:"Target host: omit or \"nest\" for server, or a paired node slug or UUID"`
	Op     string `json:"op,omitempty" jsonschema:"Tab operation: list (default), open, activate, or close"`
	TabID  string `json:"tab_id,omitempty" jsonschema:"Tab ID (required when op is activate or close)"`
	URL    string `json:"url,omitempty" jsonschema:"URL to open (required when op is open)"`
}

type browserSnapshotArgs struct {
	Target  string `json:"target,omitempty" jsonschema:"Target host: omit or \"nest\" for server, or a paired node slug or UUID"`
	TabID   string `json:"tab_id,omitempty" jsonschema:"Optional tab ID (defaults to active tab)"`
	Vision  bool   `json:"vision,omitempty" jsonschema:"Include a JPEG screenshot alongside the accessibility tree"`
	Marks   *bool  `json:"marks,omitempty" jsonschema:"Overlay Set-of-Marks labels on screenshot (defaults to vision value)"`
	MaxEdge int    `json:"max_edge,omitempty" jsonschema:"Optional maximum image edge in pixels (non-negative)"`
}

type browserActArgs struct {
	Target     string          `json:"target,omitempty" jsonschema:"Target host: omit or \"nest\" for server, or a paired node slug or UUID"`
	TabID      string          `json:"tab_id,omitempty" jsonschema:"Optional tab ID (defaults to active tab)"`
	SnapshotID string          `json:"snapshot_id,omitempty" jsonschema:"Optional snapshot ID from a prior browser_snapshot"`
	Steps      []actionStepArg `json:"steps" jsonschema:"Ordered batch of browser interaction steps to execute"`
	Vision     bool            `json:"vision,omitempty" jsonschema:"Include a post-action JPEG screenshot"`
	Marks      *bool           `json:"marks,omitempty" jsonschema:"Overlay Set-of-Marks labels on post-action screenshot (defaults to vision value)"`
	MaxEdge    int             `json:"max_edge,omitempty" jsonschema:"Optional maximum image edge in pixels (non-negative)"`
}

func browserTabsTool(cfg Config, schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "browser_tabs",
		Description: "List, open, activate, or close browser tabs on the server nest or a paired node. Before finishing, close temporary tabs you opened solely for lookup unless the owner asked to leave them open or owner action is required.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, reason, err := decodeArgs[browserTabsArgs](schema, raw)
			if err != nil {
				return tools.Result{}, err
			}
			if reason != "" {
				return failResult(reason)
			}
			op, reason := validateTabsArgs(args)
			if reason != "" {
				return failResult(reason)
			}
			req := ui.TabsRequest{
				RequestID: "browser_tabs:" + rand.Text(),
				Op:        op,
				TabID:     args.TabID,
				URL:       args.URL,
			}
			tabs, failReason := callBrowser(ctx, cfg, args.Target,
				func(b nest.Browser) ([]ui.Tab, error) { return b.BrowserTabs(ctx, req) },
				func(b nodes.Browser, name nodes.Name) ([]ui.Tab, error) { return b.BrowserTabs(ctx, name, req) },
			)
			if failReason != "" {
				return failResult(failReason)
			}
			observeTabs(ctx, op, args.TabID, tabs)
			return tools.Result{Content: formatTabs(tabs)}, nil
		},
	}
}

func browserSnapshotTool(cfg Config, schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "browser_snapshot",
		Description: "Capture the accessibility tree and optional Set-of-Marks JPEG screenshot of a browser tab on the server nest or a paired node.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, reason, err := decodeArgs[browserSnapshotArgs](schema, raw)
			if err != nil {
				return tools.Result{}, err
			}
			if reason != "" {
				return failResult(reason)
			}
			if args.MaxEdge < 0 {
				return failResult("max_edge must be non-negative")
			}
			req := ui.BrowserSnapshotRequest{
				RequestID: "browser_snapshot:" + rand.Text(),
				TabID:     args.TabID,
				Vision:    args.Vision,
				Marks:     resolveMarks(args.Vision, args.Marks),
				MaxEdge:   args.MaxEdge,
			}
			snap, failReason := callBrowser(ctx, cfg, args.Target,
				func(b nest.Browser) (ui.Snapshot, error) { return b.BrowserSnapshot(ctx, req) },
				func(b nodes.Browser, name nodes.Name) (ui.Snapshot, error) {
					return b.BrowserSnapshot(ctx, name, req)
				},
			)
			if failReason != "" {
				return failResult(failReason)
			}
			observeSnapshot(ctx, snap)
			return snapshotResult(snap), nil
		},
	}
}

func browserActTool(cfg Config, schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "browser_act",
		Description: "Execute an ordered batch of browser interaction steps locally on the server nest or a paired node and return the updated snapshot.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, reason, err := decodeArgs[browserActArgs](schema, raw)
			if err != nil {
				return tools.Result{}, err
			}
			if reason != "" {
				return failResult(reason)
			}
			if args.MaxEdge < 0 {
				return failResult("max_edge must be non-negative")
			}
			steps, reason := convertSteps(args.Steps)
			if reason != "" {
				return failResult(reason)
			}
			req := ui.ActRequest{
				RequestID:  "browser_act:" + rand.Text(),
				TabID:      args.TabID,
				SnapshotID: args.SnapshotID,
				Steps:      steps,
				Vision:     args.Vision,
				Marks:      resolveMarks(args.Vision, args.Marks),
				MaxEdge:    args.MaxEdge,
			}
			res, failReason := callBrowser(ctx, cfg, args.Target,
				func(b nest.Browser) (ui.ActResult, error) { return b.BrowserAct(ctx, req) },
				func(b nodes.Browser, name nodes.Name) (ui.ActResult, error) { return b.BrowserAct(ctx, name, req) },
			)
			if failReason != "" {
				return failResult(failReason)
			}
			observeAct(ctx, res)
			return actResult(res), nil
		},
	}
}

func validateTabsArgs(args browserTabsArgs) (ui.TabsOp, string) {
	op, ok := ui.ParseTabsOp(strings.TrimSpace(args.Op))
	if !ok {
		return "", fmt.Sprintf("invalid op %q: must be list, open, activate, or close", args.Op)
	}
	if op == ui.TabsOpen && strings.TrimSpace(args.URL) == "" {
		return "", "url is required when op is \"open\""
	}
	if (op == ui.TabsActivate || op == ui.TabsClose) && strings.TrimSpace(args.TabID) == "" {
		return "", fmt.Sprintf("tab_id is required when op is %q", op)
	}
	return op, ""
}

func formatTabs(tabs []ui.Tab) string {
	if len(tabs) == 0 {
		return "no open browser tabs"
	}
	lines := make([]string, 0, len(tabs))
	for _, tab := range tabs {
		lines = append(lines, fmt.Sprintf("id=%s active=%t title=%q url=%s", tab.ID, tab.Active, tab.Title, tab.URL))
	}
	return strings.Join(lines, "\n")
}
