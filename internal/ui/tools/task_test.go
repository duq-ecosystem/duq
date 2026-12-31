package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/nest/nesttest"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/ui"
	uitools "github.com/duq-ecosystem/duq/internal/ui/tools"
)

type fakeNodeExec struct {
	execFn func(ctx context.Context, name nodes.Name, command, workdir string, timeoutSeconds int32, requestID string) (nodes.ExecResult, error)
}

func (f *fakeNodeExec) ListDir(context.Context, nodes.Name, string, bool, int32, string) (nodes.ListDirResult, error) {
	return nodes.ListDirResult{}, nil
}

func (f *fakeNodeExec) ExecCommand(ctx context.Context, name nodes.Name, command, workdir string, timeoutSeconds int32, requestID string) (nodes.ExecResult, error) {
	if f.execFn != nil {
		return f.execFn(ctx, name, command, workdir, timeoutSeconds, requestID)
	}
	return nodes.ExecResult{}, nil
}

// Pipeline: ui_task executes pre-seeded single-step browser workflows, pins target, and falls back to text-only on vision rejection
func TestPipelineUITaskExecutesPreSeededSingleStepBrowserWorkflowsPinsTargetAndFallsBackToTextOnlyOnVisionRejection(t *testing.T) {
	t.Parallel()

	if _, err := uitools.UITaskTool(uitools.Config{}); err == nil {
		t.Fatal("UITaskTool(nil CheapEngine) = nil, want error")
	}
	if _, err := uitools.UITaskTool(uitools.Config{CheapEngine: enginetest.New(enginetest.Answer("ok"))}); err == nil {
		t.Fatal("UITaskTool(no UI ports) = nil, want error")
	}

	laptop := nodestest.Name(t, "laptop")
	nestMem := nesttest.New()
	nodesMem := nodestest.New()
	nestMem.Connect(nesttest.Peer{
		Tabs: []ui.Tab{{ID: "nest-tab", URL: "http://nest.local", Title: "Wrong Host", Active: true}},
	})

	var (
		tabsMu  sync.Mutex
		tabs    = []ui.Tab{{ID: "lt1", URL: "https://shop.example/search", Title: "Search", Active: true}}
		snapSeq atomic.Int32
	)
	nodeJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x42}
	nodesMem.Connect(laptop, nodestest.Peer{
		BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
			tabsMu.Lock()
			defer tabsMu.Unlock()
			switch req.Op {
			case ui.TabsOpen:
				tabs = append(tabs, ui.Tab{ID: "tmp-lookup", URL: req.URL, Title: "Coupon Lookup", Active: true})
			case ui.TabsClose:
				tabs = slices.DeleteFunc(tabs, func(tb ui.Tab) bool { return tb.ID == req.TabID })
			case ui.TabsList, ui.TabsActivate:
			}
			return slices.Clone(tabs), nil
		},
		BrowserSnapshot: ui.Snapshot{
			ID:       "snap-1",
			URL:      "https://shop.example/search",
			Title:    "Search Page",
			Elements: []ui.Element{{Ref: "@e1", Role: "textbox", Name: "Query"}, {Ref: "@e2", Role: "button", Name: "Find"}},
			JPEG:     nodeJPEG,
		},
		BrowserActFunc: func(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
			n := snapSeq.Add(1)
			var jpeg []byte
			if req.Vision {
				jpeg = nodeJPEG
			}
			return ui.ActResult{
				Completed: len(req.Steps),
				Snapshot: ui.Snapshot{
					ID:    fmt.Sprintf("snap-act-%d", n),
					URL:   fmt.Sprintf("https://shop.example/step-%d", n),
					Title: fmt.Sprintf("Step %d Title", n),
					Elements: []ui.Element{
						{Ref: "@e1", Role: "heading", Name: fmt.Sprintf("MarkerOnlyInStep%d", n)},
						{Ref: "@e2", Role: "button", Name: "Next"},
					},
					JPEG: jpeg,
				},
			}, nil
		},
	})

	var stepNum atomic.Int32
	cheap := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		callIdx := stepNum.Add(1)
		listed, err := req.Tools.List(ctx)
		if err != nil {
			return engine.Reply{}, err
		}
		// Uniform 3 browser tools without any ui_finish pseudo-tool.
		if len(listed) != 3 {
			return engine.Reply{}, fmt.Errorf("offered %d tools, want 3 browser tools", len(listed))
		}
		promptText := req.Messages[len(req.Messages)-1].Text()
		if !strings.Contains(promptText, "Initial UI state (pre-seeded):") ||
			!strings.Contains(promptText, "id=lt1") ||
			!strings.Contains(promptText, "snapshot_id: snap-1") {
			return engine.Reply{}, fmt.Errorf("attempt %d missing pre-seeded tab + snapshot state: %q", callIdx, promptText)
		}

		switch callIdx {
		case 1:
			res, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{"vision":true}`))
			if err != nil {
				return engine.Reply{}, err
			}
			if len(res.Blobs) != 1 {
				return engine.Reply{}, fmt.Errorf("step 1 expected 1 vision blob before fallback, got %d", len(res.Blobs))
			}
			return engine.Reply{}, fmt.Errorf("the model provider answered 400: image_url rejected: %w", engine.ErrMediaUnsupported)
		case 2:
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"open","url":"https://coupons.example"}`)); err != nil {
				return engine.Reply{}, err
			}
			act1, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(`{"vision":true,"steps":[{"kind":"fill","ref":"@e1","text":"kalash"}]}`))
			if err != nil {
				return engine.Reply{}, err
			}
			if len(act1.Blobs) != 0 {
				return engine.Reply{}, fmt.Errorf("act1 returned %d blobs after vision fallback, want 0", len(act1.Blobs))
			}
			if _, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(`{"steps":[{"kind":"click","ref":"@e2"}]}`)); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, "Order total is $42.00 on confirmation page."),
				Usage:   dialog.Usage{InputTokens: 90, OutputTokens: 15},
			}, nil
		default:
			return engine.Reply{}, fmt.Errorf("unexpected step %d", callIdx)
		}
	})

	taskTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser:  nestMem,
		NodesBrowser: nodesMem,
		ResolveNode:  newResolver(t, map[string]nodes.Name{laptopUUID: laptop}),
		CheapEngine:  cheap,
	})
	if err != nil {
		t.Fatalf("UITaskTool() error = %v", err)
	}
	gated, pending := gateTools(t, []tools.Tool{taskTool})

	res := callOK(t, gated["ui_task"], fmt.Sprintf(`{
		"goal":"Search for kalash and read confirmation total",
		"domain":"browser",
		"target":%q,
		"max_steps":8
	}`, laptopUUID))

	if len(res.Blobs) != 0 {
		t.Fatalf("ui_task leaked %d blobs to main turn, want 0", len(res.Blobs))
	}
	for _, want := range []string{
		"status=completed",
		"domain=browser",
		"target=laptop",
		"steps_used=4/8",
		"vision=true",
		"url: https://shop.example/step-2",
		"title: Step 2 Title",
		"snapshot_id: snap-act-2",
		"summary: Order total is $42.00 on confirmation page.",
	} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("ui_task content %q missing %q", res.Content, want)
		}
	}
	if strings.Contains(res.Content, "MarkerOnlyInStep") {
		t.Fatalf("ui_task leaked intermediate snapshot elements into caller result: %q", res.Content)
	}
	if got := len(nestMem.BrowserTabsCalls()) + len(nestMem.BrowserSnapshotCalls()) + len(nestMem.BrowserActCalls()); got != 0 {
		t.Fatalf("nest received %d calls, want 0 (all calls must be pinned to laptop)", got)
	}
	tabsMu.Lock()
	remaining := slices.Clone(tabs)
	tabsMu.Unlock()
	if len(remaining) != 1 || remaining[0].ID != "lt1" {
		t.Fatalf("remaining tabs = %+v, want only pre-existing lt1 (tmp-lookup auto-closed)", remaining)
	}
	if len(*pending) != 0 {
		t.Fatalf("pending approvals = %+v, want none", *pending)
	}
}

// Pipeline: Pre-seeded ui_task halts desktop execution immediately on human takeover or owner gate
func TestPipelinePreSeededUITaskHaltsDesktopExecutionImmediatelyOnHumanTakeoverOrOwnerGate(t *testing.T) {
	t.Parallel()

	laptop := nodestest.Name(t, "laptop")
	nodesMem := nodestest.New()
	var actCount atomic.Int32
	nodesMem.Connect(laptop, nodestest.Peer{
		Windows: []ui.Window{{ID: "w1", Title: "Terminal", App: "gnome-terminal", Focused: true}},
		ScreenSnapshot: ui.Snapshot{
			ID:       "desk-1",
			Title:    "Terminal",
			Elements: []ui.Element{{Ref: "@e1", Role: "button", Name: "Run"}},
		},
		ScreenActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
			actCount.Add(1)
			return ui.ActResult{
				Completed:       0,
				Interrupted:     true,
				InterruptReason: "owner moved mouse",
				Snapshot:        ui.Snapshot{ID: "desk-2", Title: "Terminal"},
			}, nil
		},
	})

	takeoverEngine := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if !strings.Contains(req.Messages[0].Text(), "[screen_windows]") || !strings.Contains(req.Messages[0].Text(), "Terminal") {
			return engine.Reply{}, fmt.Errorf("expected pre-seeded screen_windows in prompt: %q", req.Messages[0].Text())
		}
		if strings.Contains(req.Messages[0].Text(), "desk-1") {
			return engine.Reply{}, fmt.Errorf("unexpected eager screen_snapshot in initial prompt: %q", req.Messages[0].Text())
		}
		if _, err := req.Tools.Call(ctx, "screen_act", json.RawMessage(`{"steps":[{"kind":"click","ref":"@e1"}]}`)); err != nil {
			return engine.Reply{}, err
		}
		blocked, err := req.Tools.Call(ctx, "screen_act", json.RawMessage(`{"steps":[{"kind":"click","ref":"@e1"}]}`))
		if err != nil {
			return engine.Reply{}, err
		}
		if !strings.Contains(blocked.Content, "halted") {
			return engine.Reply{}, fmt.Errorf("post-takeover call = %q, want halted notice", blocked.Content)
		}
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "stopped after takeover"),
			Usage:   dialog.Usage{InputTokens: 20, OutputTokens: 5},
		}, nil
	})

	takeoverTool, err := uitools.UITaskTool(uitools.Config{
		NodesScreen: nodesMem,
		ResolveNode: newResolver(t, map[string]nodes.Name{"laptop": laptop}),
		CheapEngine: takeoverEngine,
	})
	if err != nil {
		t.Fatalf("UITaskTool(takeover) error = %v", err)
	}
	takeoverRes := callOK(t, takeoverTool, `{"goal":"Click Run in Terminal","domain":"screen","target":"laptop","vision":false}`)
	if actCount.Load() != 1 {
		t.Fatalf("ScreenAct executed %d times, want 1 (blocked after takeover)", actCount.Load())
	}
	for _, want := range []string{"status=interrupted", "domain=screen", "target=laptop", "steps_used=1/12", "owner moved mouse"} {
		if !strings.Contains(takeoverRes.Content, want) {
			t.Fatalf("takeover result %q missing %q", takeoverRes.Content, want)
		}
	}

	// Owner gate (CAPTCHA / 2FA / credentials): model inspects window, hits gate, stops calling tools and replies with [NEEDS_OWNER].
	gateEngine := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if _, err := req.Tools.Call(ctx, "screen_snapshot", json.RawMessage(`{"window_id":"w1","vision":false}`)); err != nil {
			return engine.Reply{}, err
		}
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "[NEEDS_OWNER] Two-factor authentication dialog requires owner code."),
			Usage:   dialog.Usage{InputTokens: 15, OutputTokens: 8},
		}, nil
	})
	gateTool, err := uitools.UITaskTool(uitools.Config{
		NodesScreen: nodesMem,
		ResolveNode: newResolver(t, map[string]nodes.Name{"laptop": laptop}),
		CheapEngine: gateEngine,
	})
	if err != nil {
		t.Fatalf("UITaskTool(gate) error = %v", err)
	}
	gateRes := callOK(t, gateTool, `{"goal":"Complete sign-in","domain":"screen","target":"laptop","vision":false}`)
	for _, want := range []string{
		"status=needs_owner",
		"domain=screen",
		"target=laptop",
		"steps_used=1/12",
		"snapshot_id: desk-1",
		"summary: Two-factor authentication dialog requires owner code.",
	} {
		if !strings.Contains(gateRes.Content, want) {
			t.Fatalf("owner-gate result %q missing %q", gateRes.Content, want)
		}
	}
}

