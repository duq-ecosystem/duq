package tools

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
	"github.com/duq-ecosystem/duq/internal/ui"
)

const (
	defaultUITaskMaxSteps  = 12
	maxUITaskSteps         = 25
	maxSummaryBytes        = 4096
	maxHistoryFieldBytes   = 140
	maxCommandSummaryBytes = 120
	maxTextSummaryBytes    = 80
	maxStepSummaryBytes    = 256
	maxSummaryDepth        = 3
	maxLastSteps           = 5
	minTrimmedTextBytes    = 256

	domainBrowser = "browser"
	domainScreen  = "screen"
	domainAll     = "all"

	statusCompleted   = "completed"
	statusInterrupted = "interrupted"
	statusNeedsOwner  = "needs_owner"
	statusMaxSteps    = "max_steps_reached"

	needsOwnerMarker = "[NEEDS_OWNER]"
)

const uiTaskSystemPrompt = `You are Duq's fast UI-Executor operating browser and/or desktop UI tools on one target host.
Start directly from the pre-seeded initial UI state in the prompt instead of re-listing windows/tabs; for desktop tasks, [screen_windows] is pre-seeded — if the target app is not open yet, launch it directly with host_exec(background=true), or if it is already open, call screen_snapshot(window_id=...) on that target window first.
Batch consecutive actions into one *_act call when @e1..@eN refs or keyboard shortcuts are known (for example, typing an expression and pressing Return in one screen_act call), and read the post-action snapshot returned by *_act.
Both host_exec(background=true) and browser_tabs(op="open"|"activate") automatically return the new window or tab @e1..@eN snapshot in the same tool result — act directly on those refs without calling *_snapshot first.
Temporary browser tabs (keep_opened_tabs=false) and temporary desktop windows opened via host_exec(background=true, keep_open=false) are closed automatically when ui_task completes: once you see the needed answer or state in the snapshot, stop calling tools and reply immediately without spending extra tool calls closing them (pass keep_open=true only when the owner asked to leave the app open).
Use vision=false when @e1..@eN labels suffice; use vision=true only when visual layout, unmarked controls, or icons require inspection.
Never solve or bypass CAPTCHAs, anti-bot challenges, 2FA codes, passwords not explicitly given in the goal, or payment/irreversible confirmations; when blocked by one, stop calling tools and start your reply with [NEEDS_OWNER] followed by what requires the owner.
If an action reports human takeover / interrupted, stop calling tools immediately and state what was interrupted.
As soon as the goal is accomplished, stop calling tools and reply with a concise factual summary.`

type uiTaskArgs struct {
	Goal              string `json:"goal" jsonschema:"Short 1-sentence outcome objective (e.g. 'Open Calculator, compute 144 * 25, and return the result'). Do NOT pass step-by-step tool instructions"`
	Domain            string `json:"domain" jsonschema:"UI domain to operate on: \"browser\", \"screen\", or \"all\""`
	Target            string `json:"target,omitempty" jsonschema:"Target host: omit or \"nest\" for server, or a paired node slug or UUID"`
	MaxSteps          int    `json:"max_steps,omitempty" jsonschema:"Maximum UI tool calls across the task (1..25, defaults to 12)"`
	Vision            *bool  `json:"vision,omitempty" jsonschema:"Allow Set-of-Marks JPEG screenshots when helpful (defaults to true)"`
	CaptureScreenshot bool   `json:"capture_screenshot,omitempty" jsonschema:"Capture and return a clean final JPEG screenshot blob (without Set-of-Marks labels) of the active tab or window before closing temporary tabs/apps, ready for send_file(blob_id=\"latest\")"`
	KeepOpenedTabs    bool   `json:"keep_opened_tabs,omitempty" jsonschema:"Default false. Leave false whenever opening a tab to read, fill, or check something and report back (even if the goal says 'open X and tell me Y'). Set true ONLY when the owner wants the tab left open after completion so they can browse it themselves"`
	KeepOpenedApps    bool   `json:"keep_opened_apps,omitempty" jsonschema:"Default false. Leave false whenever launching an app to compute, check, or act and report back. Set true ONLY when the owner wants the desktop app left open after completion so they can use it themselves"`
}

type preSeededFrame struct {
	windows         string
	screenSnapshot  string
	tabs            string
	browserSnapshot string
}

type taskRunner struct {
	cheapEngine       engine.Engine
	cheapFits         func(engine.Request) bool
	tagStep           func(context.Context) context.Context
	onStep            func(ctx context.Context, action, argsSummary, resultSummary string, dur time.Duration, ok bool)
	endSessions       func(ctx context.Context, closeWindowIDs []string, endSession bool)
	goal              string
	domain            string
	pinnedTarget      string
	maxSteps          int
	captureScreenshot bool
	keepOpenedTabs    bool
	keepOpenedApps    bool
	offered           []tools.Tool
	byName            map[string]tools.Tool

	mu              sync.Mutex
	visionAllowed   bool
	usedVision      bool
	stepsUsed       int
	budgetExhausted bool
	interrupted     bool
	interruptReason string
	lastDomain      string
	activeTabID     string
	activeWindowID  string
	lastURL         string
	lastTitle       string
	lastSnapshotID  string
	lastSnapText    string
	openedTabs      []ui.Tab
	openedWindowIDs []string
	history         []string
}

