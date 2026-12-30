package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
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

// Pipeline: ui_task executes multi-chunk browser workflows, pins target, and falls back to text-only on vision rejection
func TestPipelineUITaskExecutesMultiChunkBrowserWorkflowsPinsTargetAndFallsBackToTextOnlyOnVisionRejection(t *testing.T) {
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

	var snapSeq atomic.Int32
	nodeJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x42}
	nodesMem.Connect(laptop, nodestest.Peer{
		Tabs: []ui.Tab{{ID: "lt1", URL: "https://shop.example/search", Title: "Search", Active: true}},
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
		if req.Session != "" {
			return engine.Reply{}, fmt.Errorf("chunk %d passed non-empty Session %q", callIdx, req.Session)
		}
		listed, err := req.Tools.List(ctx)
		if err != nil {
			return engine.Reply{}, err
		}
		if len(listed) != 4 {
			return engine.Reply{}, fmt.Errorf("offered %d tools, want 3 browser tools + ui_finish", len(listed))
		}

		switch callIdx {
		case 1:
			// Inner call omits "target" and asks for vision=true; provider rejects media with typed engine.ErrMediaUnsupported.
			res, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{"vision":true}`))
			if err != nil {
				return engine.Reply{}, err
			}
			if len(res.Blobs) != 1 {
				return engine.Reply{}, fmt.Errorf("step 1 expected 1 vision blob before fallback, got %d", len(res.Blobs))
			}
			return engine.Reply{}, fmt.Errorf("the model provider answered 400: image_url rejected: %w", engine.ErrMediaUnsupported)
		case 2:
			// After ErrMediaUnsupported fallback, prompt carries snap-1 text without blobs, and inner calls strip vision/marks.
			prompt := req.Messages[len(req.Messages)-1]
			if prompt.HasBlobs() {
				return engine.Reply{}, errors.New("chunk 2 unexpectedly retained blob parts after vision fallback")
			}
			if !strings.Contains(prompt.Text(), "snapshot_id: snap-1") {
				return engine.Reply{}, fmt.Errorf("chunk 2 missing preserved snap-1 text: %q", prompt.Text())
			}
			// Call 1 in chunk 2 (total step 2): omits target — must pin to laptop.
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"list"}`)); err != nil {
				return engine.Reply{}, err
			}
			// Call 2 in chunk 2 (total step 3): tries vision=true, which must be stripped to false.
			act1, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(`{"vision":true,"steps":[{"kind":"fill","ref":"@e1","text":"kalash"}]}`))
			if err != nil {
				return engine.Reply{}, err
			}
			if len(act1.Blobs) != 0 {
				return engine.Reply{}, fmt.Errorf("act1 returned %d blobs after vision fallback, want 0", len(act1.Blobs))
			}
			// Call 3 in chunk 2 (total step 4): second act.
			if _, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(`{"steps":[{"kind":"click","ref":"@e2"}]}`)); err != nil {
				return engine.Reply{}, err
			}
			// Call 4 in chunk 2 exceeds chunk budget (3) and returns checkpoint notice without executing BrowserAct.
			chk, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(`{"steps":[{"kind":"click","ref":"@e2"}]}`))
			if err != nil {
				return engine.Reply{}, err
			}
			if !strings.Contains(chk.Content, "checkpoint") {
				return engine.Reply{}, fmt.Errorf("4th call in chunk = %q, want checkpoint yield", chk.Content)
			}
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, "click final confirmation button in next chunk"),
				Usage:   dialog.Usage{InputTokens: 100, OutputTokens: 12},
			}, nil
		case 3:
			// Chunk 3 must hold a sliding window of ONLY the 2 latest snapshots (snap-act-1 and snap-act-2); snap-1 tree must be evicted.
			promptText := req.Messages[len(req.Messages)-1].Text()
			if strings.Contains(promptText, `@e1 [textbox] "Query"`) {
				return engine.Reply{}, fmt.Errorf("chunk 3 leaked evicted snap-1 tree: %q", promptText)
			}
			if !strings.Contains(promptText, "MarkerOnlyInStep1") || !strings.Contains(promptText, "MarkerOnlyInStep2") {
				return engine.Reply{}, fmt.Errorf("chunk 3 missing latest 2 snapshots: %q", promptText)
			}
			// Total step 5: final action, followed by typed ui_finish tool call (does not consume steps_used).
			if _, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(`{"steps":[{"kind":"click","ref":"@e2"}]}`)); err != nil {
				return engine.Reply{}, err
			}
			fin, err := req.Tools.Call(ctx, "ui_finish", json.RawMessage(`{"status":"completed","summary":"Order total is $42.00 on confirmation page."}`))
			if err != nil || fin.IsError {
				return engine.Reply{}, fmt.Errorf("ui_finish = (%+v, %w)", fin, err)
			}
			// Post-finish UI tool call in same round is blocked without consuming steps_used.
			afterFin, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"list"}`))
			if err != nil || !strings.Contains(afterFin.Content, "task finished") {
				return engine.Reply{}, fmt.Errorf("post-finish call = (%+v, %w), want task finished notice", afterFin, err)
			}
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, "completed"),
				Usage:   dialog.Usage{InputTokens: 90, OutputTokens: 15},
			}, nil
		default:
			return engine.Reply{}, fmt.Errorf("unexpected chunk %d", callIdx)
		}
	})

	taskTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser:     nestMem,
		NodesBrowser:    nodesMem,
		ResolveNode:     newResolver(t, map[string]nodes.Name{laptopUUID: laptop}),
		CheapEngine:     cheap,
		ChunkToolBudget: 3,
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
		"steps_used=5/8",
		"vision=false",
		"url: https://shop.example/step-3",
		"title: Step 3 Title",
		"snapshot_id: snap-act-3",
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
	actCalls := nodesMem.BrowserActCalls(laptop)
	if len(actCalls) != 3 {
		t.Fatalf("laptop BrowserActCalls = %d, want 3", len(actCalls))
	}
	for i, c := range actCalls {
		if c.Vision || c.Marks {
			t.Fatalf("BrowserActCalls[%d] had Vision=%t Marks=%t after fallback, want both false", i, c.Vision, c.Marks)
		}
	}
	if len(*pending) != 0 {
		t.Fatalf("pending approvals = %+v, want none", *pending)
	}
}

// Pipeline: ui_task halts desktop execution immediately on human takeover or owner gate
func TestPipelineUITaskHaltsDesktopExecutionImmediatelyOnHumanTakeoverOrOwnerGate(t *testing.T) {
	t.Parallel()

	laptop := nodestest.Name(t, "laptop")
	nodesMem := nodestest.New()
	var actCount atomic.Int32
	nodesMem.Connect(laptop, nodestest.Peer{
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

	// 1. Human takeover: typed ui.ActResult.Interrupted halts follow-up screen_act calls even if the model attempts ui_finish(completed).
	takeoverEngine := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if _, err := req.Tools.Call(ctx, "screen_snapshot", json.RawMessage(`{"vision":false}`)); err != nil {
			return engine.Reply{}, err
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
	for _, want := range []string{"status=interrupted", "domain=screen", "target=laptop", "steps_used=2/12", "owner moved mouse"} {
		if !strings.Contains(takeoverRes.Content, want) {
			t.Fatalf("takeover result %q missing %q", takeoverRes.Content, want)
		}
	}

	// 2. Owner gate (CAPTCHA / 2FA / credentials): model invokes typed ui_finish(status="needs_owner", summary=...).
	gateEngine := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if _, err := req.Tools.Call(ctx, "screen_snapshot", json.RawMessage(`{"vision":false}`)); err != nil {
			return engine.Reply{}, err
		}
		fin, err := req.Tools.Call(ctx, "ui_finish", json.RawMessage(`{
			"status":"needs_owner",
			"summary":"Two-factor authentication dialog requires owner code."
		}`))
		if err != nil || fin.IsError {
			return engine.Reply{}, fmt.Errorf("ui_finish(needs_owner) = (%+v, %w)", fin, err)
		}
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "waiting on owner"),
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
		"summary: Two-factor authentication dialog requires owner code.",
	} {
		if !strings.Contains(gateRes.Content, want) {
			t.Fatalf("owner-gate result %q missing %q", gateRes.Content, want)
		}
	}
}

func TestUITaskValidationFitsTrimmingAndFinishSchemaChecks(t *testing.T) {
	t.Parallel()

	nestMem := nesttest.New()
	bigJPEG := make([]byte, 4096)
	bigJPEG[0], bigJPEG[1] = 0xff, 0xd8
	nestMem.Connect(nesttest.Peer{
		BrowserSnapshot: ui.Snapshot{
			ID:       "ns-big",
			URL:      "https://example.com/" + strings.Repeat("путь-", 40),
			Title:    "Заголовок " + strings.Repeat("страницы ", 25),
			Elements: []ui.Element{{Ref: "@e1", Role: "button", Name: strings.Repeat("Кнопка ", 60)}},
			JPEG:     bigJPEG,
		},
		BrowserActResult: ui.ActResult{
			Completed: 1,
			Snapshot: ui.Snapshot{
				ID:       "ns-big-2",
				Elements: []ui.Element{{Ref: "@e2", Role: "link", Name: strings.Repeat("Ссылка ", 60)}},
				JPEG:     bigJPEG,
			},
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

	screenOnlyNodes, err := uitools.UITaskTool(uitools.Config{
		NestScreen:  nestMem,
		CheapEngine: noopEngine,
	})
	if err != nil {
		t.Fatalf("UITaskTool(screenOnly) = %v", err)
	}
	callFail(t, screenOnlyNodes, `{"goal":"test","domain":"screen","target":"laptop"}`, "screen is not configured for nodes")
	callFail(t, screenOnlyNodes, `{"goal":"test","domain":"browser"}`, "browser is not configured on nest")

	// CheapFits progressive trimming, ui_finish schema validation, unknown tool, bad JSON, and max_steps_reached.
	var fitChunk atomic.Int32
	fitEngine := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		c := fitChunk.Add(1)
		switch c {
		case 1:
			unk, err := req.Tools.Call(ctx, "nonexistent_tool", json.RawMessage(`{}`))
			if err != nil || !unk.IsError {
				return engine.Reply{}, fmt.Errorf("unknown tool = (%+v, %w)", unk, err)
			}
			badFinishStatus, err := req.Tools.Call(ctx, "ui_finish", json.RawMessage(`{"status":"bogus","summary":"x"}`))
			if err != nil || !badFinishStatus.IsError {
				return engine.Reply{}, fmt.Errorf("bad ui_finish status = (%+v, %w)", badFinishStatus, err)
			}
			emptyFinishSummary, err := req.Tools.Call(ctx, "ui_finish", json.RawMessage(`{"status":"completed","summary":"   "}`))
			if err != nil || !emptyFinishSummary.IsError {
				return engine.Reply{}, fmt.Errorf("empty ui_finish summary = (%+v, %w)", emptyFinishSummary, err)
			}
			badFinishJSON, err := req.Tools.Call(ctx, "ui_finish", json.RawMessage(`"not-an-object"`))
			if err != nil || !badFinishJSON.IsError {
				return engine.Reply{}, fmt.Errorf("bad ui_finish json = (%+v, %w)", badFinishJSON, err)
			}
			badArg, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`"not-an-object"`))
			if err != nil || !badArg.IsError {
				return engine.Reply{}, fmt.Errorf("bad arg = (%+v, %w)", badArg, err)
			}
			if _, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{"vision":true}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "browser_act", json.RawMessage(`{"vision":true,"steps":[{"kind":"click","ref":"@e1"}]}`)); err != nil {
				return engine.Reply{}, err
			}
			// 4th domain call triggers chunk checkpoint yield.
			if _, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{}`)); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "inspect page in next chunk")}, nil
		case 2:
			msg := req.Messages[len(req.Messages)-1]
			if msg.HasBlobs() {
				return engine.Reply{}, errors.New("CheapFits should have trimmed blob parts")
			}
			if _, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{}`)); err != nil {
				return engine.Reply{}, err
			}
			exhausted, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{}`))
			if err != nil || !strings.Contains(exhausted.Content, "max_steps reached") {
				return engine.Reply{}, fmt.Errorf("5th call = (%+v, %w), want max_steps reached", exhausted, err)
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Completed 4 steps; checkout still pending.")}, nil
		default:
			return engine.Reply{}, fmt.Errorf("unexpected chunk %d", c)
		}
	})

	tightTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser:     nestMem,
		CheapEngine:     fitEngine,
		ChunkToolBudget: 3,
		CheapFits: func(req engine.Request) bool {
			for _, m := range req.Messages {
				if m.HasBlobs() {
					return false
				}
				if len(m.Text()) > 650 {
					return false
				}
			}
			return true
		},
	})
	if err != nil {
		t.Fatalf("UITaskTool(tightFits) = %v", err)
	}
	maxRes := callOK(t, tightTool, `{"goal":"Run tight fits workflow","domain":"browser","max_steps":4}`)
	for _, want := range []string{"status=max_steps_reached", "steps_used=4/4", "checkout still pending"} {
		if !strings.Contains(maxRes.Content, want) {
			t.Fatalf("max_steps result %q missing %q", maxRes.Content, want)
		}
	}

	// Non-media HTTP 400 error MUST NOT trigger vision fallback and MUST fail ui_task cleanly.
	nonMedia400Tool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser: nestMem,
		CheapEngine: enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if _, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{"vision":true}`)); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{}, errors.New("the model provider answered 400: context_length_exceeded")
		}),
	})
	if err != nil {
		t.Fatalf("UITaskTool(nonMedia400) = %v", err)
	}
	callFail(t, nonMedia400Tool, `{"goal":"Check non-media 400","domain":"browser"}`, "context_length_exceeded")

	nonVisionFailTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser: nestMem,
		CheapEngine: enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
			return engine.Reply{}, engine.ErrSignedOut
		}),
	})
	if err != nil {
		t.Fatalf("UITaskTool(signedOut) = %v", err)
	}
	callFail(t, nonVisionFailTool, `{"goal":"Check auth error","domain":"browser"}`, engine.ErrSignedOut.Error())

	cancelCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := nonVisionFailTool.Call(cancelCtx, json.RawMessage(`{"goal":"Canceled","domain":"browser"}`)); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Call() err = %v, want context.Canceled", err)
	}
}

func TestUITaskTracksOpenedTabsAcrossPreExistingTabsAndClosesTemporaryOnes(t *testing.T) {
	t.Parallel()

	nestMem := nesttest.New()
	tabs := []ui.Tab{
		{ID: "gmail-1", URL: "https://mail.google.com", Title: "Inbox", Active: false},
	}
	nestMem.Connect(nesttest.Peer{
		BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
			switch req.Op {
			case ui.TabsOpen:
				for i := range tabs {
					tabs[i].Active = false
				}
				tabs = append(tabs, ui.Tab{ID: "hn-2", URL: req.URL, Title: "Hacker News", Active: true})
			case ui.TabsClose:
				var kept []ui.Tab
				for _, tb := range tabs {
					if tb.ID != req.TabID {
						kept = append(kept, tb)
					}
				}
				tabs = kept
			case ui.TabsList, ui.TabsActivate:
			}
			out := make([]ui.Tab, len(tabs))
			copy(out, tabs)
			return out, nil
		},
		BrowserSnapshot: ui.Snapshot{
			ID:       "snap-hn",
			URL:      "https://news.ycombinator.com",
			Title:    "Hacker News",
			Elements: []ui.Element{{Ref: "@e1", Role: "link", Name: "Top Story"}},
		},
	})

	var chunk atomic.Int32
	cheap := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if !strings.Contains(req.System, `browser_tabs(op="close")`) || !strings.Contains(req.System, "never close pre-existing tabs") {
			return engine.Reply{}, fmt.Errorf("system prompt missing intent-aware tab cleanup rule: %q", req.System)
		}
		switch chunk.Add(1) {
		case 1:
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"open","url":"https://news.ycombinator.com"}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{"tab_id":"hn-2","vision":false}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"list"}`)); err != nil {
				return engine.Reply{}, err
			}
			// 4th call triggers chunk checkpoint so chunk 2 sees compacted prompt with opened-tabs state.
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"list"}`)); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "extracted top story, closing temporary tab next")}, nil
		case 2:
			promptText := req.Messages[len(req.Messages)-1].Text()
			if !strings.Contains(promptText, "Tabs opened by this task (still open): id=hn-2 url=https://news.ycombinator.com") {
				return engine.Reply{}, fmt.Errorf("chunk 2 missing opened tab tracker: %q", promptText)
			}
			if strings.Contains(promptText, "Tabs opened by this task (still open): id=gmail-1") {
				return engine.Reply{}, fmt.Errorf("chunk 2 falsely marked pre-existing tab gmail-1 as task-opened: %q", promptText)
			}
			if !strings.Contains(promptText, `opened id=hn-2 active=true title="Hacker News" url=https://news.ycombinator.com`) {
				return engine.Reply{}, fmt.Errorf("chunk 2 step history did not record opened tab hn-2: %q", promptText)
			}
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"close","tab_id":"hn-2"}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"list"}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"list"}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"list"}`)); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "closed temporary tab")}, nil
		case 3:
			promptText := req.Messages[len(req.Messages)-1].Text()
			if strings.Contains(promptText, "Tabs opened by this task (still open):") {
				return engine.Reply{}, fmt.Errorf("chunk 3 still listed closed tab as open: %q", promptText)
			}
			fin, err := req.Tools.Call(ctx, "ui_finish", json.RawMessage(`{"status":"completed","summary":"Top story is Top Story; closed temporary tab hn-2."}`))
			if err != nil || fin.IsError {
				return engine.Reply{}, fmt.Errorf("ui_finish = (%+v, %w)", fin, err)
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
		default:
			return engine.Reply{}, fmt.Errorf("unexpected chunk %d", chunk.Load())
		}
	})

	taskTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser:     nestMem,
		CheapEngine:     cheap,
		ChunkToolBudget: 3,
	})
	if err != nil {
		t.Fatalf("UITaskTool() error = %v", err)
	}
	res := callOK(t, taskTool, `{"goal":"Check top story on Hacker News and report back","domain":"browser","vision":false}`)
	if !strings.Contains(res.Content, "status=completed") || !strings.Contains(res.Content, "closed temporary tab hn-2") {
		t.Fatalf("ui_task result = %q", res.Content)
	}
	if len(tabs) != 1 || tabs[0].ID != "gmail-1" {
		t.Fatalf("remaining browser tabs = %+v, want only pre-existing gmail-1", tabs)
	}
}

func TestUITaskAutoClosesOpenedTabsOnFinishAndAllowsCloseAtChunkCheckpoint(t *testing.T) {
	t.Parallel()

	t.Run("auto-closes unclosed task tabs on ui_finish(completed) while sparing pre-existing tabs", func(t *testing.T) {
		t.Parallel()
		tabs := []ui.Tab{{ID: "cua-owner", URL: "https://github.com/duq-ecosystem/cua", Title: "cua", Active: true}}
		nestMem := nesttest.New()
		nestMem.Connect(nesttest.Peer{
			BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
				switch req.Op {
				case ui.TabsOpen:
					tabs = append(tabs, ui.Tab{ID: "ddg-tmp", URL: req.URL, Title: "DuckDuckGo", Active: true})
				case ui.TabsClose:
					tabs = slices.DeleteFunc(tabs, func(tb ui.Tab) bool { return tb.ID == req.TabID })
				case ui.TabsList, ui.TabsActivate:
				}
				return slices.Clone(tabs), nil
			},
			BrowserSnapshot: ui.Snapshot{ID: "s1", URL: "https://duckduckgo.com", Title: "DuckDuckGo"},
		})

		cheap := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"open","url":"https://duckduckgo.com"}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{"vision":false}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "ui_finish", json.RawMessage(`{"status":"completed","summary":"Found first result"}`)); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
		})
		taskTool, err := uitools.UITaskTool(uitools.Config{NestBrowser: nestMem, CheapEngine: cheap})
		if err != nil {
			t.Fatal(err)
		}
		res := callOK(t, taskTool, `{"goal":"Search DuckDuckGo and clean up","domain":"browser","vision":false}`)
		if !strings.Contains(res.Content, "status=completed") {
			t.Fatalf("res = %q", res.Content)
		}
		if len(tabs) != 1 || tabs[0].ID != "cua-owner" {
			t.Fatalf("remaining tabs = %+v, want only cua-owner", tabs)
		}
	})

	t.Run("keep_opened_tabs=true preserves opened tab and 4th-call close bypasses chunk checkpoint", func(t *testing.T) {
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
			BrowserSnapshot: ui.Snapshot{ID: "s1", URL: "https://duq.dev", Title: "Duq"},
		})

		cheap := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"open","url":"https://keep.example"}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"open","url":"https://tmp.example"}`)); err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "browser_snapshot", json.RawMessage(`{"vision":false}`)); err != nil {
				return engine.Reply{}, err
			}
			closeRes, err := req.Tools.Call(ctx, "browser_tabs", json.RawMessage(`{"op":"close","tab_id":"tab-2"}`))
			if err != nil || closeRes.IsError || strings.Contains(closeRes.Content, "[checkpoint reached") {
				return engine.Reply{}, fmt.Errorf("4th-call close blocked: (%+v, %w)", closeRes, err)
			}
			if _, err := req.Tools.Call(ctx, "ui_finish", json.RawMessage(`{"status":"completed","summary":"Opened keep.example for owner","keep_opened_tabs":true}`)); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
		})
		taskTool, err := uitools.UITaskTool(uitools.Config{NestBrowser: nestMem, CheapEngine: cheap, ChunkToolBudget: 3})
		if err != nil {
			t.Fatal(err)
		}
		res := callOK(t, taskTool, `{"goal":"Open keep.example for owner","domain":"browser","vision":false}`)
		if !strings.Contains(res.Content, "status=completed") {
			t.Fatalf("res = %q", res.Content)
		}
		if len(tabs) != 1 || tabs[0].ID != "tab-1" {
			t.Fatalf("remaining tabs = %+v, want [tab-1]", tabs)
		}
	})

	t.Run("preserves_multi_kilobyte_structured_utf8_summary_without_mid_sentence_cut", func(t *testing.T) {
		t.Parallel()
		nestMem := nesttest.New()
		longSummary := strings.Repeat("Сравнение двух ишью по HTTP/2 в Go: ", 55) + "TAIL_MARKER_4096"
		cheap := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			finishPayload, err := json.Marshal(map[string]any{
				"status":  "completed",
				"summary": longSummary,
			})
			if err != nil {
				return engine.Reply{}, err
			}
			if _, err := req.Tools.Call(ctx, "ui_finish", finishPayload); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
		})
		taskTool, err := uitools.UITaskTool(uitools.Config{NestBrowser: nestMem, CheapEngine: cheap})
		if err != nil {
			t.Fatal(err)
		}
		res := callOK(t, taskTool, `{"goal":"Compare issues","domain":"browser","vision":false}`)
		if !strings.Contains(res.Content, "TAIL_MARKER_4096") {
			t.Fatalf("expected ~3.8KB UTF-8 summary preserved whole, got len=%d content=%q", len(res.Content), res.Content)
		}
	})
}

