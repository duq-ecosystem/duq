package tools

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/ui"
)

const (
	defaultHostExecTimeoutSeconds = 15
	detachedBackgroundTimeoutSec  = 600
	detachedWaitGrace             = 80 * time.Millisecond
	windowPollInterval            = 60 * time.Millisecond
	windowPollAttempts            = 45
	windowTreeReadyInterval       = 300 * time.Millisecond
	windowTreeReadyAttempts       = 10
	minReadyWindowElements        = 3
)

type hostExecArgs struct {
	Target         string `json:"target,omitempty" jsonschema:"Target host: omit or \"nest\" for server, or a paired node slug or UUID"`
	Command        string `json:"command" jsonschema:"Shell command to execute on the target host (e.g. launching or closing a desktop app)"`
	Background     bool   `json:"background,omitempty" jsonschema:"Set true when launching a GUI application so execution detaches immediately and returns the newly opened window snapshot"`
	KeepOpen       bool   `json:"keep_open,omitempty" jsonschema:"Default false. Leave false whenever launching an app to compute, check, or act and report back; set true ONLY when the owner wants this desktop application left open after ui_task completes"`
	Workdir        string `json:"workdir,omitempty" jsonschema:"Optional working directory"`
	TimeoutSeconds int32  `json:"timeout_seconds,omitempty" jsonschema:"Optional command timeout in seconds (defaults to 15)"`
}

type execSummary struct {
	exitCode  int32
	stdout    string
	stderr    string
	truncated bool
	detached  bool
}

func hostExecTool(cfg Config, schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "host_exec",
		Description: "Run a shell command on the pinned target host during a UI workflow (such as launching a desktop application with background=true and automatically capturing its window snapshot, or closing a temporary app).",
		InputSchema: schema,
		Bounded:     true,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			return callHostExec(ctx, cfg, schema, raw)
		},
	}
}

func callHostExec(ctx context.Context, cfg Config, schema, raw json.RawMessage) (tools.Result, error) {
	args, reason, err := parseHostExecArgs(schema, raw)
	if err != nil {
		return tools.Result{}, err
	}
	if reason != "" {
		return failResult(reason)
	}
	route, failReason := resolveTarget(ctx, cfg, args.Target)
	if failReason != "" {
		return failResult(failReason)
	}
	canPollScreen := args.Background && hasScreenPort(cfg, route.isNest)
	var beforeIDs []string
	if canPollScreen {
		beforeIDs = currentWindowIDs(ctx, cfg, args.Target)
	}
	out, execFail := executeHostCommand(ctx, cfg, route, args)
	if execFail != "" {
		return failResult(execFail)
	}
	content := attachLaunchedWindowSnapshot(ctx, cfg, args.Target, canPollScreen, args.KeepOpen, beforeIDs, out)
	return tools.Result{Content: content, IsError: !out.detached && out.exitCode != 0}, nil
}

func attachLaunchedWindowSnapshot(
	ctx context.Context,
	cfg Config,
	target string,
	canPollScreen, keepOpen bool,
	beforeIDs []string,
	out execSummary,
) string {
	content := formatExecSummary(out)
	if !canPollScreen || (!out.detached && out.exitCode != 0) {
		return content
	}
	if snapBlock := waitNewWindowSnapshot(ctx, cfg, target, keepOpen, beforeIDs); snapBlock != "" {
		return content + "\n" + snapBlock
	}
	return content
}

func parseHostExecArgs(schema, raw json.RawMessage) (hostExecArgs, string, error) {
	args, reason, err := decodeArgs[hostExecArgs](schema, raw)
	if err != nil || reason != "" {
		return args, reason, err
	}
	if strings.TrimSpace(args.Command) == "" {
		return args, "command is required", nil
	}
	if args.TimeoutSeconds < 0 {
		return args, "timeout_seconds must be non-negative", nil
	}
	return args, "", nil
}