// UITaskTool returns the pre-seeded single-step native MCP ui_task executor (Consequences: false) over CheapEngine.
func UITaskTool(cfg Config) (tools.Tool, error) {
	if cfg.CheapEngine == nil {
		return tools.Tool{}, errors.New("ui tools: cheap engine is nil")
	}
	if cfg.NestBrowser == nil && cfg.NodesBrowser == nil && cfg.NestScreen == nil && cfg.NodesScreen == nil {
		return tools.Tool{}, errors.New("ui tools: no browser or screen ports configured")
	}
	schema, e1 := toolschema.For[uiTaskArgs]()
	execSchema, e2 := toolschema.For[hostExecArgs]()
	if err := errors.Join(e1, e2); err != nil {
		return tools.Tool{}, err
	}
	return tools.Tool{
		Name:        "ui_task",
		Description: "Execute a browser, desktop GUI app, or cross-domain UI objective in one fast delegated call. ui_task already launches desktop GUI applications itself and automatically closes temporary windows and browser tabs on completion — call ui_task directly as your first and only tool call with a short 1-sentence goal, without calling node_exec/bash before or after.",
		InputSchema: schema,
		Bounded:     true,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			runner, reason, err := newTaskRunner(ctx, cfg, schema, execSchema, raw)
			if err != nil {
				return tools.Result{}, err
			}
			if reason != "" {
				return failResult(reason)
			}
			return runner.run(ctx)
		},
	}, nil
}

func newTaskRunner(ctx context.Context, cfg Config, schema, execSchema, raw json.RawMessage) (*taskRunner, string, error) {
	args, reason, err := decodeArgs[uiTaskArgs](schema, raw)
	if err != nil || reason != "" {
		return nil, reason, err
	}
	goal, domain, maxSteps, vision, reason := validateTaskArgs(args)
	if reason != "" {
		return nil, reason, nil
	}
	route, failReason := resolveTarget(ctx, cfg, args.Target)
	if failReason != "" {
		return nil, failReason, nil
	}
	if portReason := checkDomainPorts(cfg, domain, route.isNest); portReason != "" {
		return nil, portReason, nil
	}
	offered, pinnedTarget, err := buildUniformTools(cfg, route, execSchema)
	if err != nil {
		return nil, "", err
	}
	byName := make(map[string]tools.Tool, len(offered))
	for _, tl := range offered {
		byName[tl.Name] = tl
	}
	return &taskRunner{
		cheapEngine:       cfg.CheapEngine,
		cheapFits:         cfg.CheapFits,
		tagStep:           cfg.TagStep,
		onStep:            cfg.OnStep,
		endSessions:       buildSessionEnder(cfg, route, domain),
		goal:              goal,
		domain:            domain,
		pinnedTarget:      pinnedTarget,
		maxSteps:          maxSteps,
		captureScreenshot: args.CaptureScreenshot,
		keepOpenedTabs:    args.KeepOpenedTabs,
		keepOpenedApps:    args.KeepOpenedApps,
		offered:           offered,
		byName:            byName,
		visionAllowed:     vision,
	}, "", nil
}

func validateTaskArgs(args uiTaskArgs) (goal, domain string, maxSteps int, vision bool, reason string) {
	goal = strings.TrimSpace(args.Goal)
	if goal == "" {
		return "", "", 0, false, "goal is required"
	}
	domain = strings.TrimSpace(args.Domain)
	if domain != domainBrowser && domain != domainScreen && domain != domainAll {
		return "", "", 0, false, fmt.Sprintf("invalid domain %q: must be %q, %q, or %q", args.Domain, domainBrowser, domainScreen, domainAll)
	}
	maxSteps = args.MaxSteps
	if maxSteps == 0 {
		maxSteps = defaultUITaskMaxSteps
	}
	if maxSteps < 0 || maxSteps > maxUITaskSteps {
		return "", "", 0, false, fmt.Sprintf("max_steps must be between 1 and %d", maxUITaskSteps)
	}
	vision = true
	if args.Vision != nil {
		vision = *args.Vision
	}
	return goal, domain, maxSteps, vision, ""
}

// buildUniformTools constructs a stable tool schema list for all ports configured on cfg so warm runtime adapters
// (rt.serves) never restart subprocesses when domain or target varies across ui_task invocations.
func buildUniformTools(cfg Config, route targetRoute, execSchema json.RawMessage) ([]tools.Tool, string, error) {
	innerCfg := cfg
	pinned := "nest"
	if !route.isNest {
		pinned = route.node.String()
		innerCfg.ResolveNode = func(context.Context, string) (nodes.Name, error) { return route.node, nil }
	}
	var list []tools.Tool
	if cfg.NestBrowser != nil || cfg.NodesBrowser != nil {
		bList, err := BrowserTools(innerCfg)
		if err != nil {
			return nil, "", err
		}
		list = append(list, bList...)
	}
	if cfg.NestScreen != nil || cfg.NodesScreen != nil {
		sList, err := ScreenTools(innerCfg)
		if err != nil {
			return nil, "", err
		}
		list = append(list, sList...)
	}
	if cfg.NestExec != nil || cfg.NodesExec != nil {
		list = append(list, hostExecTool(innerCfg, execSchema))
	}
	for i, tl := range list {
		list[i] = wrapStepEmitter(tl)
		if cfg.WrapTool != nil {
			list[i] = cfg.WrapTool(list[i])
		}
	}
	return list, pinned, nil
}

type stepEmitterKey struct{}

func withStepEmitter(ctx context.Context, fn func(context.Context, tools.Result)) context.Context {
	return context.WithValue(ctx, stepEmitterKey{}, fn)
}

