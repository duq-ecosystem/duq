// Package brain drives live node voice conversations over VoiceService.Brain gRPC bidirectional streaming.
package brain

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cenkalti/backoff/v5"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Config configures the voice brain client.
type Config struct {
	Voice       voicev1.VoiceServiceClient
	Speech      speech.Speech
	CheapEngine engine.Engine
	Fits        func(engine.Request) bool
	// UITask optionally executes browser/desktop UI workflows directly from the voice plane in parallel with speech.
	UITask *tools.Tool
	// Journal optionally offers read-only turn lookback inline inside a voice step without background delegation.
	Journal            *tools.Tool
	Snapshot           func() *agent.Snapshot
	CommitTalk         func(ctx context.Context, origin, node, userText, playedText string, interrupted bool, usage dialog.Usage, toolParts ...dialog.Part) error
	CommitTalkDuration func(ctx context.Context, origin, node, userText, playedText string, interrupted bool, duration time.Duration, usage dialog.Usage, toolParts ...dialog.Part) error
	EnqueueTask        func(ctx context.Context, id, node, text string) error
	TagTask            func(ctx context.Context, task string) context.Context
	StartVoiceTurn     func(ctx context.Context, node, turnID, traceparent string) (context.Context, func(error))
	Traceparent        func(ctx context.Context) string
	RecordVoiceEvents  func(ctx context.Context, node, turnID string, events []*voicev1.TelemetryEvent)
	OnHangUp           func(node string)
	OnResume           func(node string)
	OnNodeError        func(ctx context.Context, node, errMsg string)
	OnConnect          func(ctx context.Context)
	Now                func() time.Time
	Log                *slog.Logger
}

const (
	carryTTL                 = 10 * time.Second
	talkerStepTimeout        = 25 * time.Second
	uiTaskStepTimeout        = 2 * time.Minute
	maxTalkerHistoryMessages = 160
	talkerHistoryTrimStep    = 20
)

type pendingTurn struct {
	seq         uint64
	node        string
	userText    string
	fullText    string
	usage       dialog.Usage
	toolParts   []dialog.Part
	startedAt   time.Time
	traceparent string
	committed   bool
	delegated   bool
	endCall     bool
}

type specMeta struct {
	startedAt   time.Time
	traceparent string
	reqSummary  string
}

type carryTurn struct {
	text string
	at   time.Time
}

type warmSession struct {
	id            string
	summary       string
	lastAssistant string
}

type directUITaskReq struct {
	goal           string
	domain         string
	target         string
	keepOpenedTabs bool
	keepOpenedApps bool
}

type specUIGate struct {
	ready     chan struct{}
	committed atomic.Bool
	once      sync.Once
}

func newSpecUIGate() *specUIGate {
	return &specUIGate{ready: make(chan struct{})}
}

func (g *specUIGate) resolve(commit bool) {
	g.once.Do(func() {
		g.committed.Store(commit)
		close(g.ready)
	})
}

func (g *specUIGate) wait(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-g.ready:
		return g.committed.Load() && ctx.Err() == nil
	}
}

type specOutcome struct {
	mu          sync.Mutex
	tasks       []string
	uiCount     int
	uiQueue     chan directUITaskReq
	uiQueueOnce sync.Once
	uiCancel    context.CancelFunc
	uiGate      *specUIGate
	endCall     atomic.Bool
}

func newSpecOutcome() *specOutcome {
	return &specOutcome{
		uiQueue: make(chan directUITaskReq, 8),
		uiGate:  newSpecUIGate(),
	}
}

func (o *specOutcome) closeQueue() {
	o.uiQueueOnce.Do(func() {
		close(o.uiQueue)
	})
}

func (o *specOutcome) abortIfUncommitted() {
	o.closeQueue()
	o.uiGate.resolve(false)
	if !o.uiGate.committed.Load() {
		o.mu.Lock()
		cancel := o.uiCancel
		o.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	}
}

// Brain maintains the VoiceService.Brain stream to duq-voice (P-7).
type Brain struct {
	cfg        Config
	bootID     string
	now        func() time.Time
	seq        atomic.Uint64
	pendingSeq atomic.Uint64

	mu             sync.Mutex
	nodeCancels    map[string]context.CancelFunc
	nodeUICancels  map[string]context.CancelFunc
	activeUICount  map[string]int
	nodeSessions   map[string]warmSession
	pending        map[string]pendingTurn
	carry          map[string]carryTurn
	suppressed     map[string]bool
	lastActiveNode string
}

// New returns a new voice Brain.
func New(cfg Config) *Brain {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Brain{
		cfg:           cfg,
		bootID:        rand.Text()[:12],
		now:           now,
		nodeCancels:   make(map[string]context.CancelFunc),
		nodeUICancels: make(map[string]context.CancelFunc),
		activeUICount: make(map[string]int),
		nodeSessions:  make(map[string]warmSession),
		pending:       make(map[string]pendingTurn),
		carry:         make(map[string]carryTurn),
		suppressed:    make(map[string]bool),
	}
}

