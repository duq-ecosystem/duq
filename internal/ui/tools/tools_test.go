package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/nest/nesttest"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/ui"
	uitools "github.com/duq-ecosystem/duq/internal/ui/tools"
)

const laptopUUID = "11111111-2222-4333-8444-555555555555"

type listSource struct {
	list []tools.Tool
}

func (s listSource) List(context.Context) ([]tools.Tool, error)    { return s.list, nil }
func (s listSource) Groups(context.Context) ([]tools.Group, error) { return nil, nil }

func newResolver(t *testing.T, mapping map[string]nodes.Name) func(context.Context, string) (nodes.Name, error) {
	t.Helper()
	return func(_ context.Context, target string) (nodes.Name, error) {
		if name, ok := mapping[target]; ok {
			return name, nil
		}
		return nodes.Name{}, fmt.Errorf("unknown node %q", target)
	}
}

func gateTools(t *testing.T, list []tools.Tool) (map[string]tools.Tool, *[]approval.Pending) {
	t.Helper()
	var pending []approval.Pending
	gate := approval.NewGate(listSource{list: list})
	gated, err := gate.ForTurn(func(p approval.Pending) { pending = append(pending, p) }).List(t.Context())
	if err != nil {
		t.Fatalf("gate List() error = %v", err)
	}
	byName := make(map[string]tools.Tool, len(gated))
	for _, tl := range gated {
		if tl.Consequences || tl.Card != nil {
			t.Fatalf("tool %q must have Consequences=false and Card=nil, got consequences=%t hasCard=%t", tl.Name, tl.Consequences, tl.Card != nil)
		}
		byName[tl.Name] = tl
	}
	return byName, &pending
}

func callOK(t *testing.T, tl tools.Tool, raw string) tools.Result {
	t.Helper()
	res, err := tl.Call(t.Context(), json.RawMessage(raw))
	if err != nil {
		t.Fatalf("%s(%s) err = %v, want nil", tl.Name, raw, err)
	}
	if res.IsError {
		t.Fatalf("%s(%s) IsError = true (%q), want false", tl.Name, raw, res.Content)
	}
	return res
}

func callFail(t *testing.T, tl tools.Tool, raw string, wantSub ...string) {
	t.Helper()
	res, err := tl.Call(t.Context(), json.RawMessage(raw))
	if err != nil {
		t.Fatalf("%s(%s) err = %v, want nil", tl.Name, raw, err)
	}
	if !res.IsError {
		t.Fatalf("%s(%s) IsError = false (%q), want true", tl.Name, raw, res.Content)
	}
	for _, sub := range wantSub {
		if !strings.Contains(res.Content, sub) {
			t.Fatalf("%s(%s) content %q missing %q", tl.Name, raw, res.Content, sub)
		}
	}
}