func wrapStepEmitter(tl tools.Tool) tools.Tool {
	orig := tl.Call
	tl.Call = func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
		emit, ok := ctx.Value(stepEmitterKey{}).(func(context.Context, tools.Result))
		res, err := orig(ctx, raw)
		if err == nil && ok {
			emit(ctx, res)
		}
		return res, err
	}
	return tl
}

func checkDomainPorts(cfg Config, domain string, isNest bool) string {
	if usesBrowserDomain(domain) && !hasBrowserPort(cfg, isNest) {
		return missingPortMessage("browser", isNest)
	}
	if usesScreenDomain(domain) && !hasScreenPort(cfg, isNest) {
		return missingPortMessage("screen", isNest)
	}
	return ""
}

func usesBrowserDomain(domain string) bool { return domain == domainBrowser || domain == domainAll }
func usesScreenDomain(domain string) bool  { return domain == domainScreen || domain == domainAll }

func hasBrowserPort(cfg Config, isNest bool) bool {
	if isNest {
		return cfg.NestBrowser != nil
	}
	return cfg.NodesBrowser != nil
}

func hasScreenPort(cfg Config, isNest bool) bool {
	if isNest {
		return cfg.NestScreen != nil
	}
	return cfg.NodesScreen != nil
}

func missingPortMessage(capability string, isNest bool) string {
	if isNest {
		return capability + " is not configured on nest"
	}
	return capability + " is not configured for nodes"
}

func (r *taskRunner) List(context.Context) ([]tools.Tool, error) {
	return slices.Clone(r.offered), nil
}

func (r *taskRunner) Call(ctx context.Context, name string, rawArgs json.RawMessage) (tools.Result, error) {
	r.mu.Lock()
	tl, ok := r.byName[name]
	if !ok {
		r.mu.Unlock()
		return tools.UnknownTool(name), nil
	}
	if domainErr := r.checkToolDomain(name); domainErr != "" {
		r.mu.Unlock()
		return failResult(domainErr)
	}
	if notice, allowed := r.checkBudget(); !allowed {
		r.mu.Unlock()
		return notice, nil
	}
	visionAllowed := r.visionAllowed
	r.stepsUsed++
	stepIdx := r.stepsUsed
	r.mu.Unlock()

	started := time.Now()
	pinnedRaw, badReason := pinToolArgs(rawArgs, r.pinnedTarget, visionAllowed)
	if badReason != "" {
		res := tools.Result{Content: badReason, IsError: true}
		return r.finishStep(ctx, stepIdx, name, rawArgs, res, uiObservation{}, time.Since(started), false), nil
	}
	res, obs, emitted, err := r.invokePinnedTool(ctx, tl, name, pinnedRaw, started)
	if err != nil {
		r.emitStep(ctx, name, safeStepSummary(pinnedRaw), "error: "+sanitizeStepText(err.Error(), maxHistoryFieldBytes), time.Since(started), false)
		return tools.Result{}, err
	}
	if name == "browser_tabs" && !res.IsError && obs.activeTabID != "" {
		r.attachActiveTabSnapshot(ctx, obs.activeTabID, &res, &obs)
	}
	return r.finishStep(ctx, stepIdx, name, pinnedRaw, res, obs, time.Since(started), emitted), nil
}

func (r *taskRunner) invokePinnedTool(ctx context.Context, tl tools.Tool, name string, pinnedRaw json.RawMessage, started time.Time) (tools.Result, uiObservation, bool, error) {
	var (
		obs     uiObservation
		emitted bool
	)
	stepCtx := withStepEmitter(withObservation(ctx, &obs), func(callCtx context.Context, res tools.Result) {
		emitted = true
		r.emitStep(callCtx, name, safeStepSummary(pinnedRaw), summarizeStepResult(res, obs), time.Since(started), !res.IsError)
	})
	res, err := tl.Call(stepCtx, pinnedRaw)
	return res, obs, emitted, err
}

func (r *taskRunner) finishStep(ctx context.Context, stepIdx int, name string, args json.RawMessage, res tools.Result, obs uiObservation, dur time.Duration, emitted bool) tools.Result {
	r.mu.Lock()
	if !r.visionAllowed {
		res.Blobs = nil
	}
	if len(res.Blobs) > 0 {
		r.usedVision = true
	}
	argsSummary, resSummary := r.recordStep(stepIdx, name, args, res, obs)
	r.mu.Unlock()
	if !emitted {
		r.emitStep(ctx, name, argsSummary, resSummary, dur, !res.IsError)
	}
	return res
}

func (r *taskRunner) emitStep(ctx context.Context, action, argsSummary, resultSummary string, dur time.Duration, ok bool) {
	if r.onStep != nil {
		r.onStep(ctx, action, argsSummary, resultSummary, dur, ok)
	}
}

func (r *taskRunner) attachActiveTabSnapshot(ctx context.Context, tabID string, res *tools.Result, obs *uiObservation) {
	snapTool, ok := r.byName["browser_snapshot"]
	if !ok {
		return
	}
	snapArg, ok := r.marshalPinnedArgs(map[string]any{"tab_id": tabID, "vision": false})
	if !ok {
		return
	}
	var snapObs uiObservation
	snapRes, err := snapTool.Call(withObservation(ctx, &snapObs), snapArg)
	if err != nil || snapRes.IsError || strings.TrimSpace(snapRes.Content) == "" {
		return
	}
	res.Content += "\nsnapshot:\n" + snapRes.Content
	if snapObs.hasSnapshot {
		obs.hasSnapshot = true
		obs.snapshot = snapObs.snapshot
	}
}

