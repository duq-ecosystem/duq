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
	Snapshot    func() *agent.Snapshot
	CommitTalk  func(ctx context.Context, origin, node, userText, playedText string, interrupted bool, usage dialog.Usage, toolParts ...dialog.Part) error
	EnqueueTask func(ctx context.Context, id, node, text string) error
	OnHangUp    func(node string)
	OnResume    func(node string)
	OnNodeError func(ctx context.Context, node, errMsg string)
	OnConnect   func(ctx context.Context)
	Now         func() time.Time
	Log         *slog.Logger
}

const (
	carryTTL          = 10 * time.Second
	talkerStepTimeout = 25 * time.Second
)

type pendingTurn struct {
	seq       uint64
	node      string
	userText  string
	fullText  string
	usage     dialog.Usage
	toolParts []dialog.Part
	committed bool
	delegated bool
}

type carryTurn struct {
	text string
	at   time.Time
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
	pending        map[string]pendingTurn
	carry          map[string]carryTurn
	lastActiveNode string
}

// New returns a new voice Brain.
func New(cfg Config) *Brain {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Brain{
		cfg:         cfg,
		bootID:      rand.Text()[:12],
		now:         now,
		nodeCancels: make(map[string]context.CancelFunc),
		pending:     make(map[string]pendingTurn),
		carry:       make(map[string]carryTurn),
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
	clear(b.pending)
	clear(b.nodeCancels)
	b.mu.Unlock()
}

func (b *Brain) handleEvent(ctx context.Context, ev *voicev1.BrainEvent, sendCmd func(*voicev1.BrainCommand) error, wg *sync.WaitGroup) {
	if errMsg := strings.TrimSpace(ev.GetClientError()); errMsg != "" && b.cfg.OnNodeError != nil {
		b.cfg.OnNodeError(ctx, ev.GetNode(), errMsg)
	}
	if ev.GetHangUp() {
		b.handleHangUp(ev.GetNode())
		return
	}
	if ev.GetNode() != "" {
		b.mu.Lock()
		b.lastActiveNode = ev.GetNode()
		b.mu.Unlock()
	}
	if ev.GetUserText() != "" {
		if b.cfg.OnResume != nil && ev.GetNode() != "" {
			b.cfg.OnResume(ev.GetNode())
		}
		b.startSpeculation(ctx, ev, sendCmd, wg)
		return
	}
	if ev.GetPlaybackFinished() {
		b.commitPlayback(ctx, ev, sendCmd)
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
	delete(b.carry, node)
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

func (b *Brain) startSpeculation(ctx context.Context, ev *voicev1.BrainEvent, sendCmd func(*voicev1.BrainCommand) error, wg *sync.WaitGroup) {
	node := ev.GetNode()
	specCtx, cancel := context.WithCancel(ctx)
	b.mu.Lock()
	if prev := b.nodeCancels[node]; prev != nil {
		prev()
	}
	b.nodeCancels[node] = cancel
	b.mu.Unlock()

	wg.Go(func() {
		defer cancel()
		b.runSpeculation(specCtx, ev, sendCmd)
	})
}

func (b *Brain) runSpeculation(ctx context.Context, ev *voicev1.BrainEvent, sendCmd func(*voicev1.BrainCommand) error) {
	if b.cfg.CheapEngine == nil {
		if b.cfg.Log != nil {
			b.cfg.Log.Warn("voice brain: cheap engine not configured")
		}
		return
	}
	userText := strings.TrimSpace(ev.GetUserText())
	if carried := b.takeCarry(ev.GetNode()); carried != "" {
		userText = carried + " " + userText
	}
	snap := b.loadSnapshot()
	sys := cmpOr(snap.TalkerSystem, snap.System)
	tagged := formatVoiceTurn(ev.GetNode(), snap.ActiveTasks, userText)
	baseMsgs := snap.TalkerMessages
	if len(baseMsgs) == 0 {
		baseMsgs = snap.Messages
	}
	history := append(slices.Clone(baseMsgs), b.pendingMessages(ev.GetNode())...)

	var (
		delMu     sync.Mutex
		delegated []string
		endCall   atomic.Bool
	)
	req := b.fitRequest(sys, snap.Summary, history, dialog.TextMessage(dialog.User, tagged), b.talkerTools(ev, &delMu, &delegated, &endCall, sendCmd))
	stepCtx, cancelStep := context.WithTimeout(ctx, talkerStepTimeout)
	defer cancelStep()
	reply, err := b.cfg.CheapEngine.Step(stepCtx, req)
	if ctx.Err() != nil {
		// Canceled speculation sends no BrainCommand and leaves zero events in the journal.
		return
	}
	if err != nil {
		if b.cfg.Log != nil {
			b.cfg.Log.Warn("voice brain cheap step failed", "node", ev.GetNode(), "turn_id", ev.GetTurnId(), "error", err)
		}
		b.sendStopMic(ctx, sendCmd, ev)
		return
	}

	delMu.Lock()
	reqs := slices.Clone(delegated)
	delMu.Unlock()
	b.finishSpeculation(ctx, ev, userText, reply, reqs, endCall.Load(), sendCmd)
}

func (b *Brain) finishSpeculation(ctx context.Context, ev *voicev1.BrainEvent, userText string, reply engine.Reply, reqs []string, endCall bool, sendCmd func(*voicev1.BrainCommand) error) {
	toolParts := extractToolParts(reply.Message)
	spokenText, hasSpeech := agent.Visible(reply.Message.Text())
	hasDelegated := len(reqs) > 0
	if hasDelegated {
		if b.cfg.CommitTalk != nil {
			b.commitTalkTurn(ctx, ev.GetTurnId(), ev.GetNode(), userText, spokenText, false, reply.Usage, toolParts)
		}
		b.enqueueDelegated(ctx, ev.GetTurnId(), ev.GetNode(), reqs)
	}
	if !hasSpeech {
		b.handleSilentReply(ctx, ev, hasDelegated, endCall, sendCmd)
		return
	}

	b.storePending(ev.GetTurnId(), pendingTurn{
		seq:       b.pendingSeq.Add(1),
		node:      ev.GetNode(),
		userText:  userText,
		fullText:  spokenText,
		usage:     reply.Usage,
		toolParts: toolParts,
		committed: hasDelegated,
		delegated: hasDelegated,
	})
	b.sendBrainCmd(ctx, sendCmd, &voicev1.BrainCommand{
		TurnId:  ev.GetTurnId(),
		Node:    ev.GetNode(),
		Text:    spokenText,
		EndCall: endCall,
	})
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
	if err := sendCmd(cmd); err != nil && ctx.Err() == nil && b.cfg.Log != nil {
		b.cfg.Log.Warn("voice brain send command failed", "node", cmd.GetNode(), "turn_id", cmd.GetTurnId(), "error", err)
	}
}

func (b *Brain) talkerTools(ev *voicev1.BrainEvent, delMu *sync.Mutex, delegated *[]string, endCall *atomic.Bool, sendCmd func(*voicev1.BrainCommand) error) tools.Provider {
	var list []tools.Tool
	if b.cfg.EnqueueTask != nil {
		list = append(list, tools.Tool{
			Name:        "ask_agent",
			Description: "Start your own background tool/connector lookup or action for this request. Pass your owner's exact request without adding unasked sub-tasks.",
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
				delMu.Lock()
				*delegated = append(*delegated, args.Task)
				delMu.Unlock()
				if st := strings.TrimSpace(args.Status); st != "" {
					b.sendBrainCmd(ctx, sendCmd, &voicev1.BrainCommand{
						TurnId:     ev.GetTurnId(),
						Node:       ev.GetNode(),
						StatusText: st,
					})
				}
				return tools.Result{Content: "delegated"}, nil
			},
		})
	}
	list = append(list, tools.Tool{
		Name:        "end_call",
		Description: "End the active voice call after speaking a brief farewell.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		Bounded:     true,
		Call: func(context.Context, json.RawMessage) (tools.Result, error) {
			endCall.Store(true)
			return tools.Result{Content: "ending call"}, nil
		},
	})
	return tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) {
		return list, nil
	})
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
	if !pt.committed && b.cfg.CommitTalk != nil {
		userText := cmpOr(pt.userText, ev.GetUserText())
		if strings.TrimSpace(userText) != "" {
			playedText := ev.GetPlayedText()
			if playedText == "" && !ev.GetInterrupted() {
				playedText = pt.fullText
			}
			playedText, visible := agent.Visible(playedText)
			switch {
			case visible:
				b.commitTalkTurn(ctx, ev.GetTurnId(), node, userText, playedText, ev.GetInterrupted(), pt.usage, pt.toolParts)
			case len(pt.toolParts) > 0:
				b.commitTalkTurn(ctx, ev.GetTurnId(), node, userText, "", ev.GetInterrupted(), pt.usage, pt.toolParts)
			case ev.GetInterrupted():
				b.putCarry(node, userText)
			}
		}
	}
	b.deletePending(ev.GetTurnId())
	if node != "" && (pt.delegated || b.hasActiveNodeTasks(node)) {
		b.sendBrainCmd(ctx, sendCmd, &voicev1.BrainCommand{
			Node:       node,
			StatusText: "Working…",
		})
	}
}