// Pipeline: ui_task domain all pre-seeds desktop state, launches apps via host_exec with auto-snapshot, and completes in one step
func TestPipelineUITaskDomainAllPreSeedsDesktopStateLaunchesAppsViaHostExecWithAutoSnapshotAndCompletesInOneStep(t *testing.T) {
	t.Parallel()

	laptop := nodestest.Name(t, "laptop")
	nestMem := nesttest.New()
	nodesMem := nodestest.New()

	var (
		mu      sync.Mutex
		tabs    = []ui.Tab{{ID: "pre-1", URL: "https://duq.dev", Title: "Duq", Active: true}}
		windows = []ui.Window{
			{ID: "", Title: "Ghost"},
			{ID: "0x09", Title: "Notes", App: "gedit", Focused: false},
			{ID: "0x10", Title: "Terminal", App: "gnome-terminal", Focused: true},
			{ID: "0x11", Title: "Other", App: "files", Focused: true},
		}
		focused     = "0x10"
		altF4ByWin  = map[string]int{}
		noExtraWait atomic.Int32
	)

	nodeExec := &fakeNodeExec{
		execFn: func(_ context.Context, name nodes.Name, command, _ string, _ int32, _ string) (nodes.ExecResult, error) {
			if name != laptop {
				return nodes.ExecResult{}, fmt.Errorf("unexpected target node %s", name)
			}
			mu.Lock()
			switch {
			case strings.Contains(command, "gnome-calculator"):
				windows = append(windows, ui.Window{ID: "0xca1c", Title: "Calculator", App: "gnome-calculator"})
			case strings.Contains(command, "gnome-text-editor"):
				windows = append(windows, ui.Window{ID: "0xca1d", Title: "Editor", App: "gnome-text-editor"})
			}
			mu.Unlock()
			return nodes.ExecResult{ExitCode: 0}, nil
		},
	}

	var seenSettle atomic.Bool
	nodesMem.Connect(laptop, nodestest.Peer{
		BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
			mu.Lock()
			defer mu.Unlock()
			switch req.Op {
			case ui.TabsOpen:
				tabs = append(tabs, ui.Tab{ID: "hn-tmp", URL: req.URL, Title: "Hacker News", Active: true})
			case ui.TabsClose:
				tabs = slices.DeleteFunc(tabs, func(tb ui.Tab) bool { return tb.ID == req.TabID })
			case ui.TabsList, ui.TabsActivate:
			}
			return slices.Clone(tabs), nil
		},
		BrowserSnapshot: ui.Snapshot{
			ID:       "bs-1",
			URL:      "https://duq.dev",
			Title:    "Duq",
			Elements: []ui.Element{{Ref: "@e1", Role: "link", Name: "Docs"}},
		},
		ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
			mu.Lock()
			defer mu.Unlock()
			for _, id := range req.CloseWindowIDs {
				if slices.ContainsFunc(windows, func(w ui.Window) bool { return w.ID == id }) {
					altF4ByWin[id]++
					windows = slices.DeleteFunc(windows, func(w ui.Window) bool { return w.ID == id })
				}
			}
			if req.EndSession {
				return nil, nil
			}
			if req.FocusWindowID != "" {
				focused = req.FocusWindowID
			}
			out := slices.Clone(windows)
			for i := range out {
				if out[i].ID == "0x11" && focused == "0x10" {
					out[i].Focused = true
					continue
				}
				out[i].Focused = out[i].ID != "" && out[i].ID == focused
			}
			return out, nil
		},
		ScreenSnapshotFunc: func(_ context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
			switch req.WindowID {
			case "0xca1c", "0xca1d":
				return ui.Snapshot{
					ID:    "calc-snap-1",
					Title: "Calculator",
					Elements: []ui.Element{
						{Ref: "@e1", Role: "textbox", Name: "Equation"},
						{Ref: "@e2", Role: "button", Name: "Clear"},
						{Ref: "@e3", Role: "button", Name: "Equals"},
					},
				}, nil
			case "0x10":
				return ui.Snapshot{
					ID:       "term-snap-0",
					Title:    "Terminal",
					Elements: []ui.Element{{Ref: "@e1", Role: "terminal", Name: "Shell"}},
				}, nil
			default:
				return ui.Snapshot{
					ID:    "wrong-win-" + req.WindowID,
					Title: "Wrong",
				}, nil
			}
		},
		ScreenActFunc: func(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
			if len(req.Steps) == 1 && (req.Steps[0].Kind == ui.ActionHover || req.Steps[0].Kind == ui.ActionWait || req.Steps[0].Kind == ui.ActionWaitSettle) {
				noExtraWait.Add(1)
			}
			if len(req.Steps) > 1 && req.Steps[len(req.Steps)-1].Kind == ui.ActionWaitSettle {
				seenSettle.Store(true)
			}
			if req.WindowID != "" && slices.ContainsFunc(req.Steps, func(a ui.Action) bool {
				return a.Kind == ui.ActionPress && a.Key == "Alt+F4"
			}) {
				mu.Lock()
				altF4ByWin[req.WindowID]++
				windows = slices.DeleteFunc(windows, func(w ui.Window) bool { return w.ID == req.WindowID })
				mu.Unlock()
				return ui.ActResult{Completed: len(req.Steps)}, nil
			}
			return ui.ActResult{
				Completed: len(req.Steps),
				Snapshot: ui.Snapshot{
					ID:       "calc-snap-2",
					Title:    "Calculator",
					Elements: []ui.Element{{Ref: "@e1", Role: "label", Name: "3600"}},
				},
			}, nil
		},
	})

	var engineSteps atomic.Int32
	var seenToolSchemas []string
	cheap := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		n := engineSteps.Add(1)
		listed, err := req.Tools.List(ctx)
		if err != nil {
			return engine.Reply{}, err
		}
		if len(listed) != 7 {
			return engine.Reply{}, fmt.Errorf("offered %d tools, want 7 uniform tools", len(listed))
		}
		var sig strings.Builder
		for _, tl := range listed {
			sig.WriteString(tl.Name + ":" + string(tl.InputSchema) + ";")
		}
		seenToolSchemas = append(seenToolSchemas, sig.String())

		if n == 2 {
			// Second invocation runs domain="screen" with keep_opened_apps=true and verifies schema stays byte-identical.
			blocked, callErr := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"list"}`))
			if callErr != nil || !blocked.IsError || !strings.Contains(blocked.Content, "not enabled for domain") {
				return engine.Reply{}, fmt.Errorf("cross-domain guard = (%+v, %w)", blocked, callErr)
			}
			if _, callErr := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"gnome-calculator","background":true}`)); callErr != nil {
				return engine.Reply{}, callErr
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "screen-only ok")}, nil
		}

		prompt := req.Messages[0].Text()
		for _, pre := range []string{"[screen_windows]", "0x10", "[browser_tabs]", "pre-1", "[browser_snapshot]", "bs-1"} {
			if !strings.Contains(prompt, pre) {
				return engine.Reply{}, fmt.Errorf("missing pre-seeded %q in initial prompt: %q", pre, prompt)
			}
		}
		if strings.Contains(prompt, "[screen_snapshot]") || strings.Contains(prompt, "term-snap-0") {
			return engine.Reply{}, fmt.Errorf("unexpected eager [screen_snapshot] in initial prompt: %q", prompt)
		}

		// browser_tabs(list) and invalid browser_tabs must NOT append a snapshot; browser_tabs(open|activate) MUST append snapshot.
		listRes, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"list"}`))
		if err != nil || strings.Contains(listRes.Content, "snapshot:") {
			return engine.Reply{}, fmt.Errorf("browser_tabs(list) unexpectedly attached snapshot = (%+v, %w)", listRes, err)
		}
		badTabRes, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"activate"}`))
		if err != nil || !badTabRes.IsError || strings.Contains(badTabRes.Content, "snapshot:") {
			return engine.Reply{}, fmt.Errorf("browser_tabs(bad activate) = (%+v, %w)", badTabRes, err)
		}
		openRes, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"open","url":"https://news.ycombinator.com"}`))
		if err != nil || openRes.IsError || !strings.Contains(openRes.Content, "snapshot:\nsnapshot_id: bs-1") {
			return engine.Reply{}, fmt.Errorf("browser_tabs(open) missing coalesced snapshot = (%+v, %w)", openRes, err)
		}

		// Non-mutating hover/wait/wait_settle screen_act steps do not append an extra ActionWaitSettle.
		for _, kind := range []string{"hover", "wait", "wait_settle"} {
			if _, err := req.Tools.Call(ctx, "screen_act", json.RawMessage(fmt.Sprintf(`{"steps":[{"kind":%q,"x":10,"y":10,"timeout_ms":5}]}`, kind))); err != nil {
				return engine.Reply{}, err
			}
		}

		// Launch editor (closed mid-task) and calculator (left for finalize auto-close).
		if _, err := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"gnome-text-editor","background":true}`)); err != nil {
			return engine.Reply{}, err
		}
		if _, err := req.Tools.Call(ctx, "screen_act", json.RawMessage(`{"window_id":"0xca1d","steps":[{"kind":"press","key":"Alt+F4"}]}`)); err != nil {
			return engine.Reply{}, err
		}

		execRes, err := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"gnome-calculator","background":true}`))
		if err != nil || execRes.IsError {
			return engine.Reply{}, fmt.Errorf("host_exec = (%+v, %w)", execRes, err)
		}
		if !strings.Contains(execRes.Content, `new_window: id=0xca1c app="gnome-calculator" title="Calculator" auto_close=true`) ||
			!strings.Contains(execRes.Content, "calc-snap-1") {
			return engine.Reply{}, fmt.Errorf("host_exec missing auto-captured window snapshot: %q", execRes.Content)
		}

		actRes, err := req.Tools.Call(ctx, "screen_act", json.RawMessage(`{"window_id":"0xca1c","steps":[{"kind":"type","text":"144*25"},{"kind":"press","key":"Return"}]}`))
		if err != nil || !strings.Contains(actRes.Content, "completed=2 ") {
			return engine.Reply{}, fmt.Errorf("screen_act = (%+v, %w)", actRes, err)
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "144 * 25 = 3600")}, nil
	})

	taskTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser:  nestMem,
		NestScreen:   nestMem,
		NestExec:     nestMem,
		NodesBrowser: nodesMem,
		NodesScreen:  nodesMem,
		NodesExec:    nodeExec,
		ResolveNode:  newResolver(t, map[string]nodes.Name{"laptop": laptop}),
		CheapEngine:  cheap,
	})
	if err != nil {
		t.Fatal(err)
	}
	res := callOK(t, taskTool, `{"goal":"Compute 144 * 25 in Calculator","domain":"all","target":"laptop","vision":false}`)
	for _, want := range []string{
		"status=completed",
		"domain=all",
		"target=laptop",
		"steps_used=10/12",
		"snapshot_id: calc-snap-2",
		"summary: 144 * 25 = 3600",
	} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("domain=all result %q missing %q", res.Content, want)
		}
	}
	if engineSteps.Load() != 1 {
		t.Fatalf("CheapEngine.Step calls = %d, want 1 single native step", engineSteps.Load())
	}
	if !seenSettle.Load() || noExtraWait.Load() != 3 {
		t.Fatalf("seenSettle=%v noExtraWait=%d, want true and 3", seenSettle.Load(), noExtraWait.Load())
	}
	mu.Lock()
	remTabs := slices.Clone(tabs)
	remWins := slices.Clone(windows)
	foc := focused
	closedMid := altF4ByWin["0xca1d"]
	closedEnd := altF4ByWin["0xca1c"]
	mu.Unlock()
	if foc != "0xca1c" {
		t.Fatalf("focused window = %q, want newly launched 0xca1c", foc)
	}
	if closedMid != 1 || closedEnd != 1 {
		t.Fatalf("altF4 counts = (0xca1d:%d, 0xca1c:%d), want (1, 1)", closedMid, closedEnd)
	}
	if len(remTabs) != 1 || remTabs[0].ID != "pre-1" {
		t.Fatalf("remaining browser tabs = %+v, want only pre-existing pre-1", remTabs)
	}
	if len(remWins) != 4 || remWins[2].ID != "0x10" {
		t.Fatalf("remaining desktop windows = %+v, want only pre-existing windows (0xca1c and 0xca1d closed)", remWins)
	}
	if len(nestMem.BrowserTabsCalls())+len(nestMem.ScreenWindowsCalls())+len(nestMem.Executed()) != 0 {
		t.Fatal("nest received calls when target was pinned to laptop")
	}

	// Second call with domain="screen" and keep_opened_apps=true preserves launched window and keeps uniform tool schema.
	_ = callOK(t, taskTool, `{"goal":"Open calculator for owner","domain":"screen","target":"laptop","keep_opened_apps":true,"vision":false}`)
	if len(seenToolSchemas) != 2 || seenToolSchemas[0] != seenToolSchemas[1] {
		t.Fatalf("tool schemas differed across domain=all vs domain=screen, breaking warm runtime reuse")
	}
	mu.Lock()
	keptWins := slices.Clone(windows)
	mu.Unlock()
	if len(keptWins) != 5 || keptWins[4].ID != "0xca1c" {
		t.Fatalf("keep_opened_apps=true windows = %+v, want 0xca1c preserved at tail", keptWins)
	}
}

func TestUITaskValidationKeepOpenedTabsFitsAndMaxSteps(t *testing.T) {
	t.Parallel()

	tabs := []ui.Tab{}
	nestMem := nesttest.New()
	nestMem.Connect(nesttest.Peer{
		BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
			switch req.Op {
			case ui.TabsOpen:
				id := fmt.Sprintf("tab-%d", len(tabs)+1)
				tabs = append(tabs, ui.Tab{ID: id, URL: req.URL, Title: id, Active: true})
			case ui.TabsClose:
				tabs = slices.DeleteFunc(tabs, func(tb ui.Tab) bool { return tb.ID == req.TabID })
			case ui.TabsList, ui.TabsActivate:
			}
			return slices.Clone(tabs), nil
		},
		BrowserSnapshot: ui.Snapshot{
			ID:       "ns-big",
			URL:      "https://example.com/" + strings.Repeat("путь-", 40),
			Title:    "Заголовок " + strings.Repeat("страницы ", 25),
			Elements: []ui.Element{{Ref: "@e1", Role: "button", Name: strings.Repeat("Кнопка ", 60)}},
		},
	})

	noopEngine := enginetest.New(enginetest.Answer("noop"))
	browserOnlyTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser: nestMem,
		CheapEngine: noopEngine,
	})
	if err != nil {
		t.Fatalf("UITaskTool(browserOnly) = %v", err)
	}
	callFail(t, browserOnlyTool, `{"goal":"   ","domain":"browser"}`, "goal is required")
	callFail(t, browserOnlyTool, `{"goal":"test","domain":"invalid"}`, "invalid domain")
	callFail(t, browserOnlyTool, `{"goal":"test","domain":"browser","max_steps":-1}`, "max_steps must be between 1 and 25")
	callFail(t, browserOnlyTool, `{"goal":"test","domain":"browser","max_steps":26}`, "max_steps must be between 1 and 25")
	callFail(t, browserOnlyTool, `{"goal":"test","domain":"browser","target":"Bad Node!"}`, nodes.ErrInvalidName.Error())
	callFail(t, browserOnlyTool, `{"goal":"test","domain":"browser","target":"laptop"}`, "browser is not configured for nodes")
	callFail(t, browserOnlyTool, `{"goal":"test","domain":"screen"}`, "screen is not configured on nest")
	callFail(t, browserOnlyTool, `{`, "")

	// keep_opened_tabs=true preserves task-opened tab; ~3.8KB UTF-8 summary preserved whole.
	longSummary := strings.Repeat("Сравнение двух ишью по HTTP/2 в Go: ", 55) + "TAIL_MARKER_4096"
	keepEngine := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"open","url":"https://keep.example"}`)); err != nil {
			return engine.Reply{}, err
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, longSummary)}, nil
	})
	keepTool, err := uitools.UITaskTool(uitools.Config{NestBrowser: nestMem, CheapEngine: keepEngine})
	if err != nil {
		t.Fatal(err)
	}
	keepRes := callOK(t, keepTool, `{"goal":"Open keep.example for owner","domain":"browser","keep_opened_tabs":true,"vision":false}`)
	if !strings.Contains(keepRes.Content, "TAIL_MARKER_4096") {
		t.Fatalf("expected ~3.8KB UTF-8 summary preserved whole, got %q", keepRes.Content)
	}
	if len(tabs) != 1 || tabs[0].ID != "tab-1" {
		t.Fatalf("keep_opened_tabs=true left tabs = %+v, want [tab-1]", tabs)
	}

	// Tight CheapFits trimming, unknown tool, bad JSON, host_exec on nest, and max_steps_reached.
	fitTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser: nestMem,
		NestExec:    nestMem,
		CheapFits:   func(req engine.Request) bool { return len(req.Messages[0].Text()) <= 300 },
		CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if unk, err := req.Tools.Call(ctx, "nonexistent", json.RawMessage(`{}`)); err != nil || !unk.IsError {
				return engine.Reply{}, fmt.Errorf("unknown = (%+v, %w)", unk, err)
			}
			if bad, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`"bad"`)); err != nil || !bad.IsError {
				return engine.Reply{}, fmt.Errorf("bad json = (%+v, %w)", bad, err)
			}
			if emptyCmd, err := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"  "}`)); err != nil || !emptyCmd.IsError {
				return engine.Reply{}, fmt.Errorf("empty cmd = (%+v, %w)", emptyCmd, err)
			}
			if okExec, err := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"uname -s"}`)); err != nil || okExec.IsError {
				return engine.Reply{}, fmt.Errorf("nest host_exec = (%+v, %w)", okExec, err)
			}
			exhausted, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{}`))
			if err != nil || !strings.Contains(exhausted.Content, "max_steps reached") {
				return engine.Reply{}, fmt.Errorf("expected max_steps reached, got (%+v, %w)", exhausted, err)
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "checkout still pending")}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	maxRes := callOK(t, fitTool, `{"goal":"Tight fits workflow","domain":"browser","max_steps":3}`)
	for _, want := range []string{"status=max_steps_reached", "steps_used=3/3", "checkout still pending"} {
		if !strings.Contains(maxRes.Content, want) {
			t.Fatalf("max_steps result %q missing %q", maxRes.Content, want)
		}
	}

	cancelCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := fitTool.Call(cancelCtx, json.RawMessage(`{"goal":"Canceled","domain":"browser"}`)); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Call() err = %v, want context.Canceled", err)
	}
}

func TestUITaskEndSessionAndColdWindowTreeRetry(t *testing.T) {
	t.Parallel()

	var (
		mu             sync.Mutex
		windows        = []ui.Window{{ID: "0x1", Title: "Shell", Focused: true}}
		snapAttempts   int
		screenEndCount int
		browserEndCnt  int
		interruptNext  bool
	)
	laptop, err := nodes.ParseName("laptop")
	if err != nil {
		t.Fatal(err)
	}
	nodeExec := &fakeNodeExec{
		execFn: func(_ context.Context, _ nodes.Name, _, _ string, _ int32, _ string) (nodes.ExecResult, error) {
			mu.Lock()
			windows = append(windows, ui.Window{ID: "0x99", App: "gnome-calculator", Title: "Calculator"})
			mu.Unlock()
			return nodes.ExecResult{ExitCode: 0}, nil
		},
	}
	nodesMem := nodestest.New()
	nodesMem.Connect(laptop, nodestest.Peer{
		BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
			if req.EndSession {
				mu.Lock()
				browserEndCnt++
				mu.Unlock()
			}
			return nil, nil
		},
		ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
			mu.Lock()
			defer mu.Unlock()
			if req.EndSession {
				screenEndCount++
				return nil, nil
			}
			return slices.Clone(windows), nil
		},
		ScreenSnapshotFunc: func(_ context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
			mu.Lock()
			defer mu.Unlock()
			if req.WindowID == "0x99" {
				snapAttempts++
				if snapAttempts == 1 {
					return ui.Snapshot{ID: "cold-empty", Title: "Calculator"}, nil
				}
				return ui.Snapshot{
					ID:    "warm-ready",
					Title: "Calculator",
					Elements: []ui.Element{
						{Ref: "@e1", Role: "textbox", Name: "Display", Value: "0"},
						{Ref: "@e2", Role: "button", Name: "Clear"},
						{Ref: "@e3", Role: "button", Name: "Equals"},
					},
				}, nil
			}
			return ui.Snapshot{ID: "root-1", Title: "Shell"}, nil
		},
		ScreenActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
			mu.Lock()
			intr := interruptNext
			mu.Unlock()
			if intr {
				return ui.ActResult{Interrupted: true, InterruptReason: "physical mouse clicked"}, nil
			}
			return ui.ActResult{Completed: 1}, nil
		},
	})

	taskTool, err := uitools.UITaskTool(uitools.Config{
		NodesBrowser: nodesMem,
		NodesScreen:  nodesMem,
		NodesExec:    nodeExec,
		CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			mu.Lock()
			intr := interruptNext
			mu.Unlock()
			if intr {
				if _, callErr := req.Tools.Call(ctx, "screen_act", json.RawMessage(`{"steps":[{"kind":"press","key":"Return"}]}`)); callErr != nil {
					return engine.Reply{}, callErr
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "stopped")}, nil
			}
			res, callErr := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"gnome-calculator","background":true,"keep_open":true}`))
			if callErr != nil {
				return engine.Reply{}, callErr
			}
			if !strings.Contains(res.Content, "Display") {
				return engine.Reply{}, fmt.Errorf("expected retried AT-SPI2 elements in host_exec result, got %q", res.Content)
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ready")}, nil
		}),
	})
	if err != nil {
		t.Fatalf("UITaskTool: %v", err)
	}

	_ = callOK(t, taskTool, `{"goal":"Open Calculator","domain":"all","target":"laptop","keep_opened_apps":true,"vision":false}`)
	mu.Lock()
	gotSnapAttempts, gotScreenEnd, gotBrowserEnd := snapAttempts, screenEndCount, browserEndCnt
	interruptNext = true
	mu.Unlock()
	if gotSnapAttempts != 2 || gotScreenEnd != 1 || gotBrowserEnd != 1 {
		t.Fatalf("completed counts = (snapAttempts=%d, screenEnd=%d, browserEnd=%d), want (2, 1, 1)", gotSnapAttempts, gotScreenEnd, gotBrowserEnd)
	}

	// Interrupted run preserves human-takeover notice and does NOT send EndSession.
	intrRes := callOK(t, taskTool, `{"goal":"Type in Calculator","domain":"screen","target":"laptop","vision":false}`)
	if !strings.Contains(intrRes.Content, "status=interrupted") {
		t.Fatalf("expected status=interrupted, got %q", intrRes.Content)
	}
	mu.Lock()
	afterIntrEnd := screenEndCount
	mu.Unlock()
	if afterIntrEnd != 1 {
		t.Fatalf("screenEndCount after interrupted run = %d, want unchanged 1", afterIntrEnd)
	}
}