func (r *taskRunner) checkToolDomain(name string) string {
	if strings.HasPrefix(name, "browser_") && !usesBrowserDomain(r.domain) {
		return fmt.Sprintf("tool %s is not enabled for domain=%q", name, r.domain)
	}
	if strings.HasPrefix(name, "screen_") && !usesScreenDomain(r.domain) {
		return fmt.Sprintf("tool %s is not enabled for domain=%q", name, r.domain)
	}
	return ""
}

func (r *taskRunner) checkBudget() (tools.Result, bool) {
	if r.interrupted {
		note := cmp.Or(r.interruptReason, "human takeover")
		return tools.Result{Content: "[halted: human takeover detected (" + note + "); stop calling tools]"}, false
	}
	if r.stepsUsed >= r.maxSteps {
		r.budgetExhausted = true
		return tools.Result{Content: "[max_steps reached: stop calling UI tools and summarize progress]"}, false
	}
	return tools.Result{}, true
}

func pinToolArgs(raw json.RawMessage, target string, visionAllowed bool) (json.RawMessage, string) {
	normalized := tools.Arguments(string(raw))
	var obj map[string]any
	if err := json.Unmarshal(normalized, &obj); err != nil || obj == nil {
		return nil, "arguments must be a JSON object"
	}
	obj["target"] = target
	if !visionAllowed {
		delete(obj, "vision")
		delete(obj, "marks")
	}
	encoded, err := json.Marshal(obj)
	if err != nil {
		return nil, err.Error()
	}
	return encoded, ""
}

func (r *taskRunner) recordStep(stepIdx int, name string, args json.RawMessage, res tools.Result, obs uiObservation) (argsSummary, resSummary string) {
	if obs.interrupted {
		r.interrupted = true
		r.interruptReason = cmp.Or(strings.TrimSpace(obs.interruptReason), "human takeover")
	}
	r.trackStepDomain(name)
	r.trackTabs(obs)
	r.trackWindows(obs)
	if obs.hasSnapshot {
		r.recordSnapshot(obs.snapshot)
	}
	argsSummary = safeStepSummary(args)
	resSummary = summarizeStepResult(res, obs)
	entry := fmt.Sprintf("step %d: %s(%s) -> %s", stepIdx, name, argsSummary, resSummary)
	r.history = append(r.history, entry)
	return argsSummary, resSummary
}

func (r *taskRunner) trackStepDomain(name string) {
	switch {
	case strings.HasPrefix(name, "browser_"):
		r.lastDomain = domainBrowser
	case strings.HasPrefix(name, "screen_"), name == "host_exec":
		r.lastDomain = domainScreen
	}
}

func (r *taskRunner) trackTabs(obs uiObservation) {
	if obs.hasOpenedTab && obs.openedTab.ID != "" {
		if idx := slices.IndexFunc(r.openedTabs, func(t ui.Tab) bool { return t.ID == obs.openedTab.ID }); idx >= 0 {
			r.openedTabs[idx] = obs.openedTab
		} else {
			r.openedTabs = append(r.openedTabs, obs.openedTab)
		}
	}
	if obs.activeTabID != "" {
		r.activeTabID = obs.activeTabID
	}
	if obs.closedTabID != "" {
		r.openedTabs = slices.DeleteFunc(r.openedTabs, func(t ui.Tab) bool { return t.ID == obs.closedTabID })
		if r.activeTabID == obs.closedTabID {
			r.activeTabID = ""
		}
	}
}

func (r *taskRunner) trackWindows(obs uiObservation) {
	if obs.openedWindowID != "" {
		if !slices.Contains(r.openedWindowIDs, obs.openedWindowID) {
			r.openedWindowIDs = append(r.openedWindowIDs, obs.openedWindowID)
		}
		r.activeWindowID = obs.openedWindowID
		return
	}
	if obs.focusedWindowID != "" && r.activeWindowID == "" {
		r.activeWindowID = obs.focusedWindowID
	}
}

func (r *taskRunner) recordSnapshot(snap ui.Snapshot) {
	if snap.ID != "" {
		r.lastSnapshotID = snap.ID
	}
	if snap.Title != "" {
		r.lastTitle = snap.Title
	}
	if snap.URL != "" {
		r.lastURL = snap.URL
	}
	if text := snap.Text(); text != "" {
		r.lastSnapText = text
	}
}

func (r *taskRunner) prefetchFirstFrame(ctx context.Context) preSeededFrame {
	var (
		wg       sync.WaitGroup
		frame    preSeededFrame
		browserO uiObservation
	)
	if usesScreenDomain(r.domain) {
		wg.Go(func() {
			frame.windows = r.prefetchScreenWindows(ctx)
		})
	}
	if usesBrowserDomain(r.domain) {
		wg.Go(func() {
			frame.tabs, frame.browserSnapshot = r.prefetchBrowserFrame(ctx, &browserO)
		})
	}
	wg.Wait()

	r.mu.Lock()
	if browserO.hasSnapshot {
		r.recordSnapshot(browserO.snapshot)
	}
	r.mu.Unlock()
	return frame
}

func (r *taskRunner) prefetchScreenWindows(ctx context.Context) string {
	targetArg, ok := r.marshalPinnedArgs(nil)
	if !ok {
		return ""
	}
	var winObs uiObservation
	if tl, hasWin := r.byName["screen_windows"]; hasWin {
		if res, err := tl.Call(withObservation(ctx, &winObs), targetArg); err == nil && !res.IsError {
			return res.Content
		}
	}
	return ""
}