// Run maintains the Voice.Brain bidirectional stream with exponential backoff reconnect until ctx ends.
func (b *Brain) Run(ctx context.Context) error {
	if b.cfg.Voice == nil {
		<-ctx.Done()
		return ctx.Err()
	}
	pauses := &backoff.ExponentialBackOff{
		InitialInterval:     100 * time.Millisecond,
		RandomizationFactor: 0.2,
		Multiplier:          2.0,
		MaxInterval:         5 * time.Second,
	}
	_, err := backoff.Retry(ctx, func() (struct{}, error) {
		receivedEvent, err := b.runStream(ctx)
		if ctx.Err() != nil {
			return struct{}{}, backoff.Permanent(ctx.Err())
		}
		if receivedEvent {
			pauses.Reset()
		}
		if err == nil {
			err = io.EOF
		}
		if b.cfg.Log != nil {
			b.cfg.Log.Warn("voice brain stream disconnected, reconnecting", "error", err)
		}
		return struct{}{}, err
	}, backoff.WithBackOff(pauses), backoff.WithMaxElapsedTime(0))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (b *Brain) runStream(ctx context.Context) (bool, error) {
	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()

	stream, err := b.cfg.Voice.Brain(streamCtx)
	if err != nil {
		return false, err
	}

	defer b.clearStreamState()
	var (
		sendMu        sync.Mutex
		wg            sync.WaitGroup
		receivedEvent bool
	)
	defer wg.Wait()

	if b.cfg.OnConnect != nil {
		wg.Go(func() { b.cfg.OnConnect(streamCtx) })
	}

	sendCmd := func(cmd *voicev1.BrainCommand) error {
		sendMu.Lock()
		defer sendMu.Unlock()
		return stream.Send(cmd)
	}

	for {
		ev, err := stream.Recv()
		if err != nil {
			cancelStream()
			if errors.Is(err, io.EOF) {
				return receivedEvent, nil
			}
			return receivedEvent, err
		}
		receivedEvent = true
		b.handleEvent(streamCtx, ev, sendCmd, &wg)
	}
}

func (b *Brain) clearStreamState() {
	b.mu.Lock()
	for _, cancel := range b.nodeUICancels {
		if cancel != nil {
			cancel()
		}
	}
	clear(b.pending)
	clear(b.nodeCancels)
	clear(b.nodeUICancels)
	clear(b.activeUICount)
	clear(b.nodeSessions)
	b.mu.Unlock()
}

func (b *Brain) tagTask(ctx context.Context, task string) context.Context {
	if b.cfg.TagTask == nil {
		return ctx
	}
	return b.cfg.TagTask(ctx, task)
}

func (b *Brain) startVoiceTurn(ctx context.Context, node, turnID, traceparent string) (context.Context, func(error)) {
	if b.cfg.StartVoiceTurn == nil {
		return ctx, func(error) {}
	}
	return b.cfg.StartVoiceTurn(ctx, node, turnID, traceparent)
}

func (b *Brain) traceparent(ctx context.Context) string {
	if b.cfg.Traceparent == nil {
		return ""
	}
	return b.cfg.Traceparent(ctx)
}

func (b *Brain) recordVoiceEvents(ctx context.Context, node, turnID string, events []*voicev1.TelemetryEvent) {
	if b.cfg.RecordVoiceEvents == nil || len(events) == 0 {
		return
	}
	b.cfg.RecordVoiceEvents(ctx, node, turnID, events)
}

func (b *Brain) attachTraceparent(ctx context.Context, cmd *voicev1.BrainCommand) {
	if b.cfg.Traceparent == nil || cmd == nil || cmd.Traceparent != "" {
		return
	}
	cmd.Traceparent = b.cfg.Traceparent(ctx)
}

func (b *Brain) hasCommitTalk() bool {
	return b.cfg.CommitTalkDuration != nil || b.cfg.CommitTalk != nil
}

func (b *Brain) beginEventTurn(streamCtx context.Context, ev *voicev1.BrainEvent) (turnCtx context.Context, node string, finish func(error)) {
	node = ev.GetNode()
	turnID := ev.GetTurnId()
	var pt pendingTurn
	if turnID != "" && ev.GetUserText() == "" {
		pt, _ = b.peekPending(turnID)
	}
	eventNode := cmpOr(node, pt.node)
	tp := cmpOr(ev.GetTraceparent(), pt.traceparent)
	if ev.GetUserText() == "" && !ev.GetPlaybackFinished() && !ev.GetHangUp() && tp == "" && len(ev.GetTelemetryEvents()) == 0 {
		return streamCtx, node, func(error) {}
	}
	turnCtx, finish = b.startVoiceTurn(streamCtx, eventNode, turnID, tp)
	b.recordVoiceEvents(turnCtx, eventNode, turnID, ev.GetTelemetryEvents())
	return turnCtx, node, finish
}

func (b *Brain) handleEvent(streamCtx context.Context, ev *voicev1.BrainEvent, sendCmd func(*voicev1.BrainCommand) error, wg *sync.WaitGroup) {
	turnCtx, node, finishTurn := b.beginEventTurn(streamCtx, ev)
	ownsFinish := false
	defer func() {
		if !ownsFinish {
			finishTurn(nil)
		}
	}()
	if errMsg := strings.TrimSpace(ev.GetClientError()); errMsg != "" && b.cfg.OnNodeError != nil {
		b.cfg.OnNodeError(turnCtx, node, errMsg)
	}
	if ev.GetHangUp() {
		b.handleHangUp(node)
		return
	}
	if node != "" {
		b.mu.Lock()
		b.lastActiveNode = node
		b.mu.Unlock()
	}
	if ev.GetUserText() != "" {
		b.setVoiceSuppressed(node, false)
		if b.cfg.OnResume != nil && node != "" {
			b.cfg.OnResume(node)
		}
		ownsFinish = true
		b.startSpeculation(turnCtx, ev, sendCmd, wg, finishTurn)
		return
	}
	if ev.GetPlaybackFinished() {
		b.commitPlayback(turnCtx, ev, sendCmd)
	}
}

func (b *Brain) setVoiceSuppressed(node string, suppressed bool) {
	if node == "" {
		return
	}
	b.mu.Lock()
	if suppressed {
		b.suppressed[node] = true
	} else {
		delete(b.suppressed, node)
	}
	b.mu.Unlock()
}

func (b *Brain) isVoiceSuppressed(node string) bool {
	if node == "" {
		return false
	}
	b.mu.Lock()
	suppressed := b.suppressed[node]
	b.mu.Unlock()
	return suppressed
}

func (b *Brain) completeEndCall(node string) {
	if node == "" {
		return
	}
	b.mu.Lock()
	delete(b.nodeSessions, node)
	delete(b.carry, node)
	b.suppressed[node] = true
	b.mu.Unlock()
	if b.cfg.OnHangUp != nil {
		b.cfg.OnHangUp(node)
	}
}

func (b *Brain) handleHangUp(node string) {
	if node == "" {
		return
	}
	b.mu.Lock()
	if cancel := b.nodeCancels[node]; cancel != nil {
		cancel()
		delete(b.nodeCancels, node)
	}
	if uiCancel := b.nodeUICancels[node]; uiCancel != nil {
		uiCancel()
		delete(b.nodeUICancels, node)
	}
	delete(b.activeUICount, node)
	delete(b.nodeSessions, node)
	delete(b.carry, node)
	b.suppressed[node] = true
	for id, pt := range b.pending {
		if pt.node == node {
			delete(b.pending, id)
		}
	}
	if b.lastActiveNode == node {
		b.lastActiveNode = ""
	}
	b.mu.Unlock()
	if b.cfg.OnHangUp != nil {
		b.cfg.OnHangUp(node)
	}
}

func (b *Brain) startSpeculation(turnCtx context.Context, ev *voicev1.BrainEvent, sendCmd func(*voicev1.BrainCommand) error, wg *sync.WaitGroup, finishTurn func(error)) {
	node := ev.GetNode()
	specCtx, cancel := context.WithCancel(turnCtx)
	b.mu.Lock()
	if prev := b.nodeCancels[node]; prev != nil {
		prev()
	}
	b.nodeCancels[node] = cancel
	b.mu.Unlock()

	wg.Go(func() {
		var stepErr error
		defer func() {
			cancel()
			finishTurn(stepErr)
		}()
		stepErr = b.runSpeculation(turnCtx, specCtx, ev, sendCmd, wg)
	})
}

func (b *Brain) runSpeculation(
	turnCtx, specCtx context.Context,
	ev *voicev1.BrainEvent,
	sendCmd func(*voicev1.BrainCommand) error,
	wg *sync.WaitGroup,
) error {
	if b.cfg.CheapEngine == nil {
		if b.cfg.Log != nil {
			b.cfg.Log.Warn("voice brain: cheap engine not configured")
		}
		return nil
	}
	startedAt := b.now()
	node := ev.GetNode()
	userText := strings.TrimSpace(ev.GetUserText())
	if carried := b.takeCarry(node); carried != "" {
		userText = carried + " " + userText
	}
	snap := b.loadSnapshot()
	sys := cmpOr(snap.TalkerSystem, snap.System)
	tagged := formatVoiceTurn(node, snap.ActiveTasks, userText)
	history := append(trimTalkerTail(chooseTalkerBase(snap)), b.pendingMessages(node)...)

	out := newSpecOutcome()
	defer out.abortIfUncommitted()
	tools := b.talkerTools(turnCtx, wg, ev, userText, out, sendCmd)
	req := b.fitRequest(sys, snap.Summary, history, dialog.TextMessage(dialog.User, tagged), tools)
	req.Session = b.lookupWarmSession(node, req)

	stepCtx, cancelStep := context.WithTimeout(b.tagTask(specCtx, "talk"), talkerStepTimeout)
	defer cancelStep()
	reply, err := b.cfg.CheapEngine.Step(stepCtx, req)
	out.closeQueue()
	if specCtx.Err() != nil {
		return specCtx.Err()
	}
	if err != nil {
		b.clearNodeSession(node)
		if b.cfg.Log != nil {
			b.cfg.Log.Warn("voice brain cheap step failed", "node", node, "turn_id", ev.GetTurnId(), "error", err)
		}
		b.sendStopMic(specCtx, sendCmd, ev)
		return err
	}

	out.mu.Lock()
	reqs := slices.Clone(out.tasks)
	hasUI := out.uiCount > 0
	out.mu.Unlock()
	meta := specMeta{
		startedAt:   startedAt,
		traceparent: cmpOr(b.traceparent(turnCtx), ev.GetTraceparent()),
		reqSummary:  req.Summary,
	}
	b.finishSpeculation(specCtx, ev, userText, meta, reply, reqs, hasUI, out.uiGate, out.endCall.Load(), sendCmd)
	return nil
}

func chooseTalkerBase(snap agent.Snapshot) []dialog.Message {
	if len(snap.TalkerMessages) > 0 {
		return snap.TalkerMessages
	}
	return snap.Messages
}

func trimTalkerTail(msgs []dialog.Message) []dialog.Message {
	if len(msgs) <= maxTalkerHistoryMessages {
		return slices.Clone(msgs)
	}
	excess := len(msgs) - maxTalkerHistoryMessages
	drop := min(((excess+talkerHistoryTrimStep-1)/talkerHistoryTrimStep)*talkerHistoryTrimStep, len(msgs))
	tail := msgs[drop:]
	for len(tail) > 0 && tail[0].Role != dialog.User {
		tail = tail[1:]
	}
	return slices.Clone(tail)
}

func lastAssistantText(msgs []dialog.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == dialog.Assistant {
			return msgs[i].Text()
		}
	}
	return ""
}