type stepRecord struct {
	action string
	args   string
	result string
	dur    time.Duration
	ok     bool
}

type syncBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestUITaskObservabilityCallbacks(t *testing.T) {
	t.Parallel()

	type tagKey struct{}
	nestMem := nesttest.New()
	nestMem.Connect(nesttest.Peer{
		Tabs: []ui.Tab{{ID: "t1", URL: "https://example.com", Title: "Home", Active: true}},
		BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
			if req.Op == ui.TabsOpen {
				return []ui.Tab{{ID: "t2", URL: req.URL, Title: "data:image/png;base64,TAB_TITLE_SECRET", Active: true}}, nil
			}
			return []ui.Tab{{ID: "t1", URL: "https://example.com", Title: "Home", Active: true}}, nil
		},
		BrowserSnapshot: ui.Snapshot{ID: "bs1", Title: "Home", URL: "https://example.com"},
		BrowserActResult: ui.ActResult{
			Completed: 1,
			Snapshot:  ui.Snapshot{ID: "bs2", Title: "After", URL: "https://example.com/after"},
		},
		Windows: []ui.Window{{ID: "w1", Title: "Desk", App: "app", Focused: true}},
		ScreenSnapshot: ui.Snapshot{
			ID:    "ss1",
			Title: "Desk",
			JPEG:  []byte{0xff, 0xd8, 0xff},
		},
		ScreenActResult: ui.ActResult{
			Completed: 1,
			Snapshot:  ui.Snapshot{ID: "ss2", Title: "Desk"},
		},
	})

	var (
		mu          sync.Mutex
		wrappedList []string
		wrappedHits []string
		stepRecords []stepRecord
		tagCalls    atomic.Int32
		engineCalls atomic.Int32
		seenTags    []int32
	)
	wrapTool := func(tl tools.Tool) tools.Tool {
		mu.Lock()
		wrappedList = append(wrappedList, tl.Name)
		mu.Unlock()
		orig := tl.Call
		tl.Call = func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			mu.Lock()
			wrappedHits = append(wrappedHits, tl.Name)
			mu.Unlock()
			if tl.Name == "screen_windows" && strings.Contains(string(raw), "HARD_ERR") {
				return tools.Result{}, errors.New("boom data:image/png;base64,HARD_SECRET")
			}
			return orig(ctx, raw)
		}
		return tl
	}
	tagStep := func(ctx context.Context) context.Context {
		n := tagCalls.Add(1)
		return context.WithValue(ctx, tagKey{}, n)
	}
	onStep := func(_ context.Context, action, argsSummary, resultSummary string, dur time.Duration, ok bool) {
		mu.Lock()
		stepRecords = append(stepRecords, stepRecord{
			action: action,
			args:   argsSummary,
			result: resultSummary,
			dur:    dur,
			ok:     ok,
		})
		mu.Unlock()
	}

	taskTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser: nestMem,
		NestScreen:  nestMem,
		NestExec:    nestMem,
		WrapTool:    wrapTool,
		TagStep:     tagStep,
		OnStep:      onStep,
		CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			call := engineCalls.Add(1)
			tag, ok := ctx.Value(tagKey{}).(int32)
			if !ok {
				return engine.Reply{}, errors.New("missing TagStep value in context")
			}
			mu.Lock()
			seenTags = append(seenTags, tag)
			mu.Unlock()
			if call == 1 {
				return engine.Reply{}, fmt.Errorf("rejected: %w", engine.ErrMediaUnsupported)
			}
			if _, callErr := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"open","url":"https://example.com/new"}`)); callErr != nil {
				return engine.Reply{}, callErr
			}
			if _, callErr := req.Tools.Call(ctx, "browser_act", json.RawMessage(`{"steps":[{"kind":"click","ref":"@e7","x":12,"y":34}]}`)); callErr != nil {
				return engine.Reply{}, callErr
			}
			if _, callErr := req.Tools.Call(ctx, "screen_snapshot", json.RawMessage(`{"window_id":"w1","vision":true}`)); callErr != nil {
				return engine.Reply{}, callErr
			}
			if _, callErr := req.Tools.Call(ctx, "screen_act", json.RawMessage(`{"steps":[{"kind":"press","key":"Enter","modifiers":["Control"]}]}`)); callErr != nil {
				return engine.Reply{}, callErr
			}
			if _, callErr := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"`+strings.Repeat("x", 150)+`"}`)); callErr != nil {
				return engine.Reply{}, callErr
			}
			if _, callErr := req.Tools.Call(ctx, "screen_windows", json.RawMessage(`"bad_args"`)); callErr != nil {
				return engine.Reply{}, callErr
			}
			if _, callErr := req.Tools.Call(ctx, "screen_windows", json.RawMessage(`{"focus_window_id":"HARD_ERR","image_base64":"TOP_B64"}`)); callErr == nil {
				return engine.Reply{}, errors.New("expected hard error from wrapped screen_windows")
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
		}),
	})
	if err != nil {
		t.Fatalf("UITaskTool() error = %v", err)
	}

	res := callOK(t, taskTool, `{"goal":"Exercise callbacks","domain":"all","vision":true}`)
	if !strings.Contains(res.Content, "status=completed") || !strings.Contains(res.Content, "vision=false") {
		t.Fatalf("unexpected result content: %q", res.Content)
	}
	if strings.Contains(res.Content, "last_steps:") {
		t.Fatalf("completed result must omit last_steps: %q", res.Content)
	}

	mu.Lock()
	gotWrapped := slices.Clone(wrappedList)
	gotHits := slices.Clone(wrappedHits)
	gotRecords := slices.Clone(stepRecords)
	gotTags := slices.Clone(seenTags)
	mu.Unlock()

	for _, name := range []string{"browser_tabs", "browser_snapshot", "browser_act", "screen_windows", "screen_snapshot", "screen_act", "host_exec"} {
		if !slices.Contains(gotWrapped, name) {
			t.Fatalf("WrapTool did not wrap %q; wrapped=%v", name, gotWrapped)
		}
		if !slices.Contains(gotHits, name) {
			t.Fatalf("wrapped tool %q was never invoked; hits=%v", name, gotHits)
		}
	}
	if !slices.Equal(gotTags, []int32{1, 2}) || tagCalls.Load() != 2 {
		t.Fatalf("TagStep calls/tags = (%d, %v), want (2, [1 2])", tagCalls.Load(), gotTags)
	}
	if len(gotRecords) != 7 {
		t.Fatalf("OnStep count = %d (%+v), want 7", len(gotRecords), gotRecords)
	}
	for i, rec := range gotRecords {
		if rec.dur < 0 {
			t.Fatalf("record %d (%s) dur = %v, want >= 0", i, rec.action, rec.dur)
		}
		for _, forbidden := range []string{"TAB_TITLE_SECRET", "TOP_B64", "HARD_SECRET", "data:image/"} {
			if strings.Contains(rec.args, forbidden) || strings.Contains(rec.result, forbidden) {
				t.Fatalf("record %d (%s) leaked %q: args=%q result=%q", i, rec.action, forbidden, rec.args, rec.result)
			}
		}
	}
	if gotRecords[0].action != "browser_tabs" || !gotRecords[0].ok ||
		!strings.Contains(gotRecords[0].args, "op=open") ||
		!strings.Contains(gotRecords[0].args, "target=nest") ||
		!strings.Contains(gotRecords[0].args, "url=https://example.com/new") ||
		!strings.Contains(gotRecords[0].result, "[redacted]") {
		t.Fatalf("record 0 (browser_tabs) = %+v", gotRecords[0])
	}
	if gotRecords[1].action != "browser_act" || !gotRecords[1].ok || !strings.Contains(gotRecords[1].args, "@e7") || !strings.Contains(gotRecords[1].args, "(12,34)") {
		t.Fatalf("record 1 (browser_act) = %+v", gotRecords[1])
	}
	if gotRecords[2].action != "screen_snapshot" || !gotRecords[2].ok ||
		!strings.Contains(gotRecords[2].args, "target=nest") ||
		!strings.Contains(gotRecords[2].args, "window_id=w1") ||
		strings.Contains(gotRecords[2].args, "vision=") {
		t.Fatalf("record 2 (screen_snapshot) = %+v", gotRecords[2])
	}
	if gotRecords[3].action != "screen_act" || !gotRecords[3].ok || !strings.Contains(gotRecords[3].args, "key=Enter") || !strings.Contains(gotRecords[3].args, "modifiers=[Control]") {
		t.Fatalf("record 3 (screen_act) = %+v", gotRecords[3])
	}
	wantCmd := `command="` + strings.Repeat("x", 120) + `..."`
	if gotRecords[4].action != "host_exec" || !strings.Contains(gotRecords[4].args, wantCmd) {
		t.Fatalf("record 4 (host_exec) args = %q, want %q", gotRecords[4].args, wantCmd)
	}
	if gotRecords[5].action != "screen_windows" || gotRecords[5].ok || !strings.Contains(gotRecords[5].result, "error:") {
		t.Fatalf("record 5 (invalid args) = %+v", gotRecords[5])
	}
	if gotRecords[6].action != "screen_windows" || gotRecords[6].ok ||
		!strings.Contains(gotRecords[6].args, "target=nest") ||
		!strings.HasPrefix(gotRecords[6].result, "error: boom ") ||
		!strings.Contains(gotRecords[6].result, "[redacted]") {
		t.Fatalf("record 6 (hard err) = %+v", gotRecords[6])
	}
}