func (r *taskRunner) prefetchBrowserFrame(ctx context.Context, obs *uiObservation) (tabs, snapshot string) {
	tabsTool, hasTabs := r.byName["browser_tabs"]
	if !hasTabs {
		return "", ""
	}
	listArg, ok := r.marshalPinnedArgs(map[string]any{"op": "list"})
	if !ok {
		return "", ""
	}
	res, err := tabsTool.Call(ctx, listArg)
	if err != nil || res.IsError {
		return "", ""
	}
	tabs = res.Content
	if strings.HasPrefix(tabs, "no open browser tabs") {
		return tabs, ""
	}
	snapArg, ok := r.marshalPinnedArgs(map[string]any{"vision": false})
	if ok {
		if snapTool, hasSnap := r.byName["browser_snapshot"]; hasSnap {
			if snapRes, sErr := snapTool.Call(withObservation(ctx, obs), snapArg); sErr == nil && !snapRes.IsError {
				snapshot = snapRes.Content
			}
		}
	}
	return tabs, snapshot
}

func (r *taskRunner) marshalPinnedArgs(extra map[string]any) (json.RawMessage, bool) {
	payload := make(map[string]any, len(extra)+1)
	payload["target"] = r.pinnedTarget
	for k, v := range extra {
		payload[k] = v
	}
	raw, err := json.Marshal(payload)
	return raw, err == nil
}

func (r *taskRunner) run(ctx context.Context) (tools.Result, error) {
	if err := ctx.Err(); err != nil {
		return tools.Result{}, err
	}
	frame := r.prefetchFirstFrame(ctx)
	if err := ctx.Err(); err != nil {
		return tools.Result{}, err
	}
	reply, err := r.runStep(ctx, frame)
	if err != nil && r.tryDisableVisionOnReject(ctx, err) {
		reply, err = r.runStep(ctx, frame)
	}
	if err != nil {
		if ctx.Err() != nil {
			return tools.Result{}, ctx.Err()
		}
		if status, summary, ok := r.interruptedOutcome(""); ok {
			return r.finalize(ctx, status, summary), nil
		}
		return failResult("ui_task failed: " + err.Error())
	}
	status, summary := r.classifyReply(reply.Message.Text())
	return r.finalize(ctx, status, summary), nil
}

func (r *taskRunner) runStep(ctx context.Context, frame preSeededFrame) (engine.Reply, error) {
	if r.tagStep != nil {
		ctx = r.tagStep(ctx)
	}
	return r.cheapEngine.Step(ctx, r.fitRequest(frame))
}

