// Package brain drives live node voice conversations over VoiceService.Brain gRPC bidirectional streaming.
package brain

import (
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
	Snapshot    func() *agent.Snapshot
	CommitTalk  func(ctx context.Context, origin, node, userText, playedText string, interrupted bool, usage dialog.Usage) error
	EnqueueTask func(ctx context.Context, id, node, text string) error
	Log         *slog.Logger
}

type pendingTurn struct {
	node     string
	userText string
	fullText string
	usage    dialog.Usage
}

// Brain maintains the VoiceService.Brain stream to duq-voice (P-7).
type Brain struct {
	cfg    Config
	bootID string
	seq    atomic.Uint64

	mu             sync.Mutex
	nodeCancels    map[string]context.CancelFunc
	pending        map[string]pendingTurn
	lastActiveNode string
}

// New returns a new voice Brain.
func New(cfg Config) *Brain {
	return &Brain{
		cfg:         cfg,
		bootID:      rand.Text()[:12],
		nodeCancels: make(map[string]context.CancelFunc),
		pending:     make(map[string]pendingTurn),
	}
}

// Run maintains the Voice.Brain bidirectional stream with exponential backoff reconnect until ctx ends.
func (b *Brain) Run(ctx context.Context) error {
	if b.cfg.Voice == nil {
		<-ctx.Done()
		return ctx.Err()
	}
	const (
		minBackoff = 100 * time.Millisecond
		maxBackoff = 5 * time.Second
	)
	backoff := minBackoff
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		receivedEvent, err := b.runStream(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if receivedEvent {
			backoff = minBackoff
		}
		if b.cfg.Log != nil && err != nil {
			b.cfg.Log.Warn("voice brain stream disconnected, reconnecting", "error", err, "backoff", backoff)
		}
		waitCtx, cancelWait := context.WithTimeout(ctx, backoff)
		<-waitCtx.Done()
		cancelWait()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func (b *Brain) runStream(ctx context.Context) (bool, error) {
	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()

	stream, err := b.cfg.Voice.Brain(streamCtx)
	if err != nil {
		return false, err
	}

	var (
		sendMu        sync.Mutex
		wg            sync.WaitGroup
		receivedEvent bool
	)
	defer wg.Wait()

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

func (b *Brain) handleEvent(ctx context.Context, ev *voicev1.BrainEvent, sendCmd func(*voicev1.BrainCommand) error, wg *sync.WaitGroup) {
	if ev.GetNode() != "" {
		b.mu.Lock()
		b.lastActiveNode = ev.GetNode()
		b.mu.Unlock()
	}
	if ev.GetUserText() != "" {
		b.startSpeculation(ctx, ev, sendCmd, wg)
		return
	}
	if ev.GetPlaybackFinished() {
		b.commitPlayback(ctx, ev)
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
	snap := b.loadSnapshot()
	sys := snap.System
	if len(snap.ActiveTasks) > 0 {
		sys += "\n\nActive background tasks:\n- " + strings.Join(snap.ActiveTasks, "\n- ")
	}
	tagged := fmt.Sprintf("[channel: node/%s, modality: voice]\n%s", ev.GetNode(), ev.GetUserText())
	msgs := append(slices.Clone(snap.Messages), dialog.TextMessage(dialog.User, tagged))

	req := engine.Request{
		System:   sys,
		Summary:  snap.Summary,
		Messages: msgs,
		Tools:    b.askAgentTools(ev),
	}
	reply, err := b.cfg.CheapEngine.Step(ctx, req)
	if ctx.Err() != nil {
		// Canceled speculation sends no BrainCommand and leaves zero events in the journal.
		return
	}
	if err != nil {
		if b.cfg.Log != nil {
			b.cfg.Log.Warn("voice brain cheap step failed", "node", ev.GetNode(), "turn_id", ev.GetTurnId(), "error", err)
		}
		return
	}

	text := reply.Message.Text()
	b.mu.Lock()
	b.pending[ev.GetTurnId()] = pendingTurn{
		node:     ev.GetNode(),
		userText: ev.GetUserText(),
		fullText: text,
		usage:    reply.Usage,
	}
	b.mu.Unlock()

	if err := sendCmd(&voicev1.BrainCommand{
		TurnId: ev.GetTurnId(),
		Node:   ev.GetNode(),
		Text:   text,
	}); err != nil && ctx.Err() == nil && b.cfg.Log != nil {
		b.cfg.Log.Warn("voice brain send command failed", "node", ev.GetNode(), "turn_id", ev.GetTurnId(), "error", err)
	}
}

func (b *Brain) askAgentTools(ev *voicev1.BrainEvent) tools.Provider {
	if b.cfg.EnqueueTask == nil {
		return nil
	}
	tl := tools.Tool{
		Name:        "ask_agent",
		Description: "Delegate a complex, multi-step, or tool-requiring task to the main Duq agent.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"task":{"type":"string"}},"required":["task"],"additionalProperties":false}`),
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args struct {
				Task string `json:"task"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return tools.Result{Content: err.Error(), IsError: true}, nil //nolint:nilerr // tool errors are returned as IsError results.
			}
			id := ev.GetTurnId()
			if id == "" {
				id = fmt.Sprintf("%s-%d", b.bootID, b.seq.Add(1))
			}
			if err := b.cfg.EnqueueTask(ctx, id, ev.GetNode(), args.Task); err != nil {
				return tools.Result{Content: err.Error(), IsError: true}, nil //nolint:nilerr // tool errors are returned as IsError results.
			}
			return tools.Result{Content: "Task queued for the main agent."}, nil
		},
	}
	return tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) {
		return []tools.Tool{tl}, nil
	})
}

func (b *Brain) commitPlayback(ctx context.Context, ev *voicev1.BrainEvent) {
	if b.cfg.CommitTalk == nil {
		return
	}
	b.mu.Lock()
	pt, ok := b.pending[ev.GetTurnId()]
	if ok {
		delete(b.pending, ev.GetTurnId())
	}
	b.mu.Unlock()

	node := ev.GetNode()
	if node == "" {
		node = pt.node
	}
	userText := pt.userText
	if userText == "" {
		userText = ev.GetUserText()
	}
	if strings.TrimSpace(userText) == "" {
		return
	}
	playedText := ev.GetPlayedText()
	if playedText == "" && !ev.GetInterrupted() {
		playedText = pt.fullText
	}
	turnID := ev.GetTurnId()
	if turnID == "" {
		turnID = strconv.FormatUint(b.seq.Add(1), 10)
	}
	origin := fmt.Sprintf("voice:%s-%s", b.bootID, turnID)
	if err := b.cfg.CommitTalk(ctx, origin, node, userText, playedText, ev.GetInterrupted(), pt.usage); err != nil && b.cfg.Log != nil {
		b.cfg.Log.Warn("voice brain commit talk failed", "node", node, "turn_id", turnID, "error", err)
	}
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
	status := "rejected"
	if approved {
		status = "approved"
	}
	prompt := fmt.Sprintf("Approval for %s was %s (%s).", tool, status, outcome)
	if _, err := b.cfg.Speech.Converse(ctx, node, prompt); err != nil && b.cfg.Log != nil {
		b.cfg.Log.Warn("voice brain notifyApproval", "node", node, "error", err)
	}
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