func TestUITaskSafeStepSummaryTable(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		raw        string
		wantSub    []string
		forbidSub  []string
		checkExact bool
		wantExact  string
		checkTrunc bool
	}{
		{
			name:      "browser_act_keeps_refs_coords_selector_keys_and_drops_media",
			raw:       `{"steps":[{"kind":"click","ref":"@e4","to_ref":"@e5","x":120,"y":240,"to_x":300,"to_y":400,"selector":"#btn","key":"Enter","keys":["Control","a"],"modifiers":["Shift"],"url":"https://example.com/path","text":"` + strings.Repeat("t", 120) + `","image":"RAW_IMG","image_base64":"RAW_B64","data_url":"data:image/png;base64,RAW_URI","screenshot":"RAW_SHOT"}]}`,
			wantSub:   []string{"target=nest", "click", "@e4", "to=@e5", "(120,240)", "to=(300,400)", "selector=#btn", "key=Enter", "keys=[Control,a]", "modifiers=[Shift]", "url=https://example.com/path", `text="` + strings.Repeat("t", 80) + `..."`},
			forbidSub: []string{"RAW_IMG", "RAW_B64", "RAW_URI", "RAW_SHOT", "data:image/"},
		},
		{
			name:    "op_tab_id_window_id_fields",
			raw:     `{"op":"activate","tab_id":"tab-9","window_id":"win-3"}`,
			wantSub: []string{"op=activate", "target=nest", "tab_id=tab-9", "window_id=win-3"},
		},
		{
			name:    "zero_and_string_coords_plus_partial_coord_omitted",
			raw:     `{"steps":[{"kind":"click","x":0,"y":0},{"kind":"hover","x":"10","y":"20"},{"kind":"move","x":99}]}`,
			wantSub: []string{"click (0,0)", "hover (10,20)", "move"},
		},
		{
			name:      "string_keys_flags_and_skipped_invalid_step_entries",
			raw:       `{"keys":"Control+s","modifiers":[123,""],"background":true,"keep_open":true,"vision":false,"steps":["not-a-map",{}]}`,
			wantSub:   []string{"keys=Control+s", "background=true", "keep_open=true", "vision=false"},
			forbidSub: []string{"not-a-map", "modifiers="},
		},
		{
			name:      "empty_list_and_command_truncated_to_120_bytes",
			raw:       `{"keys":[],"steps":[],"command":"` + strings.Repeat("c", 150) + `"}`,
			wantSub:   []string{`command="` + strings.Repeat("c", 120) + `..."`},
			forbidSub: []string{strings.Repeat("c", 121), "keys=[]"},
		},
		{
			name:      "data_image_and_base64_uris_redacted_in_string_fields",
			raw:       `{"url":"DATA:IMAGE/PNG;BASE64,UPPER_SECRET","text":"pre data:audio/wav;base64,AUDIO_SECRET mid ;base64,RAW_SECRET post"}`,
			wantSub:   []string{"url=[redacted]", `text="pre [redacted] mid [redacted] post"`},
			forbidSub: []string{"UPPER_SECRET", "AUDIO_SECRET", "RAW_SECRET", ";base64,", "DATA:IMAGE/"},
		},
		{
			name:      "multibyte_utf8_stroke_a_before_media_marker",
			raw:       `{"text":"` + strings.Repeat("Ⱥ", 30) + `data:image/png;base64,X"}`,
			wantSub:   []string{strings.Repeat("Ⱥ", 30) + "[redacted]"},
			forbidSub: []string{"data:image/", ";base64,", ",X"},
		},
		{
			name:      "turkish_dotted_i_before_media_marker",
			raw:       `{"text":"İİİİ foo data:image/png;base64,SECRET bar"}`,
			wantSub:   []string{`text="İİİİ foo [redacted] bar"`},
			forbidSub: []string{"SECRET", "data:image/"},
		},
		{
			name:      "invalid_utf8_bytes_before_media_marker",
			raw:       "\xff\xfe data:image/png;base64,INV_SECRET",
			wantSub:   []string{"[redacted]"},
			forbidSub: []string{"INV_SECRET", "data:image/"},
		},
		{
			name:       "summary_truncates_at_256_bytes_on_valid_utf8_boundary",
			raw:        `{"url":"` + strings.Repeat("Ж", 100) + `","command":"` + strings.Repeat("Д", 100) + `","text":"` + strings.Repeat("Я", 100) + `"}`,
			checkTrunc: true,
		},
		{
			name:      "nested_steps_capped_at_max_depth",
			raw:       `{"steps":[{"kind":"l1","steps":[{"kind":"l2","steps":[{"kind":"l3","steps":[{"kind":"DEEP_STOPPED"}]}]}]}]}`,
			wantSub:   []string{"l1", "l2", "l3"},
			forbidSub: []string{"DEEP_STOPPED"},
		},
		{
			name:      "only_media_keys_dropped",
			raw:       `{"image_base64":"ONLY_SECRET","screenshot":"SHOT_SECRET"}`,
			forbidSub: []string{"ONLY_SECRET", "SHOT_SECRET"},
		},
		{
			name:      "malformed_json_redacted",
			raw:       `"bad data:image/jpeg;base64,BAD_URI_SECRET"`,
			wantSub:   []string{"[redacted]"},
			forbidSub: []string{"BAD_URI_SECRET", "data:image/"},
		},
		{
			name:       "empty_raw_json",
			raw:        "",
			checkExact: true,
			wantExact:  "target=nest",
		},
		{
			name:       "whitespace_raw_json",
			raw:        "   \t\n  ",
			checkExact: true,
			wantExact:  "target=nest",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			nestMem := nesttest.New()
			nestMem.Connect(nesttest.Peer{})
			var captured string
			taskTool, err := uitools.UITaskTool(uitools.Config{
				NestBrowser: nestMem,
				WrapTool: func(tl tools.Tool) tools.Tool {
					tl.Call = func(context.Context, json.RawMessage) (tools.Result, error) {
						return tools.Result{Content: "ok"}, nil
					}
					return tl
				},
				OnStep: func(_ context.Context, action, argsSummary, _ string, _ time.Duration, _ bool) {
					if action == "browser_act" {
						captured = argsSummary
					}
				},
				CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
					if _, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(tc.raw)); err != nil {
						return engine.Reply{}, err
					}
					return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok")}, nil
				}),
			})
			if err != nil {
				t.Fatalf("UITaskTool() error = %v", err)
			}
			_ = callOK(t, taskTool, `{"goal":"Check summary","domain":"browser","vision":true}`)
			if tc.checkExact && captured != tc.wantExact {
				t.Errorf("summary = %q, want exact %q", captured, tc.wantExact)
			}
			if tc.checkTrunc {
				if len(captured) > 259 || !strings.HasSuffix(captured, "...") || !utf8.ValidString(captured) {
					t.Errorf("truncated summary len=%d validUTF8=%v val=%q", len(captured), utf8.ValidString(captured), captured)
				}
			}
			for _, want := range tc.wantSub {
				if !strings.Contains(captured, want) {
					t.Errorf("summary %q missing %q", captured, want)
				}
			}
			for _, forbid := range tc.forbidSub {
				if strings.Contains(captured, forbid) {
					t.Errorf("summary %q leaked %q", captured, forbid)
				}
			}
			if tc.name == "zero_and_string_coords_plus_partial_coord_omitted" && strings.Contains(captured, "(99") {
				t.Errorf("summary %q unexpectedly formatted partial coordinate", captured)
			}
		})
	}
}