func (r *taskRunner) tryDisableVisionOnReject(ctx context.Context, err error) bool {
	if ctx.Err() != nil || !errors.Is(err, engine.ErrMediaUnsupported) {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.visionAllowed || r.interrupted {
		return false
	}
	r.visionAllowed = false
	return true
}

func (r *taskRunner) interruptedOutcome(fallback string) (string, string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.interrupted {
		return "", "", false
	}
	return statusInterrupted, cmp.Or(r.interruptReason, fallback, "human takeover"), true
}

func (r *taskRunner) classifyReply(rawText string) (string, string) {
	note := strings.TrimSpace(rawText)
	if status, summary, ok := r.interruptedOutcome(note); ok {
		return status, summary
	}
	if after, ok := cutNeedsOwnerMarker(note); ok {
		return statusNeedsOwner, cmp.Or(after, "owner action required")
	}
	r.mu.Lock()
	exhausted := r.budgetExhausted
	r.mu.Unlock()
	if exhausted {
		return statusMaxSteps, cmp.Or(note, "maximum UI steps reached")
	}
	return statusCompleted, cmp.Or(note, "completed")
}

func cutNeedsOwnerMarker(note string) (string, bool) {
	idx := strings.Index(strings.ToUpper(note), needsOwnerMarker)
	if idx < 0 {
		return "", false
	}
	cleaned := strings.TrimSpace(note[:idx] + " " + note[idx+len(needsOwnerMarker):])
	cleaned = strings.TrimLeft(cleaned, ":- ")
	return strings.TrimSpace(cleaned), true
}

func (r *taskRunner) finalize(ctx context.Context, status, summary string) tools.Result {
	var finalBlobs []tools.Blob
	if status == statusCompleted && r.captureScreenshot {
		finalBlobs = r.captureCleanScreenshot(ctx)
	}
	r.autoCloseOpenedTabs(ctx, r.collectTabsToClose(status))
	winIDs := r.collectWindowsToClose(status)
	endSess := status != statusInterrupted
	if r.endSessions != nil && (endSess || len(winIDs) > 0) {
		r.endSessions(ctx, winIDs, endSess)
	}
	res := r.formatResult(status, summary)
	res.Blobs = finalBlobs
	return res
}

func (r *taskRunner) captureCleanScreenshot(ctx context.Context) []tools.Blob {
	toolName, idKey, targetID := r.screenshotTarget()
	snapTool, ok := r.byName[toolName]
	if !ok {
		return nil
	}
	extra := map[string]any{"vision": true, "marks": false}
	if targetID != "" {
		extra[idKey] = targetID
	}
	snapArg, ok := r.marshalPinnedArgs(extra)
	if !ok {
		return nil
	}
	var obs uiObservation
	res, err := snapTool.Call(withObservation(ctx, &obs), snapArg)
	if err != nil || res.IsError || len(res.Blobs) == 0 {
		return nil
	}
	r.mu.Lock()
	if obs.hasSnapshot {
		r.recordSnapshot(obs.snapshot)
	}
	r.mu.Unlock()
	return res.Blobs
}

func (r *taskRunner) screenshotTarget() (toolName, idKey, targetID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.domain == domainScreen || (r.domain == domainAll && r.lastDomain == domainScreen) {
		return "screen_snapshot", "window_id", r.activeWindowID
	}
	return "browser_snapshot", "tab_id", r.activeTabID
}

func buildSessionEnder(cfg Config, route targetRoute, domain string) func(context.Context, []string, bool) {
	return func(ctx context.Context, closeWindowIDs []string, endSession bool) {
		endCtx := context.WithoutCancel(ctx)
		if usesScreenDomain(domain) && (endSession || len(closeWindowIDs) > 0) {
			endScreenSession(endCtx, cfg, route, closeWindowIDs, endSession)
		}
		if usesBrowserDomain(domain) && endSession {
			endBrowserSession(endCtx, cfg, route)
		}
	}
}

func routeLabel(route targetRoute) string {
	if route.isNest {
		return "nest"
	}
	return route.node.String()
}

func endScreenSession(ctx context.Context, cfg Config, route targetRoute, closeWindowIDs []string, endSession bool) {
	req := ui.WindowsRequest{
		RequestID:      "ui_task_end:" + rand.Text(),
		CloseWindowIDs: closeWindowIDs,
		EndSession:     endSession,
	}
	var err error
	switch {
	case route.isNest && cfg.NestScreen != nil:
		_, err = cfg.NestScreen.ScreenWindows(ctx, req)
	case !route.isNest && cfg.NodesScreen != nil:
		_, err = cfg.NodesScreen.ScreenWindows(ctx, route.node, req)
	}
	if err != nil && cfg.Log != nil {
		cfg.Log.WarnContext(ctx, "ui_task: end screen session failed",
			slog.String("target", routeLabel(route)),
			slog.String("request_id", req.RequestID),
			slog.Any("error", err))
	}
}

func endBrowserSession(ctx context.Context, cfg Config, route targetRoute) {
	req := ui.TabsRequest{RequestID: "ui_task_end:" + rand.Text(), Op: ui.TabsList, EndSession: true}
	var err error
	switch {
	case route.isNest && cfg.NestBrowser != nil:
		_, err = cfg.NestBrowser.BrowserTabs(ctx, req)
	case !route.isNest && cfg.NodesBrowser != nil:
		_, err = cfg.NodesBrowser.BrowserTabs(ctx, route.node, req)
	}
	if err != nil && cfg.Log != nil {
		cfg.Log.WarnContext(ctx, "ui_task: end browser session failed",
			slog.String("target", routeLabel(route)),
			slog.String("request_id", req.RequestID),
			slog.Any("error", err))
	}
}

func (r *taskRunner) collectTabsToClose(status string) []ui.Tab {
	if status != statusCompleted || r.keepOpenedTabs || !usesBrowserDomain(r.domain) {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.openedTabs)
}

func (r *taskRunner) collectWindowsToClose(status string) []string {
	if status != statusCompleted || r.keepOpenedApps || !usesScreenDomain(r.domain) {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.openedWindowIDs)
}

func (r *taskRunner) autoCloseOpenedTabs(ctx context.Context, tabsToClose []ui.Tab) {
	if len(tabsToClose) == 0 {
		return
	}
	tl, ok := r.byName["browser_tabs"]
	if !ok {
		return
	}
	for _, tb := range tabsToClose {
		if tb.ID == "" {
			continue
		}
		closeArgs, err := json.Marshal(map[string]string{
			"target": r.pinnedTarget,
			"op":     string(ui.TabsClose),
			"tab_id": tb.ID,
		})
		if err != nil {
			continue
		}
		var obs uiObservation
		res, callErr := tl.Call(withObservation(ctx, &obs), closeArgs)
		if callErr == nil && !res.IsError {
			r.mu.Lock()
			r.trackTabs(obs)
			r.mu.Unlock()
		}
	}
}

func (r *taskRunner) fitRequest(frame preSeededFrame) engine.Request {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, capBytes := range []int{0, minTrimmedTextBytes} {
		req := r.composeRequestLocked(frame, true, capBytes)
		if r.cheapFits == nil || r.cheapFits(req) {
			return req
		}
	}
	return r.composeRequestLocked(preSeededFrame{}, false, minTrimmedTextBytes)
}

func (r *taskRunner) composeRequestLocked(frame preSeededFrame, includeState bool, textCap int) engine.Request {
	var b strings.Builder
	fmt.Fprintf(&b, "Goal: %s\nDomain: %s | Target: %s | Steps used: %d/%d | Vision allowed: %t | Keep opened tabs: %t",
		r.goal, r.domain, r.pinnedTarget, r.stepsUsed, r.maxSteps, r.visionAllowed, r.keepOpenedTabs)
	if includeState {
		writePreSeededSection(&b, frame, textCap)
		if len(r.openedTabs) > 0 {
			b.WriteString("\n\nTabs opened by this task (still open): ")
			b.WriteString(formatOpenedTabs(r.openedTabs))
		}
		if len(r.history) > 0 {
			b.WriteString("\n\nExecuted steps:\n")
			b.WriteString(strings.Join(r.history, "\n"))
		}
		if len(r.history) > 0 && r.lastSnapText != "" {
			text := r.lastSnapText
			if textCap > 0 {
				text = truncateUTF8(text, textCap)
			}
			b.WriteString("\n\nLatest UI snapshot:\n")
			b.WriteString(text)
		}
	}
	return engine.Request{
		System:   uiTaskSystemPrompt,
		Messages: []dialog.Message{dialog.TextMessage(dialog.User, b.String())},
		Tools:    r,
	}
}

func writePreSeededSection(b *strings.Builder, frame preSeededFrame, textCap int) {
	type section struct {
		label string
		body  string
	}
	var sections []section
	for _, s := range []section{
		{"screen_windows", frame.windows},
		{"screen_snapshot", frame.screenSnapshot},
		{"browser_tabs", frame.tabs},
		{"browser_snapshot", frame.browserSnapshot},
	} {
		if strings.TrimSpace(s.body) != "" {
			body := s.body
			if textCap > 0 {
				body = truncateUTF8(body, textCap)
			}
			sections = append(sections, section{label: s.label, body: body})
		}
	}
	if len(sections) == 0 {
		return
	}
	b.WriteString("\n\nInitial UI state (pre-seeded):")
	for _, s := range sections {
		fmt.Fprintf(b, "\n[%s]\n%s", s.label, s.body)
	}
}

func formatOpenedTabs(tabs []ui.Tab) string {
	items := make([]string, 0, len(tabs))
	for _, t := range tabs {
		items = append(items, fmt.Sprintf("id=%s url=%s", t.ID, truncateUTF8(t.URL, maxHistoryFieldBytes)))
	}
	return strings.Join(items, ", ")
}

func (r *taskRunner) formatResult(status, summary string) tools.Result {
	r.mu.Lock()
	defer r.mu.Unlock()

	var b strings.Builder
	fmt.Fprintf(&b, "status=%s domain=%s target=%s steps_used=%d/%d vision=%t",
		status, r.domain, r.pinnedTarget, r.stepsUsed, r.maxSteps, r.usedVision)
	if r.lastURL != "" {
		fmt.Fprintf(&b, "\nurl: %s", truncateUTF8(r.lastURL, maxHistoryFieldBytes))
	}
	if r.lastTitle != "" {
		fmt.Fprintf(&b, "\ntitle: %s", truncateUTF8(r.lastTitle, maxHistoryFieldBytes))
	}
	if r.lastSnapshotID != "" {
		fmt.Fprintf(&b, "\nsnapshot_id: %s", truncateUTF8(r.lastSnapshotID, maxHistoryFieldBytes))
	}
	cleanSummary := strings.Join(strings.Fields(strings.TrimSpace(summary)), " ")
	if cleanSummary == "" {
		cleanSummary = status
	}
	fmt.Fprintf(&b, "\nsummary: %s", truncateUTF8(cleanSummary, maxSummaryBytes))
	if status != statusCompleted && len(r.history) > 0 {
		tail := r.history
		if len(tail) > maxLastSteps {
			tail = tail[len(tail)-maxLastSteps:]
		}
		b.WriteString("\nlast_steps:\n")
		b.WriteString(strings.Join(tail, "\n"))
	}
	return tools.Result{Content: b.String()}
}

func summarizeStepResult(res tools.Result, obs uiObservation) string {
	if !res.IsError && obs.hasOpenedTab {
		line := fmt.Sprintf("opened id=%s active=%t title=%q url=%s",
			obs.openedTab.ID, obs.openedTab.Active, obs.openedTab.Title, obs.openedTab.URL)
		return sanitizeStepText(line, maxHistoryFieldBytes)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(res.Content), "\n")
	if res.IsError {
		return "error: " + sanitizeStepText(first, maxHistoryFieldBytes)
	}
	return sanitizeStepText(cmp.Or(first, "ok"), maxHistoryFieldBytes)
}

func safeStepSummary(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return sanitizeStepText(trimmed, maxStepSummaryBytes)
	}
	return truncateUTF8(formatActionFields(obj, 0), maxStepSummaryBytes)
}