func (b *Brain) lookupWarmSession(node string, req engine.Request) string {
	if node == "" || len(req.Messages) <= 1 {
		return ""
	}
	priorAssistant := lastAssistantText(req.Messages[:len(req.Messages)-1])
	if priorAssistant == "" {
		return ""
	}
	b.mu.Lock()
	ws, ok := b.nodeSessions[node]
	b.mu.Unlock()
	if !ok || ws.id == "" || ws.summary != req.Summary || ws.lastAssistant != priorAssistant {
		return ""
	}
	return ws.id
}

func (b *Brain) saveWarmSession(node, summary, assistantText, sessionID string) {
	if node == "" {
		return
	}
	b.mu.Lock()
	if sessionID == "" || assistantText == "" {
		delete(b.nodeSessions, node)
	} else {
		b.nodeSessions[node] = warmSession{id: sessionID, summary: summary, lastAssistant: assistantText}
	}
	b.mu.Unlock()
}

func (b *Brain) clearNodeSession(node string) {
	if node == "" {
		return
	}
	b.mu.Lock()
	delete(b.nodeSessions, node)
	b.mu.Unlock()
}

func (b *Brain) finishSpeculation(
	specCtx context.Context,
	ev *voicev1.BrainEvent,
	userText string,
	meta specMeta,
	reply engine.Reply,
	reqs []string,
	hasUI bool,
	uiGate *specUIGate,
	endCall bool,
	sendCmd func(*voicev1.BrainCommand) error,
) {
	node := ev.GetNode()
	toolParts := extractToolParts(reply.Message)
	spokenText, hasSpeech := agent.Visible(reply.Message.Text())
	hasDelegated := len(reqs) > 0 || hasUI
	switch {
	case hasDelegated:
		b.clearNodeSession(node)
		if b.hasCommitTalk() {
			dur := max(b.now().Sub(meta.startedAt), 0)
			b.commitTalkTurn(specCtx, ev.GetTurnId(), node, userText, spokenText, false, dur, reply.Usage, toolParts)
		}
		uiGate.resolve(true)
		b.enqueueDelegated(specCtx, ev.GetTurnId(), node, reqs)
	case hasSpeech:
		b.saveWarmSession(node, meta.reqSummary, spokenText, reply.Session)
	default:
		b.clearNodeSession(node)
	}
	if !hasSpeech {
		b.handleSilentReply(specCtx, ev, hasDelegated, endCall, sendCmd)
		return
	}

	b.storePending(ev.GetTurnId(), pendingTurn{
		seq:         b.pendingSeq.Add(1),
		node:        node,
		userText:    userText,
		fullText:    spokenText,
		usage:       reply.Usage,
		toolParts:   toolParts,
		startedAt:   meta.startedAt,
		traceparent: meta.traceparent,
		committed:   hasDelegated,
		delegated:   hasDelegated,
		endCall:     endCall,
	})
	b.sendBrainCmd(specCtx, sendCmd, &voicev1.BrainCommand{
		TurnId:  ev.GetTurnId(),
		Node:    node,
		Text:    spokenText,
		EndCall: endCall,
	})
}