func TestUITaskEndSessionUniqueIDsAndErrorLogging(t *testing.T) {
	t.Parallel()

	laptop := nodestest.Name(t, "laptop")
	var (
		mu         sync.Mutex
		screenIDs  []string
		browserIDs []string
	)
	recordID := func(dst *[]string, id string, endErr error) error {
		mu.Lock()
		*dst = append(*dst, id)
		mu.Unlock()
		return endErr
	}

	screenErr := errors.New("screen end boom")
	browserErr := errors.New("browser end boom")
	nestMem := nesttest.New()
	nestMem.Connect(nesttest.Peer{
		ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
			if req.EndSession {
				return nil, recordID(&screenIDs, req.RequestID, screenErr)
			}
			return nil, nil
		},
		BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
			if req.EndSession {
				return nil, recordID(&browserIDs, req.RequestID, browserErr)
			}
			return nil, nil
		},
	})
	nodesMem := nodestest.New()
	nodesMem.Connect(laptop, nodestest.Peer{
		ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
			if req.EndSession {
				return nil, recordID(&screenIDs, req.RequestID, screenErr)
			}
			return nil, nil
		},
		BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
			if req.EndSession {
				return nil, recordID(&browserIDs, req.RequestID, browserErr)
			}
			return nil, nil
		},
	})

	var logBuf syncBuf
	logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	taskTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser:  nestMem,
		NestScreen:   nestMem,
		NodesBrowser: nodesMem,
		NodesScreen:  nodesMem,
		CheapEngine:  enginetest.New(enginetest.Answer("done")),
		Log:          logger,
	})
	if err != nil {
		t.Fatalf("UITaskTool() error = %v", err)
	}

	_ = callOK(t, taskTool, `{"goal":"Nest end","domain":"all","vision":false}`)
	_ = callOK(t, taskTool, `{"goal":"Node end","domain":"all","target":"laptop","vision":false}`)

	mu.Lock()
	gotScreen := slices.Clone(screenIDs)
	gotBrowser := slices.Clone(browserIDs)
	mu.Unlock()
	if len(gotScreen) != 2 || len(gotBrowser) != 2 {
		t.Fatalf("end request counts = (screen=%d, browser=%d), want (2, 2)", len(gotScreen), len(gotBrowser))
	}
	seen := make(map[string]bool, 4)
	for _, id := range slices.Concat(gotScreen, gotBrowser) {
		if !strings.HasPrefix(id, "ui_task_end:") || len(id) <= len("ui_task_end:") {
			t.Fatalf("end request ID %q missing unique ui_task_end: suffix", id)
		}
		if seen[id] {
			t.Fatalf("duplicate end request ID %q", id)
		}
		seen[id] = true
	}
	logs := logBuf.String()
	for _, want := range []string{
		"ui_task: end screen session failed",
		"ui_task: end browser session failed",
		"target=nest",
		"target=laptop",
		"request_id=ui_task_end:",
		screenErr.Error(),
		browserErr.Error(),
	} {
		if !strings.Contains(logs, want) {
			t.Fatalf("cleanup logs %q missing %q", logs, want)
		}
	}

	// Nil logger ignores cleanup errors without panicking.
	nilLogTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser: nestMem,
		NestScreen:  nestMem,
		CheapEngine: enginetest.New(enginetest.Answer("done")),
	})
	if err != nil {
		t.Fatalf("UITaskTool(nil log) error = %v", err)
	}
	_ = callOK(t, nilLogTool, `{"goal":"Nest end silent","domain":"all","vision":false}`)

	// Successful cleanup emits zero logs even with a debug-level logger configured.
	okMem := nesttest.New()
	okMem.Connect(nesttest.Peer{})
	var okLogBuf syncBuf
	okTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser: okMem,
		NestScreen:  okMem,
		CheapEngine: enginetest.New(enginetest.Answer("done")),
		Log:         slog.New(slog.NewTextHandler(&okLogBuf, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		t.Fatalf("UITaskTool(ok log) error = %v", err)
	}
	_ = callOK(t, okTool, `{"goal":"Nest end ok","domain":"all","vision":false}`)
	if got := okLogBuf.String(); got != "" {
		t.Fatalf("expected no cleanup logs on success, got %q", got)
	}
}