func formatActionFields(obj map[string]any, depth int) string {
	var parts []string
	parts = appendActionTargets(parts, obj)
	parts = appendActionInput(parts, obj, depth)
	return strings.Join(parts, " ")
}

func appendActionTargets(parts []string, obj map[string]any) []string {
	parts = appendStringField(parts, obj, "op", maxTextSummaryBytes, false)
	parts = appendStringField(parts, obj, "target", maxTextSummaryBytes, false)
	parts = appendStringField(parts, obj, "tab_id", maxTextSummaryBytes, false)
	parts = appendStringField(parts, obj, "window_id", maxTextSummaryBytes, false)
	if s, ok := cleanStringArg(obj, "kind", maxTextSummaryBytes); ok {
		parts = append(parts, s)
	}
	if s, ok := cleanStringArg(obj, "ref", maxTextSummaryBytes); ok {
		parts = append(parts, s)
	}
	if s, ok := cleanStringArg(obj, "to_ref", maxTextSummaryBytes); ok {
		parts = append(parts, "to="+s)
	}
	return appendStringField(parts, obj, "selector", maxTextSummaryBytes, false)
}

func appendActionInput(parts []string, obj map[string]any, depth int) []string {
	parts = appendCoordPair(parts, obj, "", "x", "y")
	parts = appendCoordPair(parts, obj, "to=", "to_x", "to_y")
	parts = appendStringField(parts, obj, "key", maxTextSummaryBytes, false)
	parts = appendListField(parts, obj, "keys")
	parts = appendListField(parts, obj, "modifiers")
	parts = appendStringField(parts, obj, "url", maxCommandSummaryBytes, false)
	parts = appendStringField(parts, obj, "command", maxCommandSummaryBytes, true)
	parts = appendStringField(parts, obj, "text", maxTextSummaryBytes, true)
	parts = appendBoolField(parts, obj, "background")
	parts = appendBoolField(parts, obj, "keep_open")
	parts = appendBoolField(parts, obj, "vision")
	if steps, ok := formatStepList(obj["steps"], depth+1); ok {
		parts = append(parts, steps)
	}
	return parts
}

