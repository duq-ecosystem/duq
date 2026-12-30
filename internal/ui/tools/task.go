package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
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
	defaultChunkToolBudget = 12
	slidingSnapshotWindow  = 2
	maxSummaryBytes        = 4096
	maxHistoryFieldBytes   = 140
	minTrimmedTextBytes    = 256

	domainBrowser = "browser"
	domainScreen  = "screen"
	domainAll     = "all"

	statusCompleted   = "completed"
	statusInterrupted = "interrupted"
	statusNeedsOwner  = "needs_owner"
	statusMaxSteps    = "max_steps_reached"

	finishToolName = "ui_finish"
)

const uiTaskSystemPrompt = `You are Duq's fast UI-Executor operating browser and/or desktop UI tools on one target host.
Inspect @e1..@eN accessibility snapshots first, batch consecutive actions into one *_act call when refs are known, and verify outcomes from the updated snapshot.
Use vision=false when @e1..@eN labels suffice; use vision=true only when visual layout, unmarked controls, or icons require inspection.
Never solve or bypass CAPTCHAs, anti-bot challenges, 2FA codes, passwords not explicitly given in the goal, or payment/irreversible confirmations. When blocked by any of these, call ui_finish with status="needs_owner" and explain what requires the owner.
If an action is interrupted by human mouse takeover or Duck HUD stop, stop immediately and call ui_finish with status="interrupted".
When a checkpoint notice tells you the current chunk budget is reached, stop calling UI tools so the next chunk can continue with a compacted snapshot window.
Before calling ui_finish with status="completed", review any browser tabs opened during this task and close temporary lookup or extraction tabs via browser_tabs(op="close"); never close pre-existing tabs, and pass keep_opened_tabs=true to ui_finish only when the goal asks to open or leave a page for the owner to view or work in.
When the goal is accomplished, call ui_finish with status="completed" and a concise factual summary.`

type uiTaskArgs struct {
	Goal     string `json:"goal" jsonschema:"Concrete browser, desktop, or cross-app UI objective to accomplish"`
	Domain   string `json:"domain" jsonschema:"UI domain to operate on: \"browser\", \"screen\", or \"all\""`
	Target   string `json:"target,omitempty" jsonschema:"Target host: omit or \"nest\" for server, or a paired node slug or UUID"`
	MaxSteps int    `json:"max_steps,omitempty" jsonschema:"Maximum UI tool calls across the task (1..25, defaults to 12)"`
	Vision   *bool  `json:"vision,omitempty" jsonschema:"Allow Set-of-Marks JPEG screenshots when helpful (defaults to true)"`
}

type uiFinishArgs struct {
	Status         string `json:"status" jsonschema:"Terminal task outcome: \"completed\", \"needs_owner\", or \"interrupted\""`
	Summary        string `json:"summary" jsonschema:"Concise factual outcome, interruption reason, or what requires the owner"`
	KeepOpenedTabs bool   `json:"keep_opened_tabs,omitempty" jsonschema:"Set true only when the goal asks to open or leave a browser tab open for the owner; when false (default), tabs opened during this task are closed automatically on completed"`
}

type cachedSnapshot struct {
	step  int
	tool  string
	text  string
	blobs []tools.Blob
}

type taskRunner struct {
	cheapEngine  engine.Engine
	cheapFits    func(engine.Request) bool
	goal         string
	domain       string
	pinnedTarget string
	maxSteps     int
	chunkBudget  int
	finishSchema json.RawMessage
	offered      []tools.Tool
	byName       map[string]tools.Tool

	mu              sync.Mutex
	visionAllowed   bool
	stepsUsed       int
	chunkCalls      int
	chunkYielded    bool
	budgetExhausted bool
	chunkUsedVision bool
	interrupted     bool
	interruptReason string
	finishStatus    string
	finishSummary   string
	lastURL         string
	lastTitle       string
	lastSnapshotID  string
	lastNote        string
	openedTabs      []ui.Tab
	history         []string
	snapshots       []cachedSnapshot
}