func (b *Brain) startSpeculativeUIWorker(
	turnCtx context.Context,
	wg *sync.WaitGroup,
	turnID, node, userText string,
	out *specOutcome,
) {
	if b.cfg.UITask == nil || b.cfg.UITask.Call == nil {
		return
	}
	uiCtx, cancel := context.WithCancel(turnCtx)
	out.uiCancel = cancel
	b.mu.Lock()
	if prev := b.nodeUICancels[node]; prev != nil {
		prev()
	}
	b.nodeUICancels[node] = cancel
	b.activeUICount[node]++
	b.mu.Unlock()

	wg.Go(func() {
		defer func() {
			cancel()
			b.mu.Lock()
			if b.activeUICount[node] > 1 {
				b.activeUICount[node]--
			} else {
				delete(b.activeUICount, node)
			}
			b.mu.Unlock()
		}()
		idx := 0
		for req := range out.uiQueue {
			if uiCtx.Err() != nil {
				return
			}
			idx++
			b.runOneDirectUITask(uiCtx, out.uiGate, turnID, node, userText, idx, req)
		}
	})
}

func (b *Brain) runOneDirectUITask(ctx context.Context, gate *specUIGate, turnID, node, userText string, idx int, req directUITaskReq) {
	voiceGoal := formatVoiceUIGoal(req.goal, userText, b.loadSnapshot().OwnerLanguage)
	rawArgs, err := json.Marshal(map[string]any{
		"goal":             voiceGoal,
		"domain":           req.domain,
		"target":           req.target,
		"keep_opened_tabs": req.keepOpenedTabs,
		"keep_opened_apps": req.keepOpenedApps,
	})
	if err != nil {
		return
	}
	startedAt := b.now()
	callCtx, cancelCall := context.WithTimeout(ctx, uiTaskStepTimeout)
	res, callErr := b.cfg.UITask.Call(callCtx, rawArgs)
	cancelCall()
	if !gate.wait(ctx) {
		return
	}
	if callErr != nil {
		res = tools.Result{Content: callErr.Error(), IsError: true}
	}
	spoken := extractUISummary(res)
	if spoken == "" {
		return
	}
	callID := fmt.Sprintf("ui-%s-%d", cmpOr(turnID, strconv.FormatUint(b.seq.Add(1), 10)), idx)
	parts := dialog.ToolCalled(callID, "ui_task", rawArgs, res.Content, res.IsError)
	b.clearNodeSession(node)
	if b.hasCommitTalk() {
		dur := max(b.now().Sub(startedAt), 0)
		b.commitTalkTurn(ctx, callID, node, "[ui_task] "+req.goal, spoken, false, dur, dialog.Usage{UsageState: dialog.UsageUnavailable}, parts)
	}
	if b.cfg.Speech != nil && node != "" && !b.isVoiceSuppressed(node) {
		if _, err := b.cfg.Speech.Converse(ctx, node, spoken); err != nil && ctx.Err() == nil && b.cfg.Log != nil {
			b.cfg.Log.Warn("voice brain ui_task converse failed", "node", node, "error", err)
		}
	}
}