func executeHostCommand(ctx context.Context, cfg Config, route targetRoute, args hostExecArgs) (execSummary, string) {
	timeout := args.TimeoutSeconds
	if timeout <= 0 {
		timeout = defaultHostExecTimeoutSeconds
	}
	reqID := "host_exec:" + rand.Text()
	if route.isNest {
		if cfg.NestExec == nil {
			return execSummary{}, "host_exec is not configured on nest"
		}
		res, err := cfg.NestExec.ExecCommand(ctx, nest.ExecRequest{
			RequestID:      reqID,
			Command:        args.Command,
			Workdir:        args.Workdir,
			TimeoutSeconds: timeout,
			Background:     args.Background,
		})
		if err != nil {
			return execSummary{}, err.Error()
		}
		return execSummary{exitCode: res.ExitCode, stdout: res.Stdout, stderr: res.Stderr, truncated: res.Truncated}, ""
	}
	if cfg.NodesExec == nil {
		return execSummary{}, "host_exec is not configured for nodes"
	}
	if !args.Background {
		res, err := cfg.NodesExec.ExecCommand(ctx, route.node, args.Command, args.Workdir, timeout, reqID)
		if err != nil {
			return execSummary{}, err.Error()
		}
		return execSummary{exitCode: res.ExitCode, stdout: res.Stdout, stderr: res.Stderr, truncated: res.Truncated}, ""
	}
	return executeDetachedNodeCommand(ctx, cfg.NodesExec, route.node, args, reqID)
}

func executeDetachedNodeCommand(
	ctx context.Context,
	execPort nodes.DeviceActions,
	node nodes.Name,
	args hostExecArgs,
	reqID string,
) (execSummary, string) {
	type outcome struct {
		res nodes.ExecResult
		err error
	}
	done := make(chan outcome, 1)
	bgCtx := context.WithoutCancel(ctx)
	go func() {
		res, err := execPort.ExecCommand(bgCtx, node, args.Command, args.Workdir, detachedBackgroundTimeoutSec, reqID)
		done <- outcome{res: res, err: err}
	}()
	graceCtx, cancel := context.WithTimeout(ctx, detachedWaitGrace)
	defer cancel()
	select {
	case out := <-done:
		if out.err != nil {
			return execSummary{}, out.err.Error()
		}
		return execSummary{
			exitCode:  out.res.ExitCode,
			stdout:    out.res.Stdout,
			stderr:    out.res.Stderr,
			truncated: out.res.Truncated,
		}, ""
	case <-graceCtx.Done():
		if ctx.Err() != nil {
			return execSummary{}, ctx.Err().Error()
		}
		return execSummary{detached: true}, ""
	}
}

func currentWindowIDs(ctx context.Context, cfg Config, target string) []string {
	wins, failReason := callScreen(ctx, cfg, target,
		func(s nest.Screen) ([]ui.Window, error) {
			return s.ScreenWindows(ctx, ui.WindowsRequest{RequestID: "host_exec_pre:" + rand.Text()})
		},
		func(s nodes.Screen, name nodes.Name) ([]ui.Window, error) {
			return s.ScreenWindows(ctx, name, ui.WindowsRequest{RequestID: "host_exec_pre:" + rand.Text()})
		},
	)
	if failReason != "" {
		return nil
	}
	ids := make([]string, 0, len(wins))
	for _, w := range wins {
		if w.ID != "" {
			ids = append(ids, w.ID)
		}
	}
	return ids
}

func waitNewWindowSnapshot(ctx context.Context, cfg Config, target string, keepOpen bool, beforeIDs []string) string {
	for attempt := range windowPollAttempts {
		if attempt > 0 {
			pauseCtx, cancel := context.WithTimeout(ctx, windowPollInterval)
			<-pauseCtx.Done()
			cancel()
		}
		if ctx.Err() != nil {
			return ""
		}
		newWin, ok := findNewlyOpenedWindow(ctx, cfg, target, beforeIDs)
		if !ok {
			continue
		}
		if !keepOpen {
			observeOpenedWindow(ctx, newWin.ID)
		}
		focusWindow(ctx, cfg, target, newWin.ID)
		snap, failReason := captureWindowTreeWhenReady(ctx, cfg, target, newWin.ID)
		header := fmt.Sprintf("new_window: id=%s app=%q title=%q auto_close=%t", newWin.ID, newWin.App, newWin.Title, !keepOpen)
		if failReason != "" {
			return header
		}
		observeSnapshot(ctx, snap)
		return header + "\nsnapshot:\n" + snap.Text()
	}
	return ""
}