func TestUITaskFormatResultUsedVisionAndLastSteps(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		visionArg   bool
		maxSteps    int
		stepCount   int
		returnBlob  bool
		reply       string
		wantSub     []string
		forbidSub   []string
		wantErrStep bool
	}{
		{
			name:       "vision_allowed_but_unused_reports_false",
			visionArg:  true,
			maxSteps:   4,
			stepCount:  1,
			returnBlob: false,
			reply:      "done",
			wantSub:    []string{"status=completed", "vision=false"},
			forbidSub:  []string{"last_steps:"},
		},
		{
			name:       "completed_with_six_steps_omits_last_steps",
			visionArg:  true,
			maxSteps:   8,
			stepCount:  6,
			returnBlob: true,
			reply:      "done",
			wantSub:    []string{"status=completed", "vision=true"},
			forbidSub:  []string{"last_steps:"},
		},
		{
			name:       "max_steps_caps_last_steps_at_five_and_redacts_media",
			visionArg:  false,
			maxSteps:   6,
			stepCount:  7,
			returnBlob: false,
			reply:      "still working",
			wantSub:    []string{"status=max_steps_reached", "vision=false", "last_steps:", "step 2:", "step 6:", "[redacted]"},
			forbidSub:  []string{"step 1:", "SECRET_URI"},
		},
		{
			name:      "needs_owner_with_zero_steps_omits_last_steps",
			visionArg: false,
			maxSteps:  4,
			stepCount: 0,
			reply:     "[NEEDS_OWNER] enter 2FA",
			wantSub:   []string{"status=needs_owner", "vision=false"},
			forbidSub: []string{"last_steps:"},
		},
		{
			name:        "needs_owner_with_steps_includes_error_and_redaction_in_last_steps",
			visionArg:   false,
			maxSteps:    4,
			stepCount:   2,
			reply:       "[NEEDS_OWNER] solve captcha",
			wantSub:     []string{"status=needs_owner", "last_steps:", "step 1:", "step 2:", "error: click failed [redacted]"},
			forbidSub:   []string{"ERR_IMG", "data:image/"},
			wantErrStep: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var jpeg []byte
			if tc.returnBlob {
				jpeg = []byte{0xff, 0xd8, 0xff}
			}
			nestMem := nesttest.New()
			nestMem.Connect(nesttest.Peer{
				BrowserSnapshot: ui.Snapshot{ID: "s1", JPEG: jpeg},
				BrowserActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
					if tc.wantErrStep {
						return ui.ActResult{}, errors.New("click failed data:image/png;base64,ERR_IMG")
					}
					return ui.ActResult{Completed: 1, Snapshot: ui.Snapshot{ID: "s2", JPEG: jpeg}}, nil
				},
			})
			taskTool, err := uitools.UITaskTool(uitools.Config{
				NestBrowser: nestMem,
				CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
					for i := range tc.stepCount {
						raw := fmt.Sprintf(`{"steps":[{"kind":"click","ref":"@e%d","text":"data:image/png;base64,SECRET_URI"}]}`, i+1)
						if _, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(raw)); err != nil {
							return engine.Reply{}, err
						}
					}
					return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, tc.reply)}, nil
				}),
			})
			if err != nil {
				t.Fatalf("UITaskTool() error = %v", err)
			}
			res := callOK(t, taskTool, fmt.Sprintf(`{"goal":"Check format","domain":"browser","max_steps":%d,"vision":%t}`, tc.maxSteps, tc.visionArg))
			for _, want := range tc.wantSub {
				if !strings.Contains(res.Content, want) {
					t.Errorf("result %q missing %q", res.Content, want)
				}
			}
			for _, forbid := range tc.forbidSub {
				if strings.Contains(res.Content, forbid) {
					t.Errorf("result %q unexpectedly contains %q", res.Content, forbid)
				}
			}
		})
	}
}

// Pipeline: ui_task captures unmarked final screenshot before closing temporary tabs
func TestPipelineUITaskCapturesUnmarkedFinalScreenshotBeforeClosingTemporaryTabs(t *testing.T) {
	t.Parallel()

	cleanChartJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0xca, 0xfe}
	markedJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0xde, 0xad}

	var (
		mu             sync.Mutex
		openTabIDs     []string
		closedTabIDs   []string
		finalSnapMarks *bool
		finalSnapTabID string
		snapWhileOpen  bool
	)

	nestMem := nesttest.New()
	nestMem.Connect(nesttest.Peer{
		BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
			mu.Lock()
			defer mu.Unlock()
			switch req.Op {
			case ui.TabsOpen:
				openTabIDs = append(openTabIDs, "tv-tab")
				return []ui.Tab{{ID: "tv-tab", URL: req.URL, Title: "TradingView BTCUSDT", Active: true}}, nil
			case ui.TabsClose:
				openTabIDs = slices.DeleteFunc(openTabIDs, func(id string) bool { return id == req.TabID })
				closedTabIDs = append(closedTabIDs, req.TabID)
				return nil, nil
			case ui.TabsList, ui.TabsActivate:
				var out []ui.Tab
				for _, id := range openTabIDs {
					out = append(out, ui.Tab{ID: id, URL: "https://s.tradingview.com/widgetembed/", Title: "TradingView BTCUSDT", Active: true})
				}
				return out, nil
			}
			return nil, nil
		},
		BrowserSnapshotFunc: func(_ context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
			mu.Lock()
			defer mu.Unlock()
			snap := ui.Snapshot{
				ID:    "snap-tv",
				URL:   "https://s.tradingview.com/widgetembed/?symbol=BYBIT%3ABTCUSDT.P",
				Title: "BTCUSDT.P Chart",
			}
			if req.Vision {
				marks := req.Marks
				finalSnapMarks = &marks
				finalSnapTabID = req.TabID
				snapWhileOpen = slices.Contains(openTabIDs, "tv-tab")
				if req.Marks {
					snap.JPEG = markedJPEG
				} else {
					snap.JPEG = cleanChartJPEG
				}
			}
			return snap, nil
		},
		BrowserActFunc: func(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
			return ui.ActResult{
				Completed: len(req.Steps),
				Snapshot:  ui.Snapshot{ID: "snap-wait", URL: "https://s.tradingview.com/widgetembed/?symbol=BYBIT%3ABTCUSDT.P", Title: "BTCUSDT.P Chart"},
			}, nil
		},
	})

	taskTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser: nestMem,
		CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"open","url":"https://s.tradingview.com/widgetembed/?symbol=BYBIT%3ABTCUSDT.P"}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(`{"steps":[{"kind":"wait","timeout_ms":2500}]}`)); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "BTCUSDT daily chart rendered.")}, nil
		}),
	})
	if err != nil {
		t.Fatalf("UITaskTool() error = %v", err)
	}

	// Default capture_screenshot=false attaches zero outer blobs.
	defaultRes := callOK(t, taskTool, `{"goal":"Open BTCUSDT chart","domain":"browser","vision":false}`)
	if len(defaultRes.Blobs) != 0 {
		t.Fatalf("default capture_screenshot=false returned %d blobs, want 0", len(defaultRes.Blobs))
	}

	// capture_screenshot=true captures an unmarked (marks=false) final JPEG while tv-tab is still open, even with vision=false during intermediate steps, and then auto-closes tv-tab.
	mu.Lock()
	closedTabIDs = nil
	finalSnapMarks = nil
	snapWhileOpen = false
	mu.Unlock()

	captRes := callOK(t, taskTool, `{"goal":"Open BTCUSDT chart","domain":"browser","vision":false,"capture_screenshot":true}`)
	if len(captRes.Blobs) != 1 {
		t.Fatalf("capture_screenshot=true returned %d blobs, want 1 (%+v)", len(captRes.Blobs), captRes)
	}
	if !bytes.Equal(captRes.Blobs[0].Data, cleanChartJPEG) || captRes.Blobs[0].MimeType != "image/jpeg" {
		t.Fatalf("captured blob = %+v, want unmarked cleanChartJPEG", captRes.Blobs[0])
	}
	mu.Lock()
	gotMarks := finalSnapMarks
	gotTabID := finalSnapTabID
	gotWhileOpen := snapWhileOpen
	gotClosed := slices.Clone(closedTabIDs)
	mu.Unlock()
	if gotMarks == nil || *gotMarks {
		t.Fatalf("finalSnapMarks = %v, want false", gotMarks)
	}
	if gotTabID != "tv-tab" {
		t.Fatalf("finalSnapTabID = %q, want tv-tab", gotTabID)
	}
	if !gotWhileOpen {
		t.Fatal("expected final screenshot to be captured BEFORE auto-closing tv-tab")
	}
	if !slices.Equal(gotClosed, []string{"tv-tab"}) {
		t.Fatalf("closedTabIDs = %v, want [tv-tab]", gotClosed)
	}

	// Sub-cases: non-completed status skips final screenshot; closed active tab falls back to active tab; domain=all after screen step snapshots active window before closing it; snapshot failure degrades gracefully.
	t.Run("needs_owner_skips_final_screenshot", func(t *testing.T) {
		t.Parallel()
		snapCalls := 0
		mem := nesttest.New()
		mem.Connect(nesttest.Peer{
			BrowserSnapshotFunc: func(_ context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
				if req.Vision {
					snapCalls++
				}
				return ui.Snapshot{ID: "s1", JPEG: cleanChartJPEG}, nil
			},
		})
		tl, err := uitools.UITaskTool(uitools.Config{
			NestBrowser: mem,
			CheapEngine: enginetest.New(enginetest.Answer("[NEEDS_OWNER] login required")),
		})
		if err != nil {
			t.Fatal(err)
		}
		res := callOK(t, tl, `{"goal":"Check gated chart","domain":"browser","capture_screenshot":true}`)
		if len(res.Blobs) != 0 || snapCalls != 0 || !strings.Contains(res.Content, "status=needs_owner") {
			t.Fatalf("needs_owner result = %+v, snapCalls=%d", res, snapCalls)
		}
	})

	t.Run("manually_closed_tab_clears_active_tab_id_and_snapshot_error_is_best_effort", func(t *testing.T) {
		t.Parallel()
		var seenTabID string
		failVision := false
		mem := nesttest.New()
		mem.Connect(nesttest.Peer{
			BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
				if req.Op == ui.TabsOpen {
					return []ui.Tab{{ID: "temp-1", URL: req.URL, Active: true}}, nil
				}
				return nil, nil
			},
			BrowserSnapshotFunc: func(_ context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
				if req.Vision {
					seenTabID = req.TabID
					if failVision {
						return ui.Snapshot{}, errors.New("no tabs left")
					}
					return ui.Snapshot{ID: "s-fallback", Title: "Fallback Tab", URL: "https://fallback.example", JPEG: cleanChartJPEG}, nil
				}
				return ui.Snapshot{ID: "s0"}, nil
			},
		})
		tl, err := uitools.UITaskTool(uitools.Config{
			NestBrowser: mem,
			CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
				if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"open","url":"https://tv.example"}`)); err != nil {
					return engine.Reply{}, err
				}
				if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"close","tab_id":"temp-1"}`)); err != nil {
					return engine.Reply{}, err
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		res := callOK(t, tl, `{"goal":"Open and close","domain":"browser","capture_screenshot":true}`)
		if seenTabID != "" || len(res.Blobs) != 1 || !strings.Contains(res.Content, "title: Fallback Tab") {
			t.Fatalf("fallback capture = (tab=%q, blobs=%d, content=%q)", seenTabID, len(res.Blobs), res.Content)
		}
		failVision = true
		resErr := callOK(t, tl, `{"goal":"Open and close","domain":"browser","capture_screenshot":true}`)
		if len(resErr.Blobs) != 0 || !strings.Contains(resErr.Content, "status=completed") {
			t.Fatalf("best-effort error capture = %+v", resErr)
		}
	})

	t.Run("domain_all_screen_captures_unmarked_window_before_close", func(t *testing.T) {
		t.Parallel()
		screenJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x77}
		var (
			snapWinID     string
			snapMarks     *bool
			closedWindows []string
			snappedBefore bool
		)
		mem := nesttest.New()
		mem.Connect(nesttest.Peer{
			ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
				if len(req.CloseWindowIDs) > 0 {
					closedWindows = append(closedWindows, req.CloseWindowIDs...)
				}
				return []ui.Window{{ID: "win-app", App: "ChartApp", Title: "Desktop Chart", Focused: true}}, nil
			},
			ScreenSnapshotFunc: func(_ context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
				if req.Vision {
					snapWinID = req.WindowID
					m := req.Marks
					snapMarks = &m
					snappedBefore = len(closedWindows) == 0
					return ui.Snapshot{ID: "win-snap", Title: "Desktop Chart", JPEG: screenJPEG}, nil
				}
				return ui.Snapshot{ID: "win-snap-text", Title: "Desktop Chart"}, nil
			},
			ScreenActFunc: func(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{Completed: len(req.Steps), Snapshot: ui.Snapshot{ID: "win-act"}}, nil
			},
		})
		tl, err := uitools.UITaskTool(uitools.Config{
			NestBrowser: mem,
			NestScreen:  mem,
			CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
				if _, err := req.Tools.Call(ctx, "screen_windows", json.RawMessage(`{}`)); err != nil {
					return engine.Reply{}, err
				}
				if _, err := req.Tools.Call(ctx, "screen_act", json.RawMessage(`{"window_id":"win-app","steps":[{"kind":"wait","timeout_ms":100}]}`)); err != nil {
					return engine.Reply{}, err
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "desktop chart ready")}, nil
			}),
		})
		if err != nil {
			t.Fatal(err)
		}
		res := callOK(t, tl, `{"goal":"Capture desktop chart","domain":"all","capture_screenshot":true}`)
		if len(res.Blobs) != 1 || !bytes.Equal(res.Blobs[0].Data, screenJPEG) {
			t.Fatalf("screen capture blobs = %+v", res.Blobs)
		}
		if snapWinID != "win-app" || snapMarks == nil || *snapMarks || !snappedBefore {
			t.Fatalf("screen capture meta = (win=%q, marks=%v, before=%t)", snapWinID, snapMarks, snappedBefore)
		}
	})
}