func formatVoiceUIGoal(goal, userText, ownerLang string) string {
	langHint := "the owner's spoken language"
	if hasCyrillic(userText) || hasCyrillic(goal) {
		langHint = "Russian"
	} else if ownerLang != "" {
		langHint = ownerLang
	}
	return fmt.Sprintf(
		"%s\n[Voice reply requirement: write your final summary as 1-2 short natural spoken sentences in %s (masculine first-person in Slavic languages, e.g. 'я открыл'), plain text only, without Markdown, bullet lists, or URLs.]",
		goal, langHint,
	)
}

func hasCyrillic(s string) bool {
	for _, r := range s {
		if r >= 0x0400 && r <= 0x04FF {
			return true
		}
	}
	return false
}

func extractUISummary(res tools.Result) string {
	text := strings.TrimSpace(res.Content)
	if text == "" {
		return ""
	}
	for _, line := range strings.Split(text, "\n") {
		if after, ok := strings.CutPrefix(strings.TrimSpace(line), "summary:"); ok {
			if clean := strings.TrimSpace(after); clean != "" {
				return clean
			}
		}
	}
	return text
}

func (b *Brain) enqueueDelegated(ctx context.Context, turnID, node string, reqs []string) {
	if b.cfg.EnqueueTask == nil {
		return
	}
	for _, taskText := range reqs {
		seq := b.seq.Add(1)
		taskID := fmt.Sprintf("ask-%s-%d", b.bootID, seq)
		if turnID != "" {
			taskID = fmt.Sprintf("ask-%s-%s-%d", b.bootID, turnID, seq)
		}
		if err := b.cfg.EnqueueTask(ctx, taskID, node, taskText); err != nil && b.cfg.Log != nil {
			b.cfg.Log.Warn("voice brain enqueue task failed", "node", node, "turn_id", turnID, "error", err)
		}
	}
}

func (b *Brain) handleSilentReply(ctx context.Context, ev *voicev1.BrainEvent, delegated, endCall bool, sendCmd func(*voicev1.BrainCommand) error) {
	if endCall {
		b.completeEndCall(ev.GetNode())
		b.sendBrainCmd(ctx, sendCmd, &voicev1.BrainCommand{
			TurnId:  ev.GetTurnId(),
			Node:    ev.GetNode(),
			EndCall: true,
		})
		return
	}
	if delegated {
		b.sendBrainCmd(ctx, sendCmd, &voicev1.BrainCommand{
			TurnId:     ev.GetTurnId(),
			Node:       ev.GetNode(),
			StatusText: "Working…",
		})
		return
	}
	b.sendStopMic(ctx, sendCmd, ev)
}

func (b *Brain) storePending(turnID string, pt pendingTurn) {
	b.mu.Lock()
	b.pending[turnID] = pt
	b.mu.Unlock()
}

func (b *Brain) peekPending(turnID string) (pendingTurn, bool) {
	b.mu.Lock()
	pt, ok := b.pending[turnID]
	b.mu.Unlock()
	return pt, ok
}