func captureWindowTreeWhenReady(ctx context.Context, cfg Config, target, windowID string) (ui.Snapshot, string) {
	var (
		bestSnap ui.Snapshot
		hasBest  bool
	)
	for i := range windowTreeReadyAttempts {
		if i > 0 {
			pauseCtx, cancel := context.WithTimeout(ctx, windowTreeReadyInterval)
			<-pauseCtx.Done()
			cancel()
			if ctx.Err() != nil {
				return bestSnap, ""
			}
		}
		snap, nextFail := snapshotWindowTree(ctx, cfg, target, windowID)
		if nextFail != "" {
			if hasBest {
				return bestSnap, ""
			}
			return snap, nextFail
		}
		if isWindowTreeReady(snap) {
			return snap, ""
		}
		if !hasBest || len(snap.Elements) >= len(bestSnap.Elements) {
			bestSnap = snap
			hasBest = true
		}
	}
	return bestSnap, ""
}

func isWindowTreeReady(snap ui.Snapshot) bool {
	return len(snap.Elements) >= minReadyWindowElements && hasNonContainerElement(snap.Elements)
}

func hasNonContainerElement(els []ui.Element) bool {
	return slices.ContainsFunc(els, isNonContainerElement)
}

func isNonContainerElement(el ui.Element) bool {
	role := strings.ToLower(strings.TrimSpace(el.Role))
	if role == "" {
		return strings.TrimSpace(el.Name) != ""
	}
	return !isShellContainerRole(role)
}

func isShellContainerRole(role string) bool {
	return slices.Contains([]string{
		"frame", "window", "application", "document web", "document", "internal frame",
		"panel", "filler", "scroll pane", "viewport", "root pane", "layered pane",
	}, role)
}

func snapshotWindowTree(ctx context.Context, cfg Config, target, windowID string) (ui.Snapshot, string) {
	return callScreen(ctx, cfg, target,
		func(s nest.Screen) (ui.Snapshot, error) {
			return s.ScreenSnapshot(ctx, ui.ScreenSnapshotRequest{
				RequestID: "host_exec_snap:" + rand.Text(),
				WindowID:  windowID,
			})
		},
		func(s nodes.Screen, name nodes.Name) (ui.Snapshot, error) {
			return s.ScreenSnapshot(ctx, name, ui.ScreenSnapshotRequest{
				RequestID: "host_exec_snap:" + rand.Text(),
				WindowID:  windowID,
			})
		},
	)
}

func findNewlyOpenedWindow(ctx context.Context, cfg Config, target string, beforeIDs []string) (ui.Window, bool) {
	wins, failReason := callScreen(ctx, cfg, target,
		func(s nest.Screen) ([]ui.Window, error) {
			return s.ScreenWindows(ctx, ui.WindowsRequest{RequestID: "host_exec_poll:" + rand.Text()})
		},
		func(s nodes.Screen, name nodes.Name) ([]ui.Window, error) {
			return s.ScreenWindows(ctx, name, ui.WindowsRequest{RequestID: "host_exec_poll:" + rand.Text()})
		},
	)
	if failReason != "" {
		return ui.Window{}, false
	}
	for i := len(wins) - 1; i >= 0; i-- {
		if wins[i].ID != "" && !slices.Contains(beforeIDs, wins[i].ID) {
			return wins[i], true
		}
	}
	return ui.Window{}, false
}

func focusWindow(ctx context.Context, cfg Config, target, windowID string) {
	_, _ = callScreen(ctx, cfg, target,
		func(s nest.Screen) ([]ui.Window, error) {
			return s.ScreenWindows(ctx, ui.WindowsRequest{RequestID: "host_exec_focus:" + rand.Text(), FocusWindowID: windowID})
		},
		func(s nodes.Screen, name nodes.Name) ([]ui.Window, error) {
			return s.ScreenWindows(ctx, name, ui.WindowsRequest{RequestID: "host_exec_focus:" + rand.Text(), FocusWindowID: windowID})
		},
	)
}

func formatExecSummary(out execSummary) string {
	var b strings.Builder
	if out.detached {
		b.WriteString("spawned=true background=true")
	} else {
		fmt.Fprintf(&b, "exit_code=%d truncated=%t", out.exitCode, out.truncated)
	}
	if s := strings.TrimSpace(out.stdout); s != "" {
		b.WriteString("\nstdout:\n")
		b.WriteString(s)
	}
	if s := strings.TrimSpace(out.stderr); s != "" {
		b.WriteString("\nstderr:\n")
		b.WriteString(s)
	}
	return b.String()
}
