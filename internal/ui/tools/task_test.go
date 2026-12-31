package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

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
		"vision=false",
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
					ID:       "calc-snap-1",
					Title:    "Calculator",
					Elements: []ui.Element{{Ref: "@e1", Role: "textbox", Name: "Equation"}},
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
					ID:       "warm-ready",
					Title:    "Calculator",
					Elements: []ui.Element{{Ref: "@e1", Role: "textbox", Name: "Display", Value: "0"}},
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