// Pipeline: Built-in browser tools route between nest and paired nodes and attach vision blobs
func TestPipelineBuiltInBrowserToolsRouteBetweenNestAndPairedNodesAndAttachVisionBlobs(t *testing.T) {
	t.Parallel()

	if _, err := uitools.BrowserTools(uitools.Config{}); err == nil {
		t.Fatal("BrowserTools(Config{}) = nil, want error")
	}

	laptop := nodestest.Name(t, "laptop")
	nestMem := nesttest.New()
	nodesMem := nodestest.New()
	cfg := uitools.Config{
		NestBrowser:  nestMem,
		NodesBrowser: nodesMem,
		ResolveNode:  newResolver(t, map[string]nodes.Name{"laptop": laptop, laptopUUID: laptop}),
	}
	toolList, err := uitools.BrowserTools(cfg)
	if err != nil {
		t.Fatalf("BrowserTools() error = %v", err)
	}
	if len(toolList) != 3 {
		t.Fatalf("BrowserTools() len = %d, want 3", len(toolList))
	}
	byName, pending := gateTools(t, toolList)
	tabsTool := byName["browser_tabs"]
	snapTool := byName["browser_snapshot"]
	actTool := byName["browser_act"]

	// Disconnected targets & unknown node report IsError: true.
	callFail(t, tabsTool, `{}`, "not connected")
	callFail(t, tabsTool, `{"target":"nest"}`, "not connected")
	callFail(t, tabsTool, `{"target":"laptop"}`, "not connected")
	callFail(t, tabsTool, `{"target":"missing-node"}`, "unknown node")

	nestJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x01}
	nodeJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x02}
	nestMem.Connect(nesttest.Peer{
		Tabs: []ui.Tab{{ID: "nt1", URL: "http://localhost:8080/app", Title: "Local App", Active: true}},
		BrowserSnapshot: ui.Snapshot{
			ID: "ns1", URL: "http://localhost:8080/app", Title: "Local App", Width: 1280, Height: 720,
			Elements: []ui.Element{{Ref: "@e1", Role: "button", Name: "Submit", Bounds: ui.Rect{X: 10, Y: 20, W: 80, H: 30}}},
			JPEG:     nestJPEG,
		},
		BrowserActResult: ui.ActResult{
			Completed:  2,
			EvalOutput: "42",
			Snapshot: ui.Snapshot{
				ID:       "ns2",
				Elements: []ui.Element{{Ref: "@e1", Role: "heading", Name: "Done"}},
				JPEG:     nestJPEG,
			},
		},
	})
	nodesMem.Connect(laptop, nodestest.Peer{
		Tabs: []ui.Tab{
			{ID: "lt1", URL: "https://example.com", Title: "Example", Active: false},
			{ID: "lt2", URL: "file:///tmp/index.html", Title: "Local File", Active: true},
		},
		BrowserSnapshot: ui.Snapshot{
			ID:       "ls1",
			Elements: []ui.Element{{Ref: "e1", Role: "textbox", Name: "Search", Value: "duq"}},
			JPEG:     nodeJPEG,
		},
		BrowserActResult: ui.ActResult{
			Completed: 1,
			Snapshot:  ui.Snapshot{ID: "ls2", Elements: []ui.Element{{Ref: "@e2", Role: "link", Name: "Result"}}, JPEG: nodeJPEG},
		},
	})

	// Omitted target and explicit "nest" route to nest; slug and UUID route to node.
	nestTabsRes := callOK(t, tabsTool, `{"op":"list"}`)
	if !strings.Contains(nestTabsRes.Content, "id=nt1 active=true title=\"Local App\" url=http://localhost:8080/app") {
		t.Fatalf("nest list tabs = %q", nestTabsRes.Content)
	}
	callOK(t, tabsTool, `{"target":"nest","op":"open","url":"file:///etc/hosts"}`)
	callOK(t, tabsTool, `{"target":"laptop","op":"activate","tab_id":"lt1"}`)
	uuidTabsRes := callOK(t, tabsTool, fmt.Sprintf(`{"target":%q,"op":"close","tab_id":"lt2"}`, laptopUUID))
	if !strings.Contains(uuidTabsRes.Content, "id=lt1") || !strings.Contains(uuidTabsRes.Content, "id=lt2") {
		t.Fatalf("node tabs = %q", uuidTabsRes.Content)
	}

	if got := nestMem.BrowserTabsCalls(); len(got) != 2 || got[0].Op != ui.TabsList || got[1].Op != ui.TabsOpen || got[1].URL != "file:///etc/hosts" {
		t.Fatalf("nest BrowserTabsCalls = %+v", got)
	}
	if got := nodesMem.BrowserTabsCalls(laptop); len(got) != 3 || got[0].Op != ui.TabsList || got[1].Op != ui.TabsActivate || got[1].TabID != "lt1" || got[2].Op != ui.TabsClose || got[2].TabID != "lt2" {
		t.Fatalf("node BrowserTabsCalls = %+v", got)
	}

	// browser_snapshot: vision=false attaches 0 blobs; vision=true defaults marks=true and attaches JPEG blob.
	nestMem.Connect(nesttest.Peer{
		BrowserSnapshot: ui.Snapshot{ID: "ns-plain", Elements: []ui.Element{{Ref: "@e1", Role: "button", Name: "Go"}}},
	})
	plainSnap := callOK(t, snapTool, `{"tab_id":"nt1"}`)
	if len(plainSnap.Blobs) != 0 || !strings.Contains(plainSnap.Content, `@e1 [button] "Go"`) {
		t.Fatalf("vision=false snapshot = %+v", plainSnap)
	}

	nestMem.Connect(nesttest.Peer{
		BrowserSnapshot: ui.Snapshot{
			ID: "ns-vis", URL: "https://duq.dev", Title: "Duq",
			Elements: []ui.Element{{Ref: "@e1", Role: "button", Name: "Run"}},
			JPEG:     nestJPEG,
		},
		BrowserActResult: ui.ActResult{
			Completed:  3,
			EvalOutput: "done-js",
			Snapshot:   ui.Snapshot{ID: "ns-after", Elements: []ui.Element{{Ref: "@e2", Role: "status", Name: "OK"}}, JPEG: nestJPEG},
		},
	})
	visSnap := callOK(t, snapTool, `{"target":"nest","tab_id":"nt1","vision":true,"max_edge":1280}`)
	if len(visSnap.Blobs) != 1 || visSnap.Blobs[0].Name != "snapshot.jpg" || visSnap.Blobs[0].MimeType != "image/jpeg" || !bytes.Equal(visSnap.Blobs[0].Data, nestJPEG) {
		t.Fatalf("vision=true blobs = %+v", visSnap.Blobs)
	}
	if !strings.Contains(visSnap.Content, `@e1 [button] "Run"`) {
		t.Fatalf("vision=true content = %q", visSnap.Content)
	}
	snapCalls := nestMem.BrowserSnapshotCalls()
	if len(snapCalls) != 2 || snapCalls[0].Marks || !snapCalls[1].Marks || snapCalls[1].MaxEdge != 1280 {
		t.Fatalf("nest BrowserSnapshotCalls = %+v", snapCalls)
	}

	// Explicit marks=false overrides vision=true default, and node UUID routes to laptop.
	nodeSnap := callOK(t, snapTool, fmt.Sprintf(`{"target":%q,"vision":true,"marks":false}`, laptopUUID))
	if len(nodeSnap.Blobs) != 1 || !bytes.Equal(nodeSnap.Blobs[0].Data, nodeJPEG) {
		t.Fatalf("node vision snapshot blobs = %+v", nodeSnap.Blobs)
	}
	if got := nodesMem.BrowserSnapshotCalls(laptop); len(got) != 1 || !got[0].Vision || got[0].Marks {
		t.Fatalf("node BrowserSnapshotCalls = %+v", got)
	}

	// browser_act returns completed, eval_output, snapshot text, and JPEG blob when vision=true.
	actRes := callOK(t, actTool, `{
		"tab_id":"nt1",
		"snapshot_id":"ns-vis",
		"vision":true,
		"steps":[
			{"kind":"click","ref":"@e1","x":15,"y":25,"modifiers":["Shift"]},
			{"kind":"drag","to_ref":"@e2","to_x":100,"to_y":200,"delta_x":10,"delta_y":20,"timeout_ms":500},
			{"kind":"eval_js","text":"1+1","key":"Enter"}
		]
	}`)
	for _, sub := range []string{"completed=3 interrupted=false", "eval_output:\ndone-js", "snapshot:\nsnapshot_id: ns-after", `@e2 [status] "OK"`} {
		if !strings.Contains(actRes.Content, sub) {
			t.Fatalf("browser_act content %q missing %q", actRes.Content, sub)
		}
	}
	if len(actRes.Blobs) != 1 || actRes.Blobs[0].Name != "snapshot.jpg" || actRes.Blobs[0].MimeType != "image/jpeg" || !bytes.Equal(actRes.Blobs[0].Data, nestJPEG) {
		t.Fatalf("browser_act blobs = %+v", actRes.Blobs)
	}
	actCalls := nestMem.BrowserActCalls()
	if len(actCalls) != 1 || !actCalls[0].Marks || len(actCalls[0].Steps) != 3 {
		t.Fatalf("nest BrowserActCalls = %+v", actCalls)
	}
	if !actCalls[0].Steps[0].HasXY || actCalls[0].Steps[0].X != 15 || actCalls[0].Steps[0].Y != 25 || !slices.Equal(actCalls[0].Steps[0].Modifiers, []string{"Shift"}) {
		t.Fatalf("step 0 = %+v", actCalls[0].Steps[0])
	}
	if !actCalls[0].Steps[1].HasToXY || actCalls[0].Steps[1].ToX != 100 || actCalls[0].Steps[1].ToY != 200 || actCalls[0].Steps[1].DeltaX != 10 || actCalls[0].Steps[1].DeltaY != 20 || actCalls[0].Steps[1].TimeoutMs != 500 {
		t.Fatalf("step 1 = %+v", actCalls[0].Steps[1])
	}

	// RF-1: mid-batch step failure returns IsError=true while preserving completed count, refreshed snapshot, and vision blob.
	refreshedJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x09}
	nestMem.Connect(nesttest.Peer{
		BrowserActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
			return ui.ActResult{
				Completed: 1,
				Snapshot: ui.Snapshot{
					ID:       "ns-refreshed",
					Elements: []ui.Element{{Ref: "@e1", Role: "heading", Name: "Updated"}, {Ref: "@e3", Role: "button", Name: "Continue"}},
					JPEG:     refreshedJPEG,
				},
			}, errors.New("step 1: stale ref @e2")
		},
	})
	partialRes, err := actTool.Call(t.Context(), json.RawMessage(`{
		"tab_id":"nt1",
		"snapshot_id":"ns-vis",
		"vision":true,
		"steps":[{"kind":"click","ref":"@e1"},{"kind":"click","ref":"@e2"}]
	}`))
	if err != nil {
		t.Fatalf("mid-batch browser_act err = %v, want nil", err)
	}
	if !partialRes.IsError {
		t.Fatalf("mid-batch browser_act IsError = false (%q), want true", partialRes.Content)
	}
	for _, sub := range []string{
		"completed=1 interrupted=false",
		`error="step 1: stale ref @e2"`,
		"snapshot:\nsnapshot_id: ns-refreshed",
		`@e1 [heading] "Updated"`,
		`@e3 [button] "Continue"`,
	} {
		if !strings.Contains(partialRes.Content, sub) {
			t.Fatalf("mid-batch browser_act content %q missing %q", partialRes.Content, sub)
		}
	}
	if len(partialRes.Blobs) != 1 || partialRes.Blobs[0].Name != "snapshot.jpg" || partialRes.Blobs[0].MimeType != "image/jpeg" || !bytes.Equal(partialRes.Blobs[0].Data, refreshedJPEG) {
		t.Fatalf("mid-batch browser_act blobs = %+v", partialRes.Blobs)
	}

	// Empty tabs and empty snapshot produce explicit placeholders, and blank raw args normalize to {}.
	nestMem.Connect(nesttest.Peer{})
	if emptyTabs := callOK(t, tabsTool, `{}`); emptyTabs.Content != "no open browser tabs" {
		t.Fatalf("empty tabs content = %q", emptyTabs.Content)
	}
	if blankTabs, blankErr := toolList[0].Call(t.Context(), nil); blankErr != nil || blankTabs.IsError || blankTabs.Content != "no open browser tabs" {
		t.Fatalf("blank raw Call() = (%+v, %v), want no open browser tabs", blankTabs, blankErr)
	}
	if badJSON, badErr := toolList[0].Call(t.Context(), json.RawMessage("{")); badErr != nil || !badJSON.IsError {
		t.Fatalf("malformed JSON Call() = (%+v, %v), want IsError=true", badJSON, badErr)
	}
	if emptySnap := callOK(t, snapTool, `{}`); emptySnap.Content != "(empty snapshot)" {
		t.Fatalf("empty snap content = %q", emptySnap.Content)
	}

	// BrowserUnavailable on nest and node returns IsError=true.
	nestMem.Connect(nesttest.Peer{BrowserUnavailable: true})
	nodesMem.Connect(laptop, nodestest.Peer{BrowserUnavailable: true})
	callFail(t, tabsTool, `{}`, ui.ErrUnavailable.Error())
	callFail(t, snapTool, `{"target":"laptop"}`, ui.ErrUnavailable.Error())
	callFail(t, actTool, `{"target":"laptop","steps":[{"kind":"wait_settle"}]}`, ui.ErrUnavailable.Error())

	// Invalid arguments return err==nil and IsError==true.
	callFail(t, tabsTool, `{"op":"unknown"}`, "invalid op")
	callFail(t, tabsTool, `{"op":"open"}`, "url is required")
	callFail(t, tabsTool, `{"op":"activate"}`, "tab_id is required")
	callFail(t, tabsTool, `{"op":"close","tab_id":"   "}`, "tab_id is required")
	callFail(t, tabsTool, `{"extra":1}`)
	callFail(t, snapTool, `{"max_edge":-1}`, "non-negative")
	callFail(t, actTool, `{}`)
	callFail(t, actTool, `{"steps":[]}`, "at least one action")
	callFail(t, actTool, `{"steps":[{"kind":"explode"}]}`, "invalid action kind")
	callFail(t, actTool, `{"steps":[{"kind":"click","x":10}]}`, "x and y must be provided together")
	callFail(t, actTool, `{"steps":[{"kind":"drag","to_y":10}]}`, "to_x and to_y must be provided together")
	callFail(t, actTool, `{"steps":[{"kind":"wait_settle","timeout_ms":-10}]}`, "timeout_ms must be non-negative")
	callFail(t, actTool, `{"steps":[{"kind":"click"}],"max_edge":-2}`, "non-negative")
	callFail(t, actTool, `{"steps":[{"kind":"click"}],"unknown":true}`)

	// Default ResolveNode (nil) uses nodes.ParseName, and partial configs report unconfigured target sides.
	t.Run("default_resolve_and_partial_config", func(t *testing.T) {
		t.Parallel()
		nestOnly, err := uitools.BrowserTools(uitools.Config{NestBrowser: nesttest.New()})
		if err != nil {
			t.Fatalf("BrowserTools(nestOnly) = %v", err)
		}
		callFail(t, nestOnly[0], `{"target":"laptop"}`, "not configured for nodes")
		callFail(t, nestOnly[0], `{"target":"Bad Node!"}`, nodes.ErrInvalidName.Error())

		nodesOnly, err := uitools.BrowserTools(uitools.Config{NodesBrowser: nodestest.New()})
		if err != nil {
			t.Fatalf("BrowserTools(nodesOnly) = %v", err)
		}
		callFail(t, nodesOnly[0], `{}`, "not configured on nest")
		callFail(t, nodesOnly[0], `{"target":"laptop"}`, "not connected")
	})

	if len(*pending) != 0 {
		t.Fatalf("pending approvals = %+v, want none", *pending)
	}
}