func (b *Brain) hasActiveNodeTasks(node string) bool {
	if node == "" {
		return false
	}
	return b.loadSnapshot().ActiveNodeTasks[node] > 0
}

func (b *Brain) commitTalkTurn(ctx context.Context, turnID, node, userText, playedText string, interrupted bool, usage dialog.Usage, toolParts []dialog.Part) {
	if turnID == "" {
		turnID = strconv.FormatUint(b.seq.Add(1), 10)
	}
	origin := fmt.Sprintf("voice:%s-%s", b.bootID, turnID)
	if err := b.cfg.CommitTalk(ctx, origin, node, userText, playedText, interrupted, usage, toolParts...); err != nil && b.cfg.Log != nil {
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
	baseMsgs := snap.TalkerMessages
	if len(baseMsgs) == 0 {
		baseMsgs = snap.Messages
	}
	var msg strings.Builder
	fmt.Fprintf(&msg, "[channel: node/%s, modality: voice]\n", node)
	if snap.OwnerLanguage != "" && snap.Summary == "" && len(baseMsgs) == 0 {
		fmt.Fprintf(&msg, "[owner language: %s]\n", snap.OwnerLanguage)
	}
	fmt.Fprintf(&msg, "[notice]\n%s", fallback)
	stepCtx, cancelStep := context.WithTimeout(ctx, talkerStepTimeout)
	defer cancelStep()
	req := b.fitRequest(cmpOr(snap.TalkerSystem, snap.System), snap.Summary, slices.Clone(baseMsgs), dialog.TextMessage(dialog.User, msg.String()), nil)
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