func TestUITaskObservabilityRealWrapToolEmitsInsideActiveWrapperContext(t *testing.T) {
	t.Parallel()

	type wrapCtxKey struct{}
	var (
		mu      sync.Mutex
		records []stepRecord
		inWrap  []bool
	)
	nestMem := nesttest.New()
	nestMem.Connect(nesttest.Peer{
		Windows: []ui.Window{{ID: "w1", Title: "Desk", App: "app", Focused: true}},
		ScreenActFunc: func(_ context.Context, req ui.ActRequest) (ui.ActResult, error) {
			if len(req.Steps) > 0 && req.Steps[0].Key == "BOOM" {
				return ui.ActResult{}, errors.New("backend crashed")
			}
			return ui.ActResult{Completed: 1, Snapshot: ui.Snapshot{ID: "s1", Title: "Desk"}}, nil
		},
	})
	wrapTool := func(tl tools.Tool) tools.Tool {
		orig := tl.Call
		tl.Call = func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			active := true
			wrappedCtx := context.WithValue(ctx, wrapCtxKey{}, &active)
			res, err := orig(wrappedCtx, raw)
			active = false
			return res, err
		}
		return tl
	}
	onStep := func(ctx context.Context, action, argsSummary, resultSummary string, dur time.Duration, ok bool) {
		activePtr, hasKey := ctx.Value(wrapCtxKey{}).(*bool)
		mu.Lock()
		records = append(records, stepRecord{action: action, args: argsSummary, result: resultSummary, dur: dur, ok: ok})
		inWrap = append(inWrap, hasKey && activePtr != nil && *activePtr)
		mu.Unlock()
	}

	taskTool, err := uitools.UITaskTool(uitools.Config{
		NestScreen: nestMem,
		WrapTool:   wrapTool,
		OnStep:     onStep,
		CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if _, callErr := req.Tools.Call(ctx, "screen_act", json.RawMessage(`{"window_id":"w1","steps":[{"kind":"press","key":"Return"}]}`)); callErr != nil {
				return engine.Reply{}, callErr
			}
			// screen_act translates RPC error into IsError Result; also trigger hard error via wrapped tool below.
			if res, callErr := req.Tools.Call(ctx, "screen_act", json.RawMessage(`{"window_id":"w1","steps":[{"kind":"press","key":"BOOM"}]}`)); callErr != nil || !res.IsError {
				return engine.Reply{}, fmt.Errorf("expected tool IsError result, got (%+v, %w)", res, callErr)
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = callOK(t, taskTool, `{"goal":"Verify in-span OnStep","domain":"screen","vision":false}`)

	mu.Lock()
	gotRecords := slices.Clone(records)
	gotInWrap := slices.Clone(inWrap)
	mu.Unlock()

	if len(gotRecords) != 2 || !slices.Equal(gotInWrap, []bool{true, true}) {
		t.Fatalf("records=%+v inWrap=%v, want 2 records both emitted while outer WrapTool is still active", gotRecords, gotInWrap)
	}
	if !gotRecords[0].ok || gotRecords[1].ok {
		t.Fatalf("records ok flags = (%v, %v), want (true, false)", gotRecords[0].ok, gotRecords[1].ok)
	}
}

func isPostLaunchWindowReq(reqID string) bool {
	return strings.HasPrefix(reqID, "host_exec_poll:") || strings.HasPrefix(reqID, "host_exec_focus:")
}

func TestHostExecColdLaunchPollsUntilRichAccessibilityTreeOrBudget(t *testing.T) {
	t.Parallel()

	t.Run("electron_cold_launch_waits_past_container_only_iframes_until_interactive_controls", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			var (
				mu           sync.Mutex
				snapAttempts int
			)
			mem := nesttest.New()
			mem.Connect(nesttest.Peer{
				ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
					if !isPostLaunchWindowReq(req.RequestID) {
						return []ui.Window{{ID: "0x1", App: "shell", Title: "Desktop"}}, nil
					}
					return []ui.Window{
						{ID: "0x1", App: "shell", Title: "Desktop"},
						{ID: "0x4e00004", App: "obsidian", Title: "Obsidian", Focused: true},
					}, nil
				},
				ScreenSnapshotFunc: func(_ context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
					if req.WindowID != "0x4e00004" {
						return ui.Snapshot{ID: "root"}, nil
					}
					mu.Lock()
					snapAttempts++
					n := snapAttempts
					mu.Unlock()
					switch n {
					case 1:
						return ui.Snapshot{
							ID:       "frame-only",
							Title:    "Obsidian",
							Elements: []ui.Element{{Ref: "@e1", Role: "frame", Name: "Obsidian"}},
						}, nil
					case 2:
						return ui.Snapshot{
							ID:    "doc-shell-2",
							Title: "Obsidian",
							Elements: []ui.Element{
								{Ref: "@e1", Role: "frame", Name: "Obsidian"},
								{Ref: "@e2", Role: "document web", Name: "Obsidian"},
							},
						}, nil
					case 3:
						// Exact live Obsidian poll[3]: 4 elements (>= 3), ALL bare iframe/document containers!
						return ui.Snapshot{
							ID:    "empty-iframes-4",
							Title: "Obsidian",
							Elements: []ui.Element{
								{Ref: "@e1", Role: "frame", Name: "Obsidian"},
								{Ref: "@e2", Role: "document web", Name: "Obsidian"},
								{Ref: "@e3", Role: "internal frame", Name: ""},
								{Ref: "@e4", Role: "document web", Name: ""},
							},
						}, nil
					case 4:
						// All 12 structural AT-SPI2/Web container roles (mixed case + whitespace) + blank role/name node.
						return ui.Snapshot{
							ID:    "all-containers-13",
							Title: "Obsidian",
							Elements: []ui.Element{
								{Ref: "@e1", Role: " Frame ", Name: "Obsidian"},
								{Ref: "@e2", Role: "WINDOW", Name: "Obsidian"},
								{Ref: "@e3", Role: "Application", Name: "Obsidian"},
								{Ref: "@e4", Role: "  Document Web ", Name: "Obsidian"},
								{Ref: "@e5", Role: "DOCUMENT", Name: ""},
								{Ref: "@e6", Role: "Internal Frame", Name: ""},
								{Ref: "@e7", Role: "Panel", Name: "root"},
								{Ref: "@e8", Role: "Filler", Name: ""},
								{Ref: "@e9", Role: "Scroll Pane", Name: ""},
								{Ref: "@e10", Role: "Viewport", Name: ""},
								{Ref: "@e11", Role: "Root Pane", Name: ""},
								{Ref: "@e12", Role: "Layered Pane", Name: ""},
								{Ref: "@e13", Role: "   ", Name: "   "},
							},
						}, nil
					default:
						// Real interactive controls appear (fewer elements than the 13-container splash, verifying ready wins immediately).
						return ui.Snapshot{
							ID:    "vault-ready",
							Title: "Vault - Obsidian",
							Elements: []ui.Element{
								{Ref: "@e1", Role: "frame", Name: "Obsidian"},
								{Ref: "@e2", Role: "push button", Name: "New note"},
								{Ref: "@e3", Role: "tree item", Name: "Daily Notes"},
							},
						}, nil
					}
				},
			})

			tl, err := uitools.UITaskTool(uitools.Config{
				NestScreen: mem,
				NestExec:   mem,
				CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
					res, callErr := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"obsidian","background":true,"keep_open":true}`))
					if callErr != nil || res.IsError {
						return engine.Reply{}, fmt.Errorf("host_exec = (%+v, %w)", res, callErr)
					}
					if !strings.Contains(res.Content, "vault-ready") || !strings.Contains(res.Content, "Daily Notes") {
						return engine.Reply{}, fmt.Errorf("expected mounted vault tree in host_exec output, got %q", res.Content)
					}
					return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Obsidian ready")}, nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			_ = callOK(t, tl, `{"goal":"Launch Obsidian","domain":"screen","keep_opened_apps":true,"vision":false}`)
			elapsed := time.Since(start)
			mu.Lock()
			gotAttempts := snapAttempts
			mu.Unlock()
			if gotAttempts != 5 || elapsed != 1200*time.Millisecond {
				t.Fatalf("attempts=%d elapsed=%v, want 5 attempts and exact 1200ms (4 * 300ms)", gotAttempts, elapsed)
			}
		})
	})

	t.Run("synthetic_named_elements_without_role_return_immediately_at_0ms", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			var snapAttempts atomic.Int32
			mem := nesttest.New()
			mem.Connect(nesttest.Peer{
				ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
					if !isPostLaunchWindowReq(req.RequestID) {
						return nil, nil
					}
					return []ui.Window{{ID: "0x55", App: "custom", Title: "Custom", Focused: true}}, nil
				},
				ScreenSnapshotFunc: func(_ context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
					if req.WindowID != "0x55" {
						return ui.Snapshot{}, nil
					}
					snapAttempts.Add(1)
					return ui.Snapshot{
						ID:    "named-roleless-ready",
						Title: "Custom",
						Elements: []ui.Element{
							{Ref: "@e1", Role: "frame", Name: "Custom"},
							{Ref: "@e2", Role: "  ", Name: "   "},
							{Ref: "@e3", Role: "  ", Name: "Open Vault"},
						},
					}, nil
				},
			})
			tl, err := uitools.UITaskTool(uitools.Config{
				NestScreen: mem,
				NestExec:   mem,
				CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
					res, callErr := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"custom","background":true,"keep_open":true}`))
					if callErr != nil || res.IsError || !strings.Contains(res.Content, "named-roleless-ready") {
						return engine.Reply{}, fmt.Errorf("host_exec = (%+v, %w)", res, callErr)
					}
					return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok")}, nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			_ = callOK(t, tl, `{"goal":"Launch custom","domain":"screen","keep_opened_apps":true,"vision":false}`)
			if snapAttempts.Load() != 1 || time.Since(start) != 0 {
				t.Fatalf("attempts=%d elapsed=%v, want 1 attempt at exact 0ms", snapAttempts.Load(), time.Since(start))
			}
		})
	})

	t.Run("exhausts_10_attempts_at_2700ms_and_keeps_richest_equal_snapshot", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			var (
				mu           sync.Mutex
				snapAttempts int
			)
			mem := nesttest.New()
			mem.Connect(nesttest.Peer{
				ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
					if !isPostLaunchWindowReq(req.RequestID) {
						return nil, nil
					}
					return []ui.Window{{ID: "0x77", App: "minimal", Title: "Minimal", Focused: true}}, nil
				},
				ScreenSnapshotFunc: func(_ context.Context, req ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
					if req.WindowID != "0x77" {
						return ui.Snapshot{}, nil
					}
					mu.Lock()
					snapAttempts++
					n := snapAttempts
					mu.Unlock()
					switch n {
					case 1:
						return ui.Snapshot{
							ID:    "two-v1",
							Title: "Minimal",
							Elements: []ui.Element{
								{Ref: "@e1", Role: "button", Name: "OK"},
								{Ref: "@e2", Role: "button", Name: "Cancel"},
							},
						}, nil
					case 2:
						// Equal element count (2 >= 2) updates bestSnap to fresh snapshot ID "two-v2".
						return ui.Snapshot{
							ID:    "two-v2",
							Title: "Minimal",
							Elements: []ui.Element{
								{Ref: "@e1", Role: "button", Name: "OK"},
								{Ref: "@e2", Role: "button", Name: "Cancel"},
							},
						}, nil
					default:
						// Smaller element count (0 < 2) must NOT overwrite bestSnap "two-v2".
						return ui.Snapshot{ID: "transient-empty", Title: "Minimal"}, nil
					}
				},
			})

			tl, err := uitools.UITaskTool(uitools.Config{
				NestScreen: mem,
				NestExec:   mem,
				CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
					res, callErr := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"minimal","background":true,"keep_open":true}`))
					if callErr != nil || res.IsError {
						return engine.Reply{}, fmt.Errorf("host_exec = (%+v, %w)", res, callErr)
					}
					if !strings.Contains(res.Content, "two-v2") {
						return engine.Reply{}, fmt.Errorf("expected preserved two-v2 snapshot, got %q", res.Content)
					}
					return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			_ = callOK(t, tl, `{"goal":"Launch minimal app","domain":"screen","keep_opened_apps":true,"vision":false}`)
			elapsed := time.Since(start)
			mu.Lock()
			gotAttempts := snapAttempts
			mu.Unlock()
			if gotAttempts != 10 || elapsed != 2700*time.Millisecond {
				t.Fatalf("attempts=%d elapsed=%v, want 10 attempts and exact 2700ms (9 * 300ms)", gotAttempts, elapsed)
			}
		})
	})

	t.Run("transient_error_after_initial_snapshot_preserves_best_and_initial_error_stops_immediately", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			var (
				mu           sync.Mutex
				mode         int
				snapAttempts int
			)
			mem := nesttest.New()
			mem.Connect(nesttest.Peer{
				ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
					mu.Lock()
					m := mode
					mu.Unlock()
					if !isPostLaunchWindowReq(req.RequestID) {
						return nil, nil
					}
					return []ui.Window{{ID: fmt.Sprintf("0x8%d", m), App: "app", Title: "App", Focused: true}}, nil
				},
				ScreenSnapshotFunc: func(context.Context, ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
					mu.Lock()
					snapAttempts++
					n := snapAttempts
					m := mode
					mu.Unlock()
					if m == 0 {
						return ui.Snapshot{}, errors.New("at-spi bus offline")
					}
					if n == 1 {
						return ui.Snapshot{
							ID:       "partial-1",
							Title:    "App",
							Elements: []ui.Element{{Ref: "@e1", Role: "frame", Name: "App"}},
						}, nil
					}
					return ui.Snapshot{}, errors.New("transient focus loss")
				},
			})

			tl, err := uitools.UITaskTool(uitools.Config{
				NestScreen: mem,
				NestExec:   mem,
				CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
					res, callErr := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"app","background":true,"keep_open":true}`))
					if callErr != nil || res.IsError {
						return engine.Reply{}, fmt.Errorf("host_exec = (%+v, %w)", res, callErr)
					}
					return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, res.Content)}, nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}

			t0 := time.Now()
			res0 := callOK(t, tl, `{"goal":"Initial error","domain":"screen","keep_opened_apps":true,"vision":false}`)
			if time.Since(t0) != 0 || strings.Contains(res0.Content, "snapshot_id:") {
				t.Fatalf("mode 0 elapsed=%v content=%q, want 0ms without snapshot", time.Since(t0), res0.Content)
			}

			mu.Lock()
			mode = 1
			snapAttempts = 0
			mu.Unlock()

			t1 := time.Now()
			res1 := callOK(t, tl, `{"goal":"Transient error","domain":"screen","keep_opened_apps":true,"vision":false}`)
			if time.Since(t1) != 300*time.Millisecond || !strings.Contains(res1.Content, "partial-1") {
				t.Fatalf("mode 1 elapsed=%v content=%q, want 300ms preserving partial-1", time.Since(t1), res1.Content)
			}
		})
	})

	t.Run("context_cancellation_aborts_readiness_poll_immediately", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			defer cancel()

			mem := nesttest.New()
			mem.Connect(nesttest.Peer{
				ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
					if !isPostLaunchWindowReq(req.RequestID) {
						return nil, nil
					}
					return []ui.Window{{ID: "0xca", App: "app", Title: "App", Focused: true}}, nil
				},
				ScreenSnapshotFunc: func(context.Context, ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
					return ui.Snapshot{ID: "partial-cancel", Title: "App"}, nil
				},
			})

			tl, err := uitools.UITaskTool(uitools.Config{
				NestScreen: mem,
				NestExec:   mem,
				CheapEngine: enginetest.New(func(stepCtx context.Context, req engine.Request) (engine.Reply, error) {
					if _, callErr := req.Tools.Call(stepCtx, "host_exec", json.RawMessage(`{"command":"app","background":true,"keep_open":true}`)); callErr != nil {
						return engine.Reply{}, callErr
					}
					return engine.Reply{}, stepCtx.Err()
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			_, runErr := tl.Call(ctx, json.RawMessage(`{"goal":"Cancel mid-poll","domain":"screen","vision":false}`))
			if !errors.Is(runErr, context.DeadlineExceeded) || time.Since(start) != 50*time.Millisecond {
				t.Fatalf("runErr=%v elapsed=%v, want context.DeadlineExceeded at exact 50ms", runErr, time.Since(start))
			}
		})
	})

	t.Run("detached_node_command_grace_timeout_and_window_poll_exhaustion", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			laptop := nodestest.Name(t, "laptop")
			nodesMem := nodestest.New()
			var pollCalls atomic.Int32
			nodesMem.Connect(laptop, nodestest.Peer{
				ScreenWindowsFunc: func(_ context.Context, req ui.WindowsRequest) ([]ui.Window, error) {
					if isPostLaunchWindowReq(req.RequestID) {
						pollCalls.Add(1)
					}
					// Always return only the pre-existing window so all 45 windowPollAttempts exhaust without a new window.
					return []ui.Window{{ID: "0x01", App: "shell", Title: "Shell"}}, nil
				},
			})
			releaseExec := make(chan struct{})
			nodeExec := &fakeNodeExec{
				execFn: func(_ context.Context, _ nodes.Name, _ string, _ string, _ int32, _ string) (nodes.ExecResult, error) {
					<-releaseExec
					return nodes.ExecResult{}, nil
				},
			}
			var gotHostExec string
			tl, err := uitools.UITaskTool(uitools.Config{
				NodesScreen: nodesMem,
				NodesExec:   nodeExec,
				CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
					res, callErr := req.Tools.Call(ctx, "host_exec", json.RawMessage(`{"command":"obsidian","background":true,"keep_open":true}`))
					if callErr != nil || res.IsError {
						return engine.Reply{}, fmt.Errorf("host_exec = (%+v, %w)", res, callErr)
					}
					gotHostExec = res.Content
					return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "launched")}, nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			_ = callOK(t, tl, `{"goal":"Launch background daemonless GUI on node","domain":"screen","target":"laptop","keep_opened_apps":true,"vision":false}`)
			close(releaseExec)
			synctest.Wait()

			if gotHostExec != "spawned=true background=true" {
				t.Fatalf("gotHostExec = %q, want %q", gotHostExec, "spawned=true background=true")
			}
			if pollCalls.Load() != 45 {
				t.Fatalf("pollCalls = %d, want 45", pollCalls.Load())
			}
			// 80ms detachedWaitGrace + 44 * 60ms windowPollInterval = 2720ms virtual time (~0ms wall clock).
			if elapsed := time.Since(start); elapsed != 2720*time.Millisecond {
				t.Fatalf("virtual elapsed = %v, want 2720ms", elapsed)
			}
		})
	})
}