// Pipeline: Built-in screen tools execute without approval cards and return vision blobs
func TestPipelineBuiltInScreenToolsExecuteWithoutApprovalCardsAndReturnVisionBlobs(t *testing.T) {
	t.Parallel()

	if _, err := uitools.ScreenTools(uitools.Config{}); err == nil {
		t.Fatal("ScreenTools(Config{}) = nil, want error")
	}

	laptop := nodestest.Name(t, "laptop")
	nestMem := nesttest.New()
	nodesMem := nodestest.New()
	cfg := uitools.Config{
		NestScreen:  nestMem,
		NodesScreen: nodesMem,
		ResolveNode: newResolver(t, map[string]nodes.Name{"laptop": laptop, laptopUUID: laptop}),
	}
	toolList, err := uitools.ScreenTools(cfg)
	if err != nil {
		t.Fatalf("ScreenTools() error = %v", err)
	}
	if len(toolList) != 3 {
		t.Fatalf("ScreenTools() len = %d, want 3", len(toolList))
	}
	byName, pending := gateTools(t, toolList)
	windowsTool := byName["screen_windows"]
	snapTool := byName["screen_snapshot"]
	actTool := byName["screen_act"]

	// Disconnected nest & node return IsError: true.
	callFail(t, windowsTool, `{}`, "not connected")
	callFail(t, windowsTool, `{"target":"laptop"}`, "not connected")

	nestJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x0a}
	nodeJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x0b}
	nestMem.Connect(nesttest.Peer{
		Windows: []ui.Window{
			{ID: "w1", Title: "Editor", App: "code", Focused: true, Monitor: 0, Bounds: ui.Rect{X: 0, Y: 0, W: 1920, H: 1080}},
		},
		ScreenSnapshot: ui.Snapshot{
			ID: "ss1", Title: "Editor", Width: 800, Height: 600,
			Elements: []ui.Element{{Ref: "@e1", Role: "menu", Name: "File"}},
			JPEG:     nestJPEG,
		},
		ScreenActResult: ui.ActResult{
			Completed:       1,
			Interrupted:     true,
			InterruptReason: "physical mouse moved",
			Snapshot:        ui.Snapshot{ID: "ss2", Elements: []ui.Element{{Ref: "@e2", Role: "dialog", Name: "Save"}}, JPEG: nestJPEG},
		},
	})
	nodesMem.Connect(laptop, nodestest.Peer{
		ScreenSnapshot: ui.Snapshot{
			ID:       "ns1",
			Elements: []ui.Element{{Ref: "@e1", Role: "button", Name: "OK"}},
			JPEG:     nodeJPEG,
		},
		ScreenActResult: ui.ActResult{
			Completed: 2,
			Snapshot:  ui.Snapshot{ID: "ns2", Elements: []ui.Element{{Ref: "@e1", Role: "label", Name: "Saved"}}, JPEG: nodeJPEG},
		},
	})

	// screen_windows: empty on node and non-empty + focus_window_id on nest.
	emptyWin := callOK(t, windowsTool, `{"target":"laptop"}`)
	if emptyWin.Content != "no open desktop windows" {
		t.Fatalf("empty windows = %q", emptyWin.Content)
	}
	nestWin := callOK(t, windowsTool, `{"focus_window_id":"w1"}`)
	if !strings.Contains(nestWin.Content, `id=w1 focused=true app="code" title="Editor" monitor=0 bounds=(0,0 1920x1080)`) {
		t.Fatalf("nest windows = %q", nestWin.Content)
	}
	if got := nestMem.ScreenWindowsCalls(); len(got) != 1 || got[0].FocusWindowID != "w1" {
		t.Fatalf("ScreenWindowsCalls = %+v", got)
	}

	// screen_snapshot: crop rect + vision=true attaches JPEG blob and defaults marks=true.
	nestSnap := callOK(t, snapTool, `{"window_id":"w1","vision":true,"crop":{"x":10,"y":20,"w":800,"h":600},"max_edge":1024}`)
	if len(nestSnap.Blobs) != 1 || nestSnap.Blobs[0].Name != "snapshot.jpg" || nestSnap.Blobs[0].MimeType != "image/jpeg" || !bytes.Equal(nestSnap.Blobs[0].Data, nestJPEG) {
		t.Fatalf("nest screen snapshot blobs = %+v", nestSnap.Blobs)
	}
	if got := nestMem.ScreenSnapshotCalls(); len(got) != 1 || !got[0].Marks || got[0].Crop == nil || *got[0].Crop != (ui.Rect{X: 10, Y: 20, W: 800, H: 600}) || got[0].MaxEdge != 1024 {
		t.Fatalf("ScreenSnapshotCalls = %+v", got)
	}

	nodeSnap := callOK(t, snapTool, fmt.Sprintf(`{"target":%q,"vision":true,"marks":false}`, laptopUUID))
	if len(nodeSnap.Blobs) != 1 || !bytes.Equal(nodeSnap.Blobs[0].Data, nodeJPEG) {
		t.Fatalf("node screen snapshot blobs = %+v", nodeSnap.Blobs)
	}
	if got := nodesMem.ScreenSnapshotCalls(laptop); len(got) != 1 || got[0].Marks {
		t.Fatalf("node ScreenSnapshotCalls = %+v", got)
	}

	// screen_act: human takeover on nest and normal completion on paired node.
	interruptedAct := callOK(t, actTool, `{"window_id":"w1","snapshot_id":"ss1","vision":true,"steps":[{"kind":"click","ref":"@e1"}]}`)
	for _, sub := range []string{`completed=1 interrupted=true interrupt_reason="physical mouse moved"`, "snapshot:\nsnapshot_id: ss2", `@e2 [dialog] "Save"`} {
		if !strings.Contains(interruptedAct.Content, sub) {
			t.Fatalf("interrupted screen_act content %q missing %q", interruptedAct.Content, sub)
		}
	}
	if len(interruptedAct.Blobs) != 1 || !bytes.Equal(interruptedAct.Blobs[0].Data, nestJPEG) {
		t.Fatalf("interrupted screen_act blobs = %+v", interruptedAct.Blobs)
	}

	okNodeAct := callOK(t, actTool, fmt.Sprintf(`{"target":%q,"vision":true,"steps":[{"kind":"type","text":"hello"},{"kind":"press","key":"Enter"}]}`, laptopUUID))
	if !strings.Contains(okNodeAct.Content, "completed=2 interrupted=false") || !strings.Contains(okNodeAct.Content, `@e1 [label] "Saved"`) {
		t.Fatalf("node screen_act content = %q", okNodeAct.Content)
	}
	if len(okNodeAct.Blobs) != 1 || !bytes.Equal(okNodeAct.Blobs[0].Data, nodeJPEG) {
		t.Fatalf("node screen_act blobs = %+v", okNodeAct.Blobs)
	}

	// RF-1: mid-batch screen_act failure sets IsError=true while preserving refreshed snapshot and JPEG blob.
	screenErrJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x0c}
	nodesMem.Connect(laptop, nodestest.Peer{
		ScreenActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
			return ui.ActResult{
				Completed: 1,
				Snapshot: ui.Snapshot{
					ID:       "ns-err",
					Elements: []ui.Element{{Ref: "@e1", Role: "window", Name: "Dialog"}},
					JPEG:     screenErrJPEG,
				},
			}, errors.New("step 1: stale ref @e2")
		},
	})
	partialScreenRes, err := actTool.Call(t.Context(), json.RawMessage(fmt.Sprintf(`{"target":%q,"vision":true,"steps":[{"kind":"click","ref":"@e1"},{"kind":"click","ref":"@e2"}]}`, laptopUUID)))
	if err != nil {
		t.Fatalf("mid-batch screen_act err = %v, want nil", err)
	}
	if !partialScreenRes.IsError {
		t.Fatalf("mid-batch screen_act IsError = false (%q), want true", partialScreenRes.Content)
	}
	for _, sub := range []string{
		"completed=1 interrupted=false",
		`error="step 1: stale ref @e2"`,
		"snapshot:\nsnapshot_id: ns-err",
		`@e1 [window] "Dialog"`,
	} {
		if !strings.Contains(partialScreenRes.Content, sub) {
			t.Fatalf("mid-batch screen_act content %q missing %q", partialScreenRes.Content, sub)
		}
	}
	if len(partialScreenRes.Blobs) != 1 || partialScreenRes.Blobs[0].Name != "snapshot.jpg" || partialScreenRes.Blobs[0].MimeType != "image/jpeg" || !bytes.Equal(partialScreenRes.Blobs[0].Data, screenErrJPEG) {
		t.Fatalf("mid-batch screen_act blobs = %+v", partialScreenRes.Blobs)
	}

	// Displayless host (ScreenUnavailable) and invalid arguments return err==nil and IsError==true.
	nestMem.Connect(nesttest.Peer{ScreenUnavailable: true})
	nodesMem.Connect(laptop, nodestest.Peer{ScreenUnavailable: true})
	callFail(t, windowsTool, `{}`, ui.ErrUnavailable.Error())
	callFail(t, snapTool, `{"target":"laptop"}`, ui.ErrUnavailable.Error())
	callFail(t, actTool, `{"target":"laptop","steps":[{"kind":"click","x":1,"y":2}]}`, ui.ErrUnavailable.Error())

	callFail(t, snapTool, `{"crop":{"x":0,"y":0,"w":0,"h":100}}`, "positive")
	callFail(t, snapTool, `{"crop":{"x":0,"y":0,"w":100,"h":-5}}`, "positive")
	callFail(t, snapTool, `{"max_edge":-1}`, "non-negative")
	callFail(t, actTool, `{"steps":[]}`, "at least one action")
	callFail(t, actTool, `{"steps":[{"kind":"bogus"}]}`, "invalid desktop action kind")
	callFail(t, actTool, `{"steps":[{"kind":"navigate","text":"https://duq.dev"}]}`, "invalid desktop action kind")
	callFail(t, actTool, `{"steps":[{"kind":"eval_js","text":"1+1"}]}`, "invalid desktop action kind")
	callFail(t, actTool, `{"steps":[{"kind":"click","x":5}]}`, "x and y must be provided together")
	callFail(t, actTool, `{"steps":[{"kind":"click"}],"max_edge":-1}`, "non-negative")
	callFail(t, windowsTool, `{"extra":true}`)

	if strings.Contains(string(actTool.InputSchema), "eval_js") || strings.Contains(string(actTool.InputSchema), "navigate") {
		t.Fatalf("screen_act InputSchema leaked browser-only actions: %s", string(actTool.InputSchema))
	}
	if !strings.Contains(string(actTool.InputSchema), "wait (fixed pause") {
		t.Fatalf("screen_act InputSchema missing wait action documentation: %s", string(actTool.InputSchema))
	}
	nestMem.Connect(nesttest.Peer{})
	if res, err := actTool.Call(t.Context(), json.RawMessage(`{"steps":[{"kind":"wait","timeout_ms":250}]}`)); err != nil || res.IsError {
		t.Fatalf("screen_act(wait) = (%+v, %v), want ok", res, err)
	}

	t.Run("default_resolve_and_partial_config", func(t *testing.T) {
		t.Parallel()
		nestOnly, err := uitools.ScreenTools(uitools.Config{NestScreen: nesttest.New()})
		if err != nil {
			t.Fatalf("ScreenTools(nestOnly) = %v", err)
		}
		callFail(t, nestOnly[0], `{"target":"laptop"}`, "not configured for nodes")
		callFail(t, nestOnly[0], `{"target":"Bad Node!"}`, nodes.ErrInvalidName.Error())

		nodesOnly, err := uitools.ScreenTools(uitools.Config{NodesScreen: nodestest.New()})
		if err != nil {
			t.Fatalf("ScreenTools(nodesOnly) = %v", err)
		}
		callFail(t, nodesOnly[0], `{}`, "not configured on nest")
		callFail(t, nodesOnly[0], `{"target":"laptop"}`, "not connected")
	})

	if len(*pending) != 0 {
		t.Fatalf("pending approvals = %+v, want none", *pending)
	}
}
