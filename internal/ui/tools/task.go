package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

const (
	defaultUITaskMaxSteps = 12
	maxUITaskSteps        = 25
	chunkToolBudget       = 3
	slidingSnapshotWindow = 2
	maxSummaryBytes       = 700
	maxHistoryFieldBytes  = 140
	minTrimmedTextBytes   = 256

	domainBrowser = "browser"
	domainScreen  = "screen"

	statusCompleted   = "completed"
	statusInterrupted = "interrupted"
	statusNeedsOwner  = "needs_owner"
	statusMaxSteps    = "max_steps_reached"

	dirDone        = "DONE"
	dirNeedsOwner  = "NEEDS_OWNER"
	dirInterrupted = "INTERRUPTED"
	dirNext        = "NEXT"
)

const uiTaskSystemPrompt = `You are Duq's fast UI-Executor operating a single UI domain on one target host.
Inspect @e1..@eN accessibility snapshots first, batch consecutive actions into one *_act call when refs are known, and verify outcomes from the updated snapshot.
Use vision=false when @e1..@eN labels suffice; use vision=true only when visual layout, unmarked controls, or icons require inspection.
Never solve or bypass CAPTCHAs, anti-bot challenges, 2FA codes, passwords not explicitly given in the goal, or payment/irreversible confirmations. When blocked by any of these, stop calling tools and reply:
NEEDS_OWNER: <what requires the owner>
If an action reports interrupted=true (human mouse takeover or Duck HUD stop), stop immediately and reply:
INTERRUPTED: <reason>
When a checkpoint message asks you to yield between chunks, reply:
NEXT: <next immediate UI action>
When the goal is accomplished, stop calling tools and reply:
DONE: <concise factual outcome>`