func (b *Brain) deletePending(turnID string) {
	b.mu.Lock()
	delete(b.pending, turnID)
	b.mu.Unlock()
}

func (b *Brain) sendStopMic(ctx context.Context, sendCmd func(*voicev1.BrainCommand) error, ev *voicev1.BrainEvent) {
	b.sendBrainCmd(ctx, sendCmd, &voicev1.BrainCommand{
		TurnId:  ev.GetTurnId(),
		Node:    ev.GetNode(),
		StopMic: true,
	})
}

func (b *Brain) sendBrainCmd(ctx context.Context, sendCmd func(*voicev1.BrainCommand) error, cmd *voicev1.BrainCommand) {
	b.attachTraceparent(ctx, cmd)
	if err := sendCmd(cmd); err != nil && ctx.Err() == nil && b.cfg.Log != nil {
		b.cfg.Log.Warn("voice brain send command failed", "node", cmd.GetNode(), "turn_id", cmd.GetTurnId(), "error", err)
	}
}

func (b *Brain) talkerTools(
	turnCtx context.Context,
	wg *sync.WaitGroup,
	ev *voicev1.BrainEvent,
	userText string,
	out *specOutcome,
	sendCmd func(*voicev1.BrainCommand) error,
) tools.Provider {
	var list []tools.Tool
	if b.cfg.Journal != nil && b.cfg.Journal.Call != nil {
		jt := *b.cfg.Journal
		jt.Bounded = true
		jt.Consequences = false
		list = append(list, jt)
	}
	if b.cfg.UITask != nil {
		list = append(list, b.directUITaskTool(turnCtx, wg, ev, userText, out, sendCmd))
	}
	if b.cfg.EnqueueTask != nil {
		list = append(list, b.askAgentTool(ev, out, sendCmd))
	}
	list = append(list, tools.Tool{
		Name:        "end_call",
		Description: "End the active voice call after speaking a brief farewell.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		Bounded:     true,
		Call: func(context.Context, json.RawMessage) (tools.Result, error) {
			out.endCall.Store(true)
			return tools.Result{Content: "ending call"}, nil
		},
	})
	return tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) {
		return list, nil
	})
}