func cleanStringArg(obj map[string]any, key string, maxBytes int) (string, bool) {
	s, ok := obj[key].(string)
	if !ok {
		return "", false
	}
	clean := sanitizeStepText(s, maxBytes)
	return clean, clean != ""
}

func appendStringField(parts []string, obj map[string]any, key string, maxBytes int, quoted bool) []string {
	s, ok := cleanStringArg(obj, key, maxBytes)
	if !ok {
		return parts
	}
	if quoted {
		return append(parts, fmt.Sprintf("%s=%q", key, s))
	}
	return append(parts, key+"="+s)
}

func appendBoolField(parts []string, obj map[string]any, key string) []string {
	b, ok := obj[key].(bool)
	if !ok {
		return parts
	}
	return append(parts, fmt.Sprintf("%s=%t", key, b))
}

func appendCoordPair(parts []string, obj map[string]any, prefix, xKey, yKey string) []string {
	x, xOK := scalarText(obj[xKey])
	y, yOK := scalarText(obj[yKey])
	if !xOK || !yOK {
		return parts
	}
	return append(parts, fmt.Sprintf("%s(%s,%s)", prefix, x, y))
}

func scalarText(v any) (string, bool) {
	switch n := v.(type) {
	case json.Number:
		return n.String(), true
	case string:
		return sanitizeStepText(n, maxTextSummaryBytes), n != ""
	default:
		return "", false
	}
}

func appendListField(parts []string, obj map[string]any, key string) []string {
	raw, ok := obj[key]
	if !ok {
		return parts
	}
	if s, isStr := raw.(string); isStr {
		if clean := sanitizeStepText(s, maxTextSummaryBytes); clean != "" {
			return append(parts, key+"="+clean)
		}
		return parts
	}
	items, isSlice := raw.([]any)
	if !isSlice || len(items) == 0 {
		return parts
	}
	vals := make([]string, 0, len(items))
	for _, it := range items {
		if s, isStr := it.(string); isStr {
			if clean := sanitizeStepText(s, maxTextSummaryBytes); clean != "" {
				vals = append(vals, clean)
			}
		}
	}
	if len(vals) == 0 {
		return parts
	}
	return append(parts, key+"=["+strings.Join(vals, ",")+"]")
}

func formatStepList(raw any, depth int) (string, bool) {
	if depth > maxSummaryDepth {
		return "", false
	}
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return "", false
	}
	formatted := make([]string, 0, len(items))
	for _, it := range items {
		stepMap, isMap := it.(map[string]any)
		if !isMap {
			continue
		}
		if summary := formatActionFields(stepMap, depth); summary != "" {
			formatted = append(formatted, summary)
		}
	}
	if len(formatted) == 0 {
		return "", false
	}
	return "[" + strings.Join(formatted, ", ") + "]", true
}

func sanitizeStepText(s string, maxBytes int) string {
	return truncateUTF8(strings.Join(strings.Fields(redactMediaText(s)), " "), maxBytes)
}

func redactMediaText(s string) string {
	var b strings.Builder
	pos := 0
	for pos < len(s) {
		rel, minEnd := findMediaMarker(s[pos:])
		if rel < 0 {
			if pos == 0 {
				return s
			}
			b.WriteString(s[pos:])
			return b.String()
		}
		start := pos + rel
		end := findMediaEnd(s, pos+minEnd)
		b.WriteString(s[pos:start])
		b.WriteString("[redacted]")
		pos = end
	}
	return b.String()
}

func findMediaMarker(s string) (start, minEnd int) {
	imgIdx := indexASCIIFold(s, "data:image/")
	b64Idx := indexASCIIFold(s, ";base64,")
	b64End := b64Idx + len(";base64,")
	if b64Idx >= 0 {
		if dataIdx := lastIndexASCIIFold(s[:b64Idx], "data:"); dataIdx >= 0 &&
			!strings.ContainsAny(s[dataIdx:b64Idx], " \t\n\r\"'") {
			b64Idx = dataIdx
		}
	}
	switch {
	case imgIdx >= 0 && (b64Idx < 0 || imgIdx <= b64Idx):
		return imgIdx, imgIdx + len("data:image/")
	case b64Idx >= 0:
		return b64Idx, b64End
	default:
		return -1, 0
	}
}

func indexASCIIFold(s, lowerNeedle string) int {
	if len(lowerNeedle) == 0 || len(lowerNeedle) > len(s) {
		return -1
	}
	for i := 0; i <= len(s)-len(lowerNeedle); i++ {
		if matchASCIIFold(s[i:i+len(lowerNeedle)], lowerNeedle) {
			return i
		}
	}
	return -1
}

func lastIndexASCIIFold(s, lowerNeedle string) int {
	if len(lowerNeedle) == 0 || len(lowerNeedle) > len(s) {
		return -1
	}
	for i := len(s) - len(lowerNeedle); i >= 0; i-- {
		if matchASCIIFold(s[i:i+len(lowerNeedle)], lowerNeedle) {
			return i
		}
	}
	return -1
}

func matchASCIIFold(sub, lowerNeedle string) bool {
	for i := range len(lowerNeedle) {
		c := sub[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lowerNeedle[i] {
			return false
		}
	}
	return true
}

func findMediaEnd(s string, start int) int {
	for i := start; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\n', '\r', '"', '\'', ')', ']', '}':
			return i
		}
	}
	return len(s)
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := s[:maxBytes]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut + "..."
}