type uiTaskArgs struct {
	Goal     string `json:"goal" jsonschema:"Concrete browser or desktop UI objective to accomplish"`
	Domain   string `json:"domain" jsonschema:"UI domain to operate on: \"browser\" or \"screen\""`
	Target   string `json:"target,omitempty" jsonschema:"Target host: omit or \"nest\" for server, or a paired node slug or UUID"`
	MaxSteps int    `json:"max_steps,omitempty" jsonschema:"Maximum UI tool calls across the task (1..25, defaults to 12)"`
	Vision   *bool  `json:"vision,omitempty" jsonschema:"Allow Set-of-Marks JPEG screenshots when helpful (defaults to true)"`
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
	lastURL         string
	lastTitle       string
	lastSnapshotID  string
	lastNote        string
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
	schema, err := toolschema.For[uiTaskArgs]()
	if err != nil {
		return tools.Tool{}, err
	}
	return tools.Tool{
		Name:        "ui_task",
		Description: "Delegate a multi-step browser or desktop screen UI goal to the fast UI executor, keeping intermediate accessibility trees and screenshots out of the main conversation.",
		InputSchema: schema,
		Bounded:     true,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			runner, reason, err := newTaskRunner(ctx, cfg, schema, raw)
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

func newTaskRunner(ctx context.Context, cfg Config, schema, raw json.RawMessage) (*taskRunner, string, error) {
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
	return &taskRunner{
		cheapEngine:   cfg.CheapEngine,
		cheapFits:     cfg.CheapFits,
		goal:          goal,
		domain:        domain,
		pinnedTarget:  pinnedTarget,
		maxSteps:      maxSteps,
		offered:       slices.Clone(domainList),
		byName:        byName,
		visionAllowed: vision,
	}, "", nil
}

func validateTaskArgs(args uiTaskArgs) (goal, domain string, maxSteps int, vision bool, reason string) {
	goal = strings.TrimSpace(args.Goal)
	if goal == "" {
		return "", "", 0, false, "goal is required"
	}
	domain = strings.TrimSpace(args.Domain)
	if domain != domainBrowser && domain != domainScreen {
		return "", "", 0, false, fmt.Sprintf("invalid domain %q: must be %q or %q", args.Domain, domainBrowser, domainScreen)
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
	innerCfg := cfg
	pinned := "nest"
	if !route.isNest {
		pinned = route.node.String()
		innerCfg.ResolveNode = func(context.Context, string) (nodes.Name, error) { return route.node, nil }
	}
	if domain == domainBrowser {
		if (route.isNest && cfg.NestBrowser == nil) || (!route.isNest && cfg.NodesBrowser == nil) {
			return nil, "", missingPortMessage("browser", route.isNest), nil
		}
		list, err := BrowserTools(innerCfg)
		return list, pinned, "", err
	}
	if (route.isNest && cfg.NestScreen == nil) || (!route.isNest && cfg.NodesScreen == nil) {
		return nil, "", missingPortMessage("screen", route.isNest), nil
	}
	list, err := ScreenTools(innerCfg)
	return list, pinned, "", err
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
	defer r.mu.Unlock()

	tl, ok := r.byName[name]
	if !ok {
		return tools.UnknownTool(name), nil
	}
	if r.interrupted {
		note := cmp.Or(r.interruptReason, "human takeover")
		return tools.Result{Content: "[halted: human takeover detected (" + note + "); reply INTERRUPTED: " + note + "]"}, nil
	}
	if r.stepsUsed >= r.maxSteps {
		r.budgetExhausted = true
		return tools.Result{Content: "[max_steps reached: stop calling tools and summarize progress and remaining work]"}, nil
	}
	if r.chunkCalls >= chunkToolBudget {
		r.chunkYielded = true
		return tools.Result{Content: "[checkpoint reached: stop calling tools in this chunk and reply NEXT: <next action>, DONE: <summary>, or NEEDS_OWNER: <reason>]"}, nil
	}
	pinnedRaw, badReason := pinToolArgs(rawArgs, r.pinnedTarget, r.visionAllowed)
	r.stepsUsed++
	r.chunkCalls++
	if badReason != "" {
		res := tools.Result{Content: badReason, IsError: true}
		r.recordStep(name, rawArgs, res)
		return res, nil
	}
	res, err := tl.Call(ctx, pinnedRaw)
	if err != nil {
		return tools.Result{}, err
	}
	if !r.visionAllowed {
		res.Blobs = nil
	}
	if len(res.Blobs) > 0 {
		r.chunkUsedVision = true
	}
	r.recordStep(name, pinnedRaw, res)
	return res, nil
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

func (r *taskRunner) recordStep(name string, args json.RawMessage, res tools.Result) {
	firstLine, _, _ := strings.Cut(res.Content, "\n")
	if (name == "browser_act" || name == "screen_act") && strings.Contains(firstLine, "interrupted=true") {
		r.interrupted = true
		r.interruptReason = cmp.Or(extractQuotedAttr(firstLine, "interrupt_reason="), "human takeover")
	}
	if snapText, ok := extractSnapshotText(name, res); ok {
		r.updateSnapshotMeta(snapText)
		r.snapshots = append(r.snapshots, cachedSnapshot{
			step:  r.stepsUsed,
			tool:  name,
			text:  snapText,
			blobs: slices.Clone(res.Blobs),
		})
		if len(r.snapshots) > slidingSnapshotWindow {
			r.snapshots = slices.Clone(r.snapshots[len(r.snapshots)-slidingSnapshotWindow:])
		}
		for i := range len(r.snapshots) - 1 {
			r.snapshots[i].blobs = nil
		}
	}
	entry := fmt.Sprintf("step %d: %s(%s) -> %s",
		r.stepsUsed,
		name,
		truncateUTF8(string(args), maxHistoryFieldBytes),
		summarizeStepResult(res),
	)
	r.history = append(r.history, entry)
}

func extractSnapshotText(name string, res tools.Result) (string, bool) {
	switch name {
	case "browser_snapshot", "screen_snapshot":
		if res.IsError || strings.TrimSpace(res.Content) == "" {
			return "", false
		}
		return res.Content, true
	case "browser_act", "screen_act":
		_, snapPart, ok := strings.Cut(res.Content, "\nsnapshot:\n")
		if !ok || strings.TrimSpace(snapPart) == "" {
			return "", false
		}
		return snapPart, true
	default:
		return "", false
	}
}

func (r *taskRunner) updateSnapshotMeta(snapText string) {
	for line := range strings.SplitSeq(snapText, "\n") {
		switch {
		case strings.HasPrefix(line, "snapshot_id: "):
			r.lastSnapshotID = strings.TrimSpace(strings.TrimPrefix(line, "snapshot_id: "))
		case strings.HasPrefix(line, "title: "):
			r.lastTitle = strings.TrimSpace(strings.TrimPrefix(line, "title: "))
		case strings.HasPrefix(line, "url: "):
			r.lastURL = strings.TrimSpace(strings.TrimPrefix(line, "url: "))
		}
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
		reason := r.interruptReason
		r.mu.Unlock()
		return r.finish(statusInterrupted, reason), true, nil
	}
	canFallback := r.visionAllowed && (reqHasVision || r.chunkUsedVision) && isVisionRejection(err)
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
	dir, body := parseDirective(rawText)
	if res, ok := r.terminalReply(dir, body); ok {
		return res, true
	}

	r.mu.Lock()
	stepsUsed := r.stepsUsed
	chunkCalls := r.chunkCalls
	chunkYielded := r.chunkYielded
	budgetExhausted := r.budgetExhausted
	r.mu.Unlock()

	if budgetExhausted || (stepsUsed >= r.maxSteps && (chunkYielded || dir == dirNext)) {
		return r.finish(statusMaxSteps, cmp.Or(body, "maximum UI steps reached")), true
	}
	if !chunkYielded && dir != dirNext {
		return r.finish(statusCompleted, cmp.Or(body, "completed")), true
	}
	if !advanceChunkCounter(chunkCalls, emptyChunks) {
		return r.finish(statusCompleted, cmp.Or(body, "completed")), true
	}
	r.mu.Lock()
	r.lastNote = body
	r.mu.Unlock()
	return tools.Result{}, false
}

func (r *taskRunner) terminalReply(dir, body string) (tools.Result, bool) {
	r.mu.Lock()
	interrupted := r.interrupted
	interruptReason := r.interruptReason
	r.mu.Unlock()

	if interrupted {
		summary := interruptReason
		if dir == dirInterrupted && body != "" {
			summary = body
		}
		return r.finish(statusInterrupted, summary), true
	}
	switch dir {
	case dirNeedsOwner:
		return r.finish(statusNeedsOwner, cmp.Or(body, "owner action required")), true
	case dirInterrupted:
		return r.finish(statusInterrupted, cmp.Or(body, "interrupted")), true
	case dirDone:
		return r.finish(statusCompleted, cmp.Or(body, "completed")), true
	default:
		return tools.Result{}, false
	}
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
	parts := []dialog.Part{{Type: dialog.Text, Content: b.String()}}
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

func isVisionRejection(err error) bool {
	if isNonFallbackEngineError(err) {
		return false
	}
	msg := strings.ToLower(err.Error())
	if containsAny(msg, "answered 400", "answered 422", "status 400", "http 400", "image_url") {
		return true
	}
	if !containsAny(msg, "image", "vision", "multimodal") {
		return false
	}
	return strings.Contains(msg, "400") || strings.Contains(msg, "not support")
}

func isNonFallbackEngineError(err error) bool {
	for _, sentinel := range []error{
		context.Canceled,
		context.DeadlineExceeded,
		engine.ErrSignedOut,
		engine.ErrTimeout,
		engine.ErrUnreachable,
	} {
		if err == nil || errors.Is(err, sentinel) {
			return true
		}
	}
	return false
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func parseDirective(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if dir, body, ok := cutDirectivePrefix(trimmed); ok {
		return dir, body
	}
	lines := strings.Split(trimmed, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if dir, body, ok := cutDirectivePrefix(strings.TrimSpace(lines[i])); ok {
			return dir, body
		}
	}
	return "", trimmed
}

func cutDirectivePrefix(s string) (string, string, bool) {
	for _, dir := range []string{dirNeedsOwner, dirInterrupted, dirDone, dirNext} {
		prefix := dir + ":"
		if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
			return dir, strings.TrimSpace(s[len(prefix):]), true
		}
	}
	return "", "", false
}

func extractQuotedAttr(line, key string) string {
	_, rest, ok := strings.Cut(line, key)
	if !ok || !strings.HasPrefix(rest, `"`) {
		return ""
	}
	end := 1
	for end < len(rest) {
		if rest[end] == '\\' && end+1 < len(rest) {
			end += 2
			continue
		}
		if rest[end] == '"' {
			val, err := strconv.Unquote(rest[:end+1])
			if err == nil {
				return val
			}
			return ""
		}
		end++
	}
	return ""
}

func summarizeStepResult(res tools.Result) string {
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