// Pipeline: ui_task domain all executes continuous cross-domain browser and screen workflow in one chunk
func TestPipelineUITaskDomainAllExecutesContinuousCrossDomainBrowserAndScreenWorkflowInOneChunk(t *testing.T) {
	t.Parallel()

	laptop := nodestest.Name(t, "laptop")
	nestMem := nesttest.New()
	nodesMem := nodestest.New()
	tabs := []ui.Tab{{ID: "pre-1", URL: "https://duq.dev", Title: "Duq", Active: true}}

	nodesMem.Connect(laptop, nodestest.Peer{
		BrowserTabsFunc: func(_ context.Context, req ui.TabsRequest) ([]ui.Tab, error) {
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
			URL:      "https://news.ycombinator.com",
			Title:    "Hacker News",
			Elements: []ui.Element{{Ref: "@e1", Role: "link", Name: "Go 1.28 Released"}},
		},
		BrowserActResult: ui.ActResult{
			Completed: 1,
			Snapshot:  ui.Snapshot{ID: "bs-2", URL: "https://news.ycombinator.com", Title: "Hacker News"},
		},
		Windows: []ui.Window{{ID: "0x77", Title: "Text Editor", App: "gnome-text-editor", Focused: true}},
		ScreenSnapshot: ui.Snapshot{
			ID:       "ss-1",
			Title:    "Text Editor",
			Elements: []ui.Element{{Ref: "@e1", Role: "textbox", Name: "Document"}},
		},
		ScreenActResult: ui.ActResult{
			Completed: 2,
			Snapshot:  ui.Snapshot{ID: "ss-2", Title: "Text Editor"},
		},
	})

	// Missing either port for domain="all" fails cleanly.
	browserOnly, err := uitools.UITaskTool(uitools.Config{
		NodesBrowser: nodesMem,
		ResolveNode:  newResolver(t, map[string]nodes.Name{"laptop": laptop}),
		CheapEngine:  enginetest.New(enginetest.Answer("noop")),
	})
	if err != nil {
		t.Fatal(err)
	}
	callFail(t, browserOnly, `{"goal":"Cross app","domain":"all","target":"laptop"}`, "screen is not configured for nodes")

	var engineSteps atomic.Int32
	cheap := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		n := engineSteps.Add(1)
		if n != 1 {
			return engine.Reply{}, fmt.Errorf("expected single continuous chunk with default 12-call budget, got chunk %d", n)
		}
		listed, err := req.Tools.List(ctx)
		if err != nil {
			return engine.Reply{}, err
		}
		if len(listed) != 7 {
			return engine.Reply{}, fmt.Errorf("domain=all offered %d tools, want 3 browser + 3 screen + ui_finish", len(listed))
		}
		for _, call := range []struct {
			name string
			args string
		}{
			{"browser_tabs", `{"op":"open","url":"https://news.ycombinator.com"}`},
			{"browser_snapshot", `{"vision":false}`},
			{"browser_act", `{"vision":false,"steps":[{"kind":"hover","ref":"@e1"}]}`},
			{"screen_windows", `{}`},
			{"screen_snapshot", `{"window_id":"0x77","vision":false}`},
			{"screen_act", `{"vision":false,"steps":[{"kind":"click","ref":"@e1"},{"kind":"type","text":"1. Go 1.28 Released"}]}`},
		} {
			res, callErr := req.Tools.Call(ctx, call.name, json.RawMessage(call.args))
			if callErr != nil || res.IsError || strings.Contains(res.Content, "[checkpoint reached") {
				return engine.Reply{}, fmt.Errorf("%s failed or yielded early: (%+v, %w)", call.name, res, callErr)
			}
		}
		fin, err := req.Tools.Call(ctx, "ui_finish", json.RawMessage(`{"status":"completed","summary":"Copied top HN headline into Text Editor."}`))
		if err != nil || fin.IsError {
			return engine.Reply{}, fmt.Errorf("ui_finish = (%+v, %w)", fin, err)
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
	})

	taskTool, err := uitools.UITaskTool(uitools.Config{
		NestBrowser:  nestMem,
		NestScreen:   nestMem,
		NodesBrowser: nodesMem,
		NodesScreen:  nodesMem,
		ResolveNode:  newResolver(t, map[string]nodes.Name{"laptop": laptop}),
		CheapEngine:  cheap,
	})
	if err != nil {
		t.Fatal(err)
	}
	res := callOK(t, taskTool, `{"goal":"Copy top HN title into Text Editor","domain":"all","target":"laptop","vision":false}`)
	for _, want := range []string{
		"status=completed",
		"domain=all",
		"target=laptop",
		"steps_used=6/12",
		"summary: Copied top HN headline into Text Editor.",
	} {
		if !strings.Contains(res.Content, want) {
			t.Fatalf("domain=all result %q missing %q", res.Content, want)
		}
	}
	if engineSteps.Load() != 1 {
		t.Fatalf("CheapEngine.Step calls = %d, want 1 continuous chunk", engineSteps.Load())
	}
	if len(tabs) != 1 || tabs[0].ID != "pre-1" {
		t.Fatalf("remaining browser tabs after domain=all finish = %+v, want only pre-existing pre-1", tabs)
	}
	if len(nestMem.BrowserTabsCalls())+len(nestMem.ScreenWindowsCalls()) != 0 {
		t.Fatal("nest received calls when target was pinned to laptop")
	}
}