func (b *Brain) askAgentTool(ev *voicev1.BrainEvent, out *specOutcome, sendCmd func(*voicev1.BrainCommand) error) tools.Tool {
	return tools.Tool{
		Name:        "ask_agent",
		Description: "Start your own background tool/connector lookup or action for non-UI requests. Pass your owner's exact request without adding unasked sub-tasks.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"task":{"type":"string","description":"Exact request to look up or execute, without extra sub-tasks."},"status":{"type":"string","description":"Short 2-4 word first-person status in conversation language (e.g. 'Проверяю GitHub')."}},"required":["task"],"additionalProperties":false}`),
		Bounded:     true,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args struct {
				Task   string `json:"task"`
				Status string `json:"status"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return tools.Result{Content: err.Error(), IsError: true}, nil //nolint:nilerr // tool errors are returned as IsError results.
			}
			out.mu.Lock()
			out.tasks = append(out.tasks, args.Task)
			out.mu.Unlock()
			if st := strings.TrimSpace(args.Status); st != "" {
				b.sendBrainCmd(ctx, sendCmd, &voicev1.BrainCommand{
					TurnId:     ev.GetTurnId(),
					Node:       ev.GetNode(),
					StatusText: st,
				})
			}
			return tools.Result{Content: "delegated"}, nil
		},
	}
}

func (b *Brain) directUITaskTool(
	turnCtx context.Context,
	wg *sync.WaitGroup,
	ev *voicev1.BrainEvent,
	userText string,
	out *specOutcome,
	sendCmd func(*voicev1.BrainCommand) error,
) tools.Tool {
	return tools.Tool{
		Name:        "ui_task",
		Description: "Execute a browser, desktop app, or cross-domain UI task directly on the speaking device (or named target) in parallel while you speak a brief acknowledgement.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"goal":{"type":"string","description":"Exact UI objective to perform on the target device."},"domain":{"type":"string","enum":["screen","browser","all"],"description":"UI domain: screen for desktop apps, browser for web tabs, all for both."},"target":{"type":"string","description":"Optional target host ('nest' or paired node name; omit to run on the current speaking device)."},"keep_opened_tabs":{"type":"boolean","description":"Default false. Leave false whenever opening a tab to read, fill, or check something and report back (even if the owner said 'open X and tell me Y'). Set true ONLY when the owner wants the tab left open after you finish so they can browse it themselves."},"keep_opened_apps":{"type":"boolean","description":"Default false. Leave false whenever launching an app to compute, check, or act and report back (even if the owner said 'open X and compute Y'). Set true ONLY when the owner wants the app left open after you finish so they can use it themselves."},"status":{"type":"string","description":"Short 2-4 word first-person status in conversation language (e.g. 'Считаю в калькуляторе')."}},"required":["goal","domain"],"additionalProperties":false}`),
		Bounded:     true,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args struct {
				Goal           string `json:"goal"`
				Domain         string `json:"domain"`
				Target         string `json:"target"`
				KeepOpenedTabs bool   `json:"keep_opened_tabs"`
				KeepOpenedApps bool   `json:"keep_opened_apps"`
				Status         string `json:"status"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return tools.Result{Content: err.Error(), IsError: true}, nil //nolint:nilerr // tool errors are returned as IsError results.
			}
			goal := strings.TrimSpace(args.Goal)
			if goal == "" {
				return tools.Result{Content: "goal is required", IsError: true}, nil
			}
			req := directUITaskReq{
				goal:           goal,
				domain:         cmp.Or(strings.TrimSpace(args.Domain), "all"),
				target:         cmp.Or(strings.TrimSpace(args.Target), ev.GetNode()),
				keepOpenedTabs: args.KeepOpenedTabs,
				keepOpenedApps: args.KeepOpenedApps,
			}
			b.enqueueSpeculativeUI(turnCtx, wg, ev, userText, out, req)
			if st := strings.TrimSpace(args.Status); st != "" {
				b.sendBrainCmd(ctx, sendCmd, &voicev1.BrainCommand{
					TurnId:     ev.GetTurnId(),
					Node:       ev.GetNode(),
					StatusText: st,
				})
			}
			return tools.Result{Content: "ui_task running in background. Reply now with 1 short spoken acknowledgement sentence in the owner's language (never output NO_REPLY)."}, nil
		},
	}
}

func (b *Brain) enqueueSpeculativeUI(
	turnCtx context.Context,
	wg *sync.WaitGroup,
	ev *voicev1.BrainEvent,
	userText string,
	out *specOutcome,
	req directUITaskReq,
) {
	out.mu.Lock()
	if out.uiCount == 0 {
		b.startSpeculativeUIWorker(turnCtx, wg, ev.GetTurnId(), ev.GetNode(), userText, out)
	}
	out.uiCount++
	out.mu.Unlock()
	select {
	case out.uiQueue <- req:
	default:
	}
}

func extractToolParts(msg dialog.Message) []dialog.Part {
	var out []dialog.Part
	for _, p := range msg.Parts {
		if p.Type == dialog.ToolCall || p.Type == dialog.ToolResponse {
			out = append(out, p)
		}
	}
	return out
}

func (b *Brain) pendingMessages(node string) []dialog.Message {
	b.mu.Lock()
	var items []pendingTurn
	for _, pt := range b.pending {
		if pt.node == node && !pt.committed {
			items = append(items, pt)
		}
	}
	b.mu.Unlock()
	if len(items) == 0 {
		return nil
	}
	slices.SortFunc(items, func(a, b pendingTurn) int { return cmp.Compare(a.seq, b.seq) })
	msgs := make([]dialog.Message, 0, len(items)*2)
	for _, pt := range items {
		msgs = append(msgs,
			dialog.TextMessage(dialog.User, formatVoiceTurn(pt.node, nil, pt.userText)),
			engine.Message(false, "", pt.fullText, pt.toolParts...),
		)
	}
	return msgs
}

func (b *Brain) commitPlayback(ctx context.Context, ev *voicev1.BrainEvent, sendCmd func(*voicev1.BrainCommand) error) {
	pt, _ := b.peekPending(ev.GetTurnId())
	node := cmpOr(ev.GetNode(), pt.node)
	if ev.GetInterrupted() {
		b.clearNodeSession(node)
	}
	if !pt.committed && b.hasCommitTalk() {
		b.commitPlaybackTurn(ctx, ev, pt, node)
	}
	b.deletePending(ev.GetTurnId())
	if pt.endCall && !ev.GetInterrupted() {
		b.completeEndCall(node)
		return
	}
	if node != "" && (pt.delegated || b.hasActiveNodeTasks(node)) {
		b.sendBrainCmd(ctx, sendCmd, &voicev1.BrainCommand{
			Node:       node,
			StatusText: "Working…",
		})
	}
}

func (b *Brain) commitPlaybackTurn(ctx context.Context, ev *voicev1.BrainEvent, pt pendingTurn, node string) {
	userText := cmpOr(pt.userText, ev.GetUserText())
	if strings.TrimSpace(userText) == "" {
		return
	}
	var dur time.Duration
	if !pt.startedAt.IsZero() {
		dur = max(b.now().Sub(pt.startedAt), 0)
	}
	playedText := ev.GetPlayedText()
	if playedText == "" && !ev.GetInterrupted() {
		playedText = pt.fullText
	}
	playedText, visible := agent.Visible(playedText)
	switch {
	case visible:
		b.commitTalkTurn(ctx, ev.GetTurnId(), node, userText, playedText, ev.GetInterrupted(), dur, pt.usage, pt.toolParts)
	case len(pt.toolParts) > 0:
		b.commitTalkTurn(ctx, ev.GetTurnId(), node, userText, "", ev.GetInterrupted(), dur, pt.usage, pt.toolParts)
	case ev.GetInterrupted():
		b.putCarry(node, userText)
	}
}

func (b *Brain) hasActiveNodeTasks(node string) bool {
	if node == "" {
		return false
	}
	b.mu.Lock()
	uiActive := b.activeUICount[node] > 0
	b.mu.Unlock()
	return uiActive || b.loadSnapshot().ActiveNodeTasks[node] > 0
}

func (b *Brain) commitTalkTurn(ctx context.Context, turnID, node, userText, playedText string, interrupted bool, duration time.Duration, usage dialog.Usage, toolParts []dialog.Part) {
	if turnID == "" {
		turnID = strconv.FormatUint(b.seq.Add(1), 10)
	}
	origin := fmt.Sprintf("voice:%s-%s", b.bootID, turnID)
	var err error
	switch {
	case b.cfg.CommitTalkDuration != nil:
		err = b.cfg.CommitTalkDuration(ctx, origin, node, userText, playedText, interrupted, duration, usage, toolParts...)
	case b.cfg.CommitTalk != nil:
		err = b.cfg.CommitTalk(ctx, origin, node, userText, playedText, interrupted, usage, toolParts...)
	default:
		return
	}
	if err != nil && b.cfg.Log != nil {
		b.cfg.Log.Warn("voice brain commit talk failed", "node", node, "turn_id", turnID, "error", err)
	}
}

func cmpOr(primary, fallback string) string {
	if primary != "" {
		return primary
	}
	return fallback
}

func (b *Brain) putCarry(node, text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.carry[node] = carryTurn{text: text, at: b.now()}
}

func (b *Brain) takeCarry(node string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	c, ok := b.carry[node]
	if !ok {
		return ""
	}
	delete(b.carry, node)
	if b.now().Sub(c.at) > carryTTL {
		return ""
	}
	return c.text
}

func formatVoiceTurn(node string, activeTasks []string, userText string) string {
	var hdr strings.Builder
	fmt.Fprintf(&hdr, "[channel: node/%s, modality: voice]\n", node)
	if len(activeTasks) > 0 {
		fmt.Fprintf(&hdr, "[active tasks: %s]\n", strings.Join(activeTasks, "; "))
	}
	hdr.WriteString(userText)
	return hdr.String()
}

// NotifyApprovalDone announces a completed approval decision aloud on the last active voice node.
func (b *Brain) NotifyApprovalDone(ctx context.Context, tool string, approved bool, outcome string) {
	if b.cfg.Speech == nil {
		return
	}
	b.mu.Lock()
	node := b.lastActiveNode
	if node != "" && b.suppressed[node] {
		node = ""
	}
	b.mu.Unlock()
	if node == "" {
		return
	}
	prompt := b.approvalAnnouncement(ctx, node, tool, approved, outcome)
	if _, err := b.cfg.Speech.Converse(ctx, node, prompt); err != nil && b.cfg.Log != nil {
		b.cfg.Log.Warn("voice brain notifyApproval", "node", node, "error", err)
	}
}

func (b *Brain) approvalAnnouncement(ctx context.Context, node, tool string, approved bool, outcome string) string {
	status := "rejected"
	if approved {
		status = "approved"
	}
	fallback := fmt.Sprintf("Approval for %s was %s (%s).", tool, status, outcome)
	if b.cfg.CheapEngine == nil {
		return fallback
	}
	snap := b.loadSnapshot()
	baseMsgs := chooseTalkerBase(snap)
	var msg strings.Builder
	fmt.Fprintf(&msg, "[channel: node/%s, modality: voice]\n", node)
	if snap.OwnerLanguage != "" && snap.Summary == "" && len(baseMsgs) == 0 {
		fmt.Fprintf(&msg, "[owner language: %s]\n", snap.OwnerLanguage)
	}
	fmt.Fprintf(&msg, "[notice]\n%s", fallback)
	stepCtx, cancelStep := context.WithTimeout(b.tagTask(ctx, "approval_notice"), talkerStepTimeout)
	defer cancelStep()
	req := b.fitRequest(cmpOr(snap.TalkerSystem, snap.System), snap.Summary, trimTalkerTail(baseMsgs), dialog.TextMessage(dialog.User, msg.String()), nil)
	reply, err := b.cfg.CheapEngine.Step(stepCtx, req)
	if err != nil {
		return fallback
	}
	spoken, ok := agent.Visible(reply.Message.Text())
	if !ok {
		return fallback
	}
	return spoken
}

func (b *Brain) fitRequest(sys, summary string, history []dialog.Message, current dialog.Message, toolProv tools.Provider) engine.Request {
	with := func(sum string, hist []dialog.Message) engine.Request {
		return engine.Request{
			System:   sys,
			Summary:  sum,
			Messages: append(slices.Clone(hist), current),
			Tools:    toolProv,
		}
	}
	req := with(summary, history)
	if b.cfg.Fits == nil || b.cfg.Fits(req) {
		return req
	}
	for len(history) > 0 {
		history = dropOldestTurn(history)
		req = with(summary, history)
		if b.cfg.Fits(req) {
			return req
		}
	}
	return with("", nil)
}

func dropOldestTurn(history []dialog.Message) []dialog.Message {
	rest := history[1:]
	for len(rest) > 0 && rest[0].Role != dialog.User {
		rest = rest[1:]
	}
	return rest
}

func (b *Brain) loadSnapshot() agent.Snapshot {
	if b.cfg.Snapshot == nil {
		return agent.Snapshot{}
	}
	if loaded := b.cfg.Snapshot(); loaded != nil {
		return *loaded
	}
	return agent.Snapshot{}
}