// UITaskTool returns the delegated multi-step ui_task executor (Consequences: false) over CheapEngine.
func UITaskTool(cfg Config) (tools.Tool, error) {
	if cfg.CheapEngine == nil {
		return tools.Tool{}, errors.New("ui tools: cheap engine is nil")
	}
	if cfg.NestBrowser == nil && cfg.NodesBrowser == nil && cfg.NestScreen == nil && cfg.NodesScreen == nil {
		return tools.Tool{}, errors.New("ui tools: no browser or screen ports configured")
	}
	schema, e1 := toolschema.For[uiTaskArgs]()
	finishSchema, e2 := toolschema.For[uiFinishArgs]()
	if err := errors.Join(e1, e2); err != nil {
		return tools.Tool{}, err
	}
	return tools.Tool{
		Name:        "ui_task",
		Description: "Delegate a multi-step browser or desktop screen UI goal to the fast UI executor, keeping intermediate accessibility trees and screenshots out of the main conversation.",
		InputSchema: schema,
		Bounded:     true,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			runner, reason, err := newTaskRunner(ctx, cfg, schema, finishSchema, raw)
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

func newTaskRunner(ctx context.Context, cfg Config, schema, finishSchema, raw json.RawMessage) (*taskRunner, string, error) {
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
	domainList, pinnedTarget, portReason, err := buildDomainTools(cfg, domain, route)
	if err != nil || portReason != "" {
		return nil, portReason, err
	}
	byName := make(map[string]tools.Tool, len(domainList))
	for _, tl := range domainList {
		byName[tl.Name] = tl
	}
	offered := make([]tools.Tool, 0, len(domainList)+1)
	offered = append(offered, domainList...)
	offered = append(offered, uiFinishToolDef(finishSchema))
	chunkBudget := cfg.ChunkToolBudget
	if chunkBudget <= 0 {
		chunkBudget = defaultChunkToolBudget
	}
	return &taskRunner{
		cheapEngine:   cfg.CheapEngine,
		cheapFits:     cfg.CheapFits,
		goal:          goal,
		domain:        domain,
		pinnedTarget:  pinnedTarget,
		maxSteps:      maxSteps,
		chunkBudget:   chunkBudget,
		finishSchema:  finishSchema,
		offered:       offered,
		byName:        byName,
		visionAllowed: vision,
	}, "", nil
}

func uiFinishToolDef(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        finishToolName,
		Description: "Conclude the delegated UI task with a typed status (completed, needs_owner, or interrupted) and concise summary.",
		InputSchema: schema,
		Bounded:     true,
	}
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

func buildDomainTools(cfg Config, domain string, route targetRoute) ([]tools.Tool, string, string, error) {
	if portReason := checkDomainPorts(cfg, domain, route.isNest); portReason != "" {
		return nil, "", portReason, nil
	}
	innerCfg := cfg
	pinned := "nest"
	if !route.isNest {
		pinned = route.node.String()
		innerCfg.ResolveNode = func(context.Context, string) (nodes.Name, error) { return route.node, nil }
	}
	var list []tools.Tool
	if domain == domainBrowser || domain == domainAll {
		bList, err := BrowserTools(innerCfg)
		if err != nil {
			return nil, "", "", err
		}
		list = append(list, bList...)
	}
	if domain == domainScreen || domain == domainAll {
		sList, err := ScreenTools(innerCfg)
		if err != nil {
			return nil, "", "", err
		}
		list = append(list, sList...)
	}
	return list, pinned, "", nil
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

func usesBrowserDomain(domain string) bool {
	return domain == domainBrowser || domain == domainAll
}

func usesScreenDomain(domain string) bool {
	return domain == domainScreen || domain == domainAll
}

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
	if name == finishToolName {
		return r.callFinish(ctx, rawArgs)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	tl, ok := r.byName[name]
	if !ok {
		return tools.UnknownTool(name), nil
	}
	if notice, ok := r.checkDomainBudget(isBrowserTabCloseCall(name, rawArgs)); !ok {
		return notice, nil
	}
	pinnedRaw, badReason := pinToolArgs(rawArgs, r.pinnedTarget, r.visionAllowed)
	r.stepsUsed++
	r.chunkCalls++
	if badReason != "" {
		res := tools.Result{Content: badReason, IsError: true}
		r.recordStep(name, rawArgs, res, uiObservation{})
		return res, nil
	}
	var obs uiObservation
	res, err := tl.Call(withObservation(ctx, &obs), pinnedRaw)
	if err != nil {
		return tools.Result{}, err
	}
	if !r.visionAllowed {
		res.Blobs = nil
	}
	if len(res.Blobs) > 0 {
		r.chunkUsedVision = true
	}
	r.recordStep(name, pinnedRaw, res, obs)
	return res, nil
}

func isBrowserTabCloseCall(name string, rawArgs json.RawMessage) bool {
	if name != "browser_tabs" {
		return false
	}
	var probe struct {
		Op string `json:"op"`
	}
	if err := json.Unmarshal(tools.Arguments(string(rawArgs)), &probe); err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(probe.Op), string(ui.TabsClose))
}

func (r *taskRunner) callFinish(ctx context.Context, rawArgs json.RawMessage) (tools.Result, error) {
	args, reason, err := decodeArgs[uiFinishArgs](r.finishSchema, rawArgs)
	if err != nil {
		return tools.Result{}, err
	}
	if reason != "" {
		return failResult(reason)
	}
	status, summary, bad := validateFinishArgs(args)
	if bad != "" {
		return failResult(bad)
	}
	if tabsToClose := r.collectTabsToClose(status, args.KeepOpenedTabs); len(tabsToClose) > 0 {
		r.autoCloseOpenedTabs(ctx, tabsToClose)
	}
	r.mu.Lock()
	r.finishStatus = status
	r.finishSummary = summary
	r.mu.Unlock()
	return tools.Result{Content: "recorded status=" + status + "; stop calling tools"}, nil
}

func validateFinishArgs(args uiFinishArgs) (status, summary, reason string) {
	status = strings.TrimSpace(args.Status)
	if status != statusCompleted && status != statusNeedsOwner && status != statusInterrupted {
		return "", "", fmt.Sprintf("invalid status %q: must be %q, %q, or %q", args.Status, statusCompleted, statusNeedsOwner, statusInterrupted)
	}
	summary = strings.TrimSpace(args.Summary)
	if summary == "" {
		return "", "", "summary is required"
	}
	return status, summary, ""
}

func (r *taskRunner) collectTabsToClose(status string, keepOpened bool) []ui.Tab {
	if status != statusCompleted || keepOpened || !usesBrowserDomain(r.domain) {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.openedTabs)
}

func (r *taskRunner) autoCloseOpenedTabs(ctx context.Context, tabsToClose []ui.Tab) {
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

func (r *taskRunner) checkDomainBudget(allowPastChunkCheckpoint bool) (tools.Result, bool) {
	if r.finishStatus != "" {
		return tools.Result{Content: "[task finished: stop calling tools]"}, false
	}
	if r.interrupted {
		note := cmp.Or(r.interruptReason, "human takeover")
		return tools.Result{Content: "[halted: human takeover detected (" + note + "); call ui_finish with status=\"interrupted\"]"}, false
	}
	if r.stepsUsed >= r.maxSteps {
		r.budgetExhausted = true
		return tools.Result{Content: "[max_steps reached: stop calling UI tools and summarize progress]"}, false
	}
	if r.chunkCalls >= r.chunkBudget && !allowPastChunkCheckpoint {
		r.chunkYielded = true
		return tools.Result{Content: "[checkpoint reached: stop calling UI tools in this chunk so the next chunk can continue]"}, false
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

func (r *taskRunner) recordStep(name string, args json.RawMessage, res tools.Result, obs uiObservation) {
	if obs.interrupted {
		r.interrupted = true
		r.interruptReason = cmp.Or(strings.TrimSpace(obs.interruptReason), "human takeover")
	}
	r.trackTabs(obs)
	if obs.hasSnapshot {
		r.recordSnapshot(name, obs.snapshot, res.Blobs)
	}
	entry := fmt.Sprintf("step %d: %s(%s) -> %s",
		r.stepsUsed,
		name,
		truncateUTF8(string(args), maxHistoryFieldBytes),
		summarizeStepResult(res, obs),
	)
	r.history = append(r.history, entry)
}

func (r *taskRunner) trackTabs(obs uiObservation) {
	if obs.hasOpenedTab && obs.openedTab.ID != "" {
		if idx := slices.IndexFunc(r.openedTabs, func(t ui.Tab) bool { return t.ID == obs.openedTab.ID }); idx >= 0 {
			r.openedTabs[idx] = obs.openedTab
		} else {
			r.openedTabs = append(r.openedTabs, obs.openedTab)
		}
	}
	if obs.closedTabID != "" {
		r.openedTabs = slices.DeleteFunc(r.openedTabs, func(t ui.Tab) bool { return t.ID == obs.closedTabID })
	}
}

func (r *taskRunner) recordSnapshot(toolName string, snap ui.Snapshot, blobs []tools.Blob) {
	if snap.ID != "" {
		r.lastSnapshotID = snap.ID
	}
	if snap.Title != "" {
		r.lastTitle = snap.Title
	}
	if snap.URL != "" {
		r.lastURL = snap.URL
	}
	snapText := snap.Text()
	if snapText == "" {
		return
	}
	r.snapshots = append(r.snapshots, cachedSnapshot{
		step:  r.stepsUsed,
		tool:  toolName,
		text:  snapText,
		blobs: slices.Clone(blobs),
	})
	if len(r.snapshots) > slidingSnapshotWindow {
		r.snapshots = slices.Clone(r.snapshots[len(r.snapshots)-slidingSnapshotWindow:])
	}
	for i := range len(r.snapshots) - 1 {
		r.snapshots[i].blobs = nil
	}
}

func (r *taskRunner) run(ctx context.Context) (tools.Result, error) {
	maxChunks := r.maxSteps + 2
	emptyChunks := 0
	for range maxChunks {
		req, reqHasVision := r.beginChunk()
		reply, err := r.cheapEngine.Step(ctx, req)
		if err != nil {
			res, done, stepErr := r.handleStepError(ctx, err, reqHasVision)
			if stepErr != nil || done {
				return res, stepErr
			}
			continue
		}
		res, done := r.evaluateChunkReply(reply.Message.Text(), &emptyChunks)
		if done {
			return res, nil
		}
	}
	return r.finish(statusMaxSteps, cmp.Or(r.lastNote, "step budget reached")), nil
}

func (r *taskRunner) beginChunk() (engine.Request, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.chunkCalls = 0
	r.chunkYielded = false
	r.budgetExhausted = false
	r.chunkUsedVision = false
	return r.fitRequest()
}

func (r *taskRunner) handleStepError(ctx context.Context, err error, reqHasVision bool) (tools.Result, bool, error) {
	if ctx.Err() != nil {
		return tools.Result{}, true, ctx.Err()
	}
	r.mu.Lock()
	if r.interrupted {
		summary := cmp.Or(r.finishSummary, r.interruptReason)
		r.mu.Unlock()
		return r.finish(statusInterrupted, summary), true, nil
	}
	canFallback := r.visionAllowed && (reqHasVision || r.chunkUsedVision) && errors.Is(err, engine.ErrMediaUnsupported)
	if canFallback {
		r.visionAllowed = false
		for i := range r.snapshots {
			r.snapshots[i].blobs = nil
		}
		r.lastNote = "vision screenshots rejected by model provider; continuing in text-only @e1..@eN mode"
		r.mu.Unlock()
		return tools.Result{}, false, nil
	}
	r.mu.Unlock()
	res, failErr := failResult("ui_task failed: " + err.Error())
	return res, true, failErr
}

func (r *taskRunner) evaluateChunkReply(rawText string, emptyChunks *int) (tools.Result, bool) {
	note := strings.TrimSpace(rawText)
	if res, ok := r.terminalReply(note); ok {
		return res, true
	}

	r.mu.Lock()
	stepsUsed := r.stepsUsed
	chunkCalls := r.chunkCalls
	chunkYielded := r.chunkYielded
	budgetExhausted := r.budgetExhausted
	r.mu.Unlock()

	if budgetExhausted || (stepsUsed >= r.maxSteps && chunkYielded) {
		return r.finish(statusMaxSteps, cmp.Or(note, "maximum UI steps reached")), true
	}
	if !chunkYielded {
		return r.finish(statusCompleted, cmp.Or(note, "completed")), true
	}
	if !advanceChunkCounter(chunkCalls, emptyChunks) {
		return r.finish(statusCompleted, cmp.Or(note, "completed")), true
	}
	r.mu.Lock()
	r.lastNote = note
	r.mu.Unlock()
	return tools.Result{}, false
}

func (r *taskRunner) terminalReply(fallbackNote string) (tools.Result, bool) {
	r.mu.Lock()
	interrupted := r.interrupted
	interruptReason := r.interruptReason
	finishStatus := r.finishStatus
	finishSummary := r.finishSummary
	r.mu.Unlock()

	if interrupted {
		summary := interruptReason
		if finishStatus == statusInterrupted && finishSummary != "" {
			summary = finishSummary
		}
		return r.finish(statusInterrupted, cmp.Or(summary, fallbackNote, "human takeover")), true
	}
	if finishStatus != "" {
		return r.finish(finishStatus, cmp.Or(finishSummary, fallbackNote, finishStatus)), true
	}
	return tools.Result{}, false
}

func advanceChunkCounter(chunkCalls int, emptyChunks *int) bool {
	if chunkCalls > 0 {
		*emptyChunks = 0
		return true
	}
	*emptyChunks++
	return *emptyChunks <= 1
}

func (r *taskRunner) fitRequest() (engine.Request, bool) {
	req, hasVision := r.composeRequest(r.history, r.snapshots, r.visionAllowed, 0)
	if r.cheapFits == nil || r.cheapFits(req) {
		return req, hasVision
	}
	if hasVision {
		req, _ = r.composeRequest(r.history, r.snapshots, false, 0)
		if r.cheapFits(req) {
			return req, false
		}
	}
	if len(r.snapshots) > 1 {
		req, _ = r.composeRequest(r.history, r.snapshots[len(r.snapshots)-1:], false, 0)
		if r.cheapFits(req) {
			return req, false
		}
	}
	shortHist := r.history
	if len(shortHist) > 3 {
		shortHist = shortHist[len(shortHist)-3:]
	}
	latest := r.snapshots
	if len(latest) > 1 {
		latest = latest[len(latest)-1:]
	}
	req, _ = r.composeRequest(shortHist, latest, false, minTrimmedTextBytes)
	if r.cheapFits(req) {
		return req, false
	}
	req, _ = r.composeRequest(nil, nil, false, minTrimmedTextBytes)
	return req, false
}

func (r *taskRunner) composeRequest(history []string, snaps []cachedSnapshot, allowBlobs bool, textCap int) (engine.Request, bool) {
	var b strings.Builder
	fmt.Fprintf(&b, "Goal: %s\nDomain: %s | Target: %s | Steps used: %d/%d | Vision allowed: %t",
		r.goal, r.domain, r.pinnedTarget, r.stepsUsed, r.maxSteps, r.visionAllowed)
	if history != nil && len(r.openedTabs) > 0 {
		b.WriteString("\nTabs opened by this task (still open): ")
		b.WriteString(formatOpenedTabs(r.openedTabs))
	}
	if len(history) > 0 {
		b.WriteString("\n\nExecuted steps:\n")
		b.WriteString(strings.Join(history, "\n"))
	}
	if r.lastNote != "" {
		b.WriteString("\n\nCheckpoint note: ")
		b.WriteString(truncateUTF8(r.lastNote, maxHistoryFieldBytes))
	}
	if len(snaps) > 0 {
		b.WriteString("\n\nRecent UI snapshots:\n")
		for i, snap := range snaps {
			if i > 0 {
				b.WriteString("\n---\n")
			}
			text := snap.text
			if textCap > 0 {
				text = truncateUTF8(text, textCap)
			}
			fmt.Fprintf(&b, "[step %d %s]\n%s", snap.step, snap.tool, text)
		}
	}
	return r.buildRequest(b.String(), snaps, allowBlobs)
}

func (r *taskRunner) buildRequest(promptText string, snaps []cachedSnapshot, allowBlobs bool) (engine.Request, bool) {
	parts := []dialog.Part{{Type: dialog.Text, Content: promptText}}
	hasVision := false
	if allowBlobs && len(snaps) > 0 {
		for _, blob := range snaps[len(snaps)-1].blobs {
			parts = append(parts, dialog.Part{
				Type:     dialog.Blob,
				Name:     blob.Name,
				MimeType: blob.MimeType,
				Data:     blob.Data,
			})
			hasVision = true
		}
	}
	return engine.Request{
		System:   uiTaskSystemPrompt,
		Messages: []dialog.Message{{Role: dialog.User, Parts: parts}},
		Tools:    r,
	}, hasVision
}

func formatOpenedTabs(tabs []ui.Tab) string {
	items := make([]string, 0, len(tabs))
	for _, t := range tabs {
		items = append(items, fmt.Sprintf("id=%s url=%s", t.ID, truncateUTF8(t.URL, maxHistoryFieldBytes)))
	}
	return strings.Join(items, ", ")
}

func (r *taskRunner) finish(status, summary string) tools.Result {
	r.mu.Lock()
	defer r.mu.Unlock()

	var b strings.Builder
	fmt.Fprintf(&b, "status=%s domain=%s target=%s steps_used=%d/%d vision=%t",
		status, r.domain, r.pinnedTarget, r.stepsUsed, r.maxSteps, r.visionAllowed)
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
	return tools.Result{Content: b.String()}
}

func summarizeStepResult(res tools.Result, obs uiObservation) string {
	if !res.IsError && obs.hasOpenedTab {
		line := fmt.Sprintf("opened id=%s active=%t title=%q url=%s",
			obs.openedTab.ID, obs.openedTab.Active, obs.openedTab.Title, obs.openedTab.URL)
		return truncateUTF8(line, maxHistoryFieldBytes)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(res.Content), "\n")
	if res.IsError {
		return "error: " + truncateUTF8(first, maxHistoryFieldBytes)
	}
	return truncateUTF8(cmp.Or(first, "ok"), maxHistoryFieldBytes)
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
