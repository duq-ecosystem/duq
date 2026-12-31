package brain_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/speech/speechtest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/voice/brain"
)

type fakeBrainStream struct {
	grpc.BidiStreamingClient[voicev1.BrainCommand, voicev1.BrainEvent]
	done   <-chan struct{}
	events chan *voicev1.BrainEvent
	cmds   chan *voicev1.BrainCommand
}

func (s *fakeBrainStream) Send(cmd *voicev1.BrainCommand) error {
	select {
	case <-s.done:
		return context.Canceled
	case s.cmds <- cmd:
		return nil
	}
}

func (s *fakeBrainStream) Recv() (*voicev1.BrainEvent, error) {
	select {
	case <-s.done:
		return nil, context.Canceled
	case ev, ok := <-s.events:
		if !ok {
			return nil, io.EOF
		}
		return ev, nil
	}
}

type fakeVoiceClient struct {
	voicev1.VoiceServiceClient
	mu      sync.Mutex
	streams []*fakeBrainStream
	connect chan *fakeBrainStream
	dropN   atomic.Int32
}

func newFakeVoiceClient() *fakeVoiceClient {
	return &fakeVoiceClient{connect: make(chan *fakeBrainStream, 8)}
}

func (c *fakeVoiceClient) Brain(ctx context.Context, _ ...grpc.CallOption) (grpc.BidiStreamingClient[voicev1.BrainCommand, voicev1.BrainEvent], error) {
	if c.dropN.Load() > 0 {
		c.dropN.Add(-1)
		return nil, errors.New("transient connect error")
	}
	s := &fakeBrainStream{
		done:   ctx.Done(),
		events: make(chan *voicev1.BrainEvent, 16),
		cmds:   make(chan *voicev1.BrainCommand, 16),
	}
	c.mu.Lock()
	c.streams = append(c.streams, s)
	c.mu.Unlock()
	c.connect <- s
	return s, nil
}

// Pipeline: Architecture rules document P-7 and internal ACP boundary
func TestBrainRoundtripAskAgentBargeInAndNotify(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	sp := speechtest.New()
	log := slog.New(slog.DiscardHandler)

	committed := make(chan struct{}, 1)

	var (
		mu       sync.Mutex
		enqueued []string
		commits  []struct {
			origin, node, userText, playedText string
			interrupted                        bool
			usage                              dialog.Usage
		}
	)

	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		if last == "[channel: node/kitchen, modality: voice]\n[active tasks: [telegram] build report]\ncheck calendar" && req.Tools != nil {
			res, err := req.Tools.Call(ctx, "ask_agent", json.RawMessage(`{"task":"check my calendar","status":"Checking calendar"}`))
			if err != nil || res.IsError {
				t.Fatalf("ask_agent = (%+v, %v)", res, err)
			}
		}
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "Checking now."),
			Usage:   dialog.Usage{InputTokens: 10, OutputTokens: 5},
		}, nil
	})

	b := brain.New(brain.Config{
		Voice:       vc,
		Speech:      sp,
		CheapEngine: eng,
		Snapshot: func() *agent.Snapshot {
			return &agent.Snapshot{
				System:      "You are Duq.",
				ActiveTasks: []string{"[telegram] build report"},
			}
		},
		CommitTalk: func(_ context.Context, origin, node, userText, playedText string, interrupted bool, usage dialog.Usage, _ ...dialog.Part) error {
			mu.Lock()
			defer mu.Unlock()
			commits = append(commits, struct {
				origin, node, userText, playedText string
				interrupted                        bool
				usage                              dialog.Usage
			}{origin, node, userText, playedText, interrupted, usage})
			select {
			case committed <- struct{}{}:
			default:
			}
			return nil
		},
		EnqueueTask: func(_ context.Context, id, node, text string) error {
			mu.Lock()
			defer mu.Unlock()
			enqueued = append(enqueued, id+":"+node+":"+text)
			return nil
		},
		Log: log,
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	stream := <-vc.connect
	stream.events <- &voicev1.BrainEvent{
		TurnId:   "t1",
		Node:     "kitchen",
		UserText: "check calendar",
	}

	statusCmd := <-stream.cmds
	if statusCmd.GetTurnId() != "t1" || statusCmd.GetNode() != "kitchen" || statusCmd.GetStatusText() != "Checking calendar" || statusCmd.GetText() != "" {
		t.Fatalf("status BrainCommand = %+v, want StatusText=\"Checking calendar\" and empty Text", statusCmd)
	}
	cmd := <-stream.cmds
	if cmd.GetTurnId() != "t1" || cmd.GetNode() != "kitchen" || cmd.GetText() != "Checking now." {
		t.Fatalf("BrainCommand = %+v", cmd)
	}

	// Verify ActiveTasks was included in the turn header without mutating System.
	reqs := eng.Requests()
	if len(reqs) != 1 || reqs[0].System != "You are Duq." || !slices.ContainsFunc(reqs[0].Messages, func(m dialog.Message) bool {
		return m.Text() == "[channel: node/kitchen, modality: voice]\n[active tasks: [telegram] build report]\ncheck calendar"
	}) {
		t.Fatalf("unexpected requests: %+v", reqs)
	}

	// Playback finished for delegated turn emits Working… keepalive without duplicate CommitTalk.
	stream.events <- &voicev1.BrainEvent{
		TurnId:           "t1",
		Node:             "kitchen",
		PlaybackFinished: true,
		Interrupted:      true,
		PlayedText:       "Checking",
	}

	<-committed
	holdCmd := <-stream.cmds
	if holdCmd.GetNode() != "kitchen" || holdCmd.GetStatusText() != "Working…" {
		t.Fatalf("hold BrainCommand = %+v, want StatusText=\"Working…\"", holdCmd)
	}

	mu.Lock()
	if len(enqueued) != 1 || !strings.HasPrefix(enqueued[0], "ask-") || !strings.HasSuffix(enqueued[0], "-t1-1:kitchen:check my calendar") {
		t.Fatalf("enqueued = %v, want ask-<bootID>-t1-1:kitchen:check my calendar", enqueued)
	}
	if len(commits) != 1 || commits[0].node != "kitchen" || commits[0].userText != "check calendar" ||
		commits[0].playedText != "Checking now." || commits[0].interrupted || commits[0].usage.InputTokens != 10 {
		t.Fatalf("commits = %+v", commits)
	}
	mu.Unlock()

	// Non-delegated turn still commits on PlaybackFinished with barge-in PlayedText.
	stream.events <- &voicev1.BrainEvent{TurnId: "t2", Node: "kitchen", UserText: "hello"}
	<-stream.cmds
	stream.events <- &voicev1.BrainEvent{
		TurnId:           "t2",
		Node:             "kitchen",
		PlaybackFinished: true,
		Interrupted:      true,
		PlayedText:       "Checking",
	}
	<-committed
	mu.Lock()
	if len(commits) != 2 || commits[1].playedText != "Checking" || !commits[1].interrupted {
		t.Fatalf("barge-in commits = %+v", commits)
	}
	mu.Unlock()

	// NotifyApprovalDone speaks on lastActiveNode ("kitchen").
	b.NotifyApprovalDone(ctx, "delete_note", true, "approved")
	if len(sp.Conversed) != 1 || sp.Conversed[0].Node != "kitchen" {
		t.Fatalf("Conversed = %+v", sp.Conversed)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

// Pipeline: Canceled talker speculation leaves zero events in the journal
func TestBrainCanceledSpeculationLeavesZeroCommitsAndReconnects(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	vc.dropN.Store(1)

	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var commits atomic.Int32

	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		if last == "[channel: node/laptop, modality: voice]\nfirst" {
			close(firstStarted)
			select {
			case <-ctx.Done():
				return engine.Reply{}, ctx.Err()
			case <-releaseFirst:
			}
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "second reply")}, nil
	})

	b := brain.New(brain.Config{
		Voice:       vc,
		CheapEngine: eng,
		CommitTalk: func(context.Context, string, string, string, string, bool, dialog.Usage, ...dialog.Part) error {
			commits.Add(1)
			return nil
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s1 := <-vc.connect
	s1.events <- &voicev1.BrainEvent{TurnId: "t1", Node: "laptop", UserText: "first"}
	<-firstStarted

	// Second user_text on same node cancels first speculation.
	s1.events <- &voicev1.BrainEvent{TurnId: "t2", Node: "laptop", UserText: "second"}
	cmd := <-s1.cmds
	if cmd.GetTurnId() != "t2" || cmd.GetText() != "second reply" {
		t.Fatalf("cmd = %+v, want t2", cmd)
	}
	close(releaseFirst)

	if commits.Load() != 0 {
		t.Fatalf("commits = %d, want 0 before playback_finished", commits.Load())
	}

	// Simulate stream drop and reconnect.
	close(s1.events)
	s2 := <-vc.connect
	if s2 == s1 {
		t.Fatal("expected new stream after reconnect")
	}

	// Orphan playback_finished without user text is ignored cleanly.
	s2.events <- &voicev1.BrainEvent{TurnId: "orphan", Node: "laptop", PlaybackFinished: true, PlayedText: "ignored"}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
	if commits.Load() != 0 {
		t.Fatalf("commits after orphan playback = %d, want 0", commits.Load())
	}
}

// Pipeline: Silent talker reply sends stop_mic without TTS or journal events
func TestPipelineSilentTalkerReplySendsStopMicWithoutTTSOrJournal(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	var commits atomic.Int32
	eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		if strings.Contains(last, "первый") {
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Слушаю.")}, nil
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
	})
	var seenUsers []string
	var mu sync.Mutex
	b := brain.New(brain.Config{
		Voice:       vc,
		CheapEngine: eng,
		CommitTalk: func(_ context.Context, _, _, userText, playedText string, _ bool, _ dialog.Usage, _ ...dialog.Part) error {
			mu.Lock()
			seenUsers = append(seenUsers, userText+":"+playedText)
			mu.Unlock()
			commits.Add(1)
			return nil
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect
	// 1. NO_REPLY -> stop_mic=true, Text="", zero commits.
	s.events <- &voicev1.BrainEvent{TurnId: "t1", Node: "laptop", UserText: "фоновый шум"}
	cmd := <-s.cmds
	if !cmd.GetStopMic() || cmd.GetText() != "" || cmd.GetNode() != "laptop" {
		t.Fatalf("cmd = %+v, want StopMic=true and empty Text", cmd)
	}
	if commits.Load() != 0 {
		t.Fatalf("commits after NO_REPLY = %d, want 0", commits.Load())
	}

	// 2. 0-ms barge-in carries user prefix into next utterance without placeholder commit.
	s.events <- &voicev1.BrainEvent{TurnId: "t2", Node: "laptop", UserText: "первый"}
	<-s.cmds
	s.events <- &voicev1.BrainEvent{TurnId: "t2", Node: "laptop", PlaybackFinished: true, Interrupted: true, PlayedText: ""}
	s.events <- &voicev1.BrainEvent{TurnId: "t3", Node: "laptop", UserText: "вопрос"}
	cmd3 := <-s.cmds
	if cmd3.GetText() != "Слушаю." {
		t.Fatalf("cmd3 = %+v, want Слушаю.", cmd3)
	}
	s.events <- &voicev1.BrainEvent{TurnId: "t3", Node: "laptop", PlaybackFinished: true, PlayedText: "Слушаю."}

	for commits.Load() == 0 {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		default:
			runtime.Gosched()
		}
	}
	mu.Lock()
	got := slices.Clone(seenUsers)
	mu.Unlock()
	if !slices.Equal(got, []string{"первый вопрос:Слушаю."}) {
		t.Fatalf("committed turns = %v, want [первый вопрос:Слушаю.]", got)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

// Pipeline: ActiveTasks and NotifyApprovalDone keep TalkerSystem immutable and speak in owner language
func TestPipelineActiveTasksAndNotifyApprovalDoneKeepTalkerSystemImmutableAndSpeakInOwnerLanguage(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	sp := speechtest.New()
	var failApproval atomic.Bool
	var silentApproval atomic.Bool
	eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		if strings.Contains(last, "[notice]") {
			if failApproval.Load() {
				return engine.Reply{}, errors.New("engine busy")
			}
			if silentApproval.Load() {
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
			}
			if strings.Contains(last, "[owner language: ru]") {
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Удаление заметки подтверждено и выполнено.")}, nil
			}
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Сейчас проверю.")}, nil
	})

	b := brain.New(brain.Config{
		Voice:       vc,
		Speech:      sp,
		CheapEngine: eng,
		Snapshot: func() *agent.Snapshot {
			return &agent.Snapshot{
				System:        "Full agent system",
				TalkerSystem:  "Compact talker system",
				OwnerLanguage: "ru",
				ActiveTasks:   []string{"[telegram] build report"},
			}
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect
	s.events <- &voicev1.BrainEvent{TurnId: "t1", Node: "kitchen", UserText: "что в работе?"}
	cmd := <-s.cmds
	if cmd.GetText() != "Сейчас проверю." {
		t.Fatalf("BrainCommand = %+v; want Сейчас проверю.", cmd)
	}

	b.NotifyApprovalDone(ctx, "delete_note", true, "approved")

	reqs := eng.Requests()
	if len(reqs) != 2 {
		t.Fatalf("len(reqs) = %d; want 2 (speculation + NotifyApprovalDone)", len(reqs))
	}
	for i, r := range reqs {
		if r.System != "Compact talker system" {
			t.Errorf("req[%d].System = %q; want exact TalkerSystem without concatenation", i, r.System)
		}
	}
	if last0 := reqs[0].Messages[len(reqs[0].Messages)-1].Text(); !strings.Contains(last0, "[active tasks: [telegram] build report]") {
		t.Errorf("speculation user message = %q; want [active tasks: ...] header", last0)
	}
	if len(sp.Conversed) != 1 || sp.Conversed[0].Node != "kitchen" || sp.Conversed[0].Prompt != "Удаление заметки подтверждено и выполнено." {
		t.Errorf("Conversed = %+v; want localized CheapEngine reply on kitchen", sp.Conversed)
	}

	failApproval.Store(true)
	b.NotifyApprovalDone(ctx, "delete_note", false, "rejected")
	if len(sp.Conversed) != 2 || sp.Conversed[1].Prompt != "Approval for delete_note was rejected (rejected)." {
		t.Errorf("fallback on engine error Conversed = %+v; want deterministic rejected string", sp.Conversed)
	}

	failApproval.Store(false)
	silentApproval.Store(true)
	b.NotifyApprovalDone(ctx, "delete_note", true, "approved")
	if len(sp.Conversed) != 3 || sp.Conversed[2].Prompt != "Approval for delete_note was approved (approved)." {
		t.Errorf("fallback on NO_REPLY Conversed = %+v; want deterministic approved string", sp.Conversed)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

// Pipeline: NotifyApprovalDone omits client locale tag once conversation history exists.
func TestPipelineNotifyApprovalDoneOmitsClientLocaleTagOnceConversationHistoryExists(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	sp := speechtest.New()
	eng := enginetest.New(func(_ context.Context, _ engine.Request) (engine.Reply, error) {
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Таймаут вебхука применён.")}, nil
	})

	b := brain.New(brain.Config{
		Voice:       vc,
		Speech:      sp,
		CheapEngine: eng,
		Snapshot: func() *agent.Snapshot {
			return &agent.Snapshot{
				System:        "Full agent system",
				TalkerSystem:  "Compact talker system",
				OwnerLanguage: "en",
				Messages: []dialog.Message{
					dialog.TextMessage(dialog.User, "[channel: telegram, modality: text]\nПоставь таймаут 40 мс."),
					dialog.TextMessage(dialog.Assistant, "Подтвердите карточку."),
				},
			}
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect
	s.events <- &voicev1.BrainEvent{TurnId: "t1", Node: "pc", UserText: "привет"}
	<-s.cmds

	b.NotifyApprovalDone(ctx, "apply_webhook_timeout", true, "approved")

	reqs := eng.Requests()
	if len(reqs) != 2 {
		t.Fatalf("len(reqs) = %d; want 2", len(reqs))
	}
	last := reqs[1].Messages[len(reqs[1].Messages)-1].Text()
	if strings.Contains(last, "[owner language:") {
		t.Errorf("NotifyApprovalDone message = %q; want no [owner language: ...] once conversation history exists", last)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

func TestBrainStepErrorSendsStopMicToClearHud(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	eng := enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{}, errors.New("provider timeout")
	})

	b := brain.New(brain.Config{
		Voice:       vc,
		CheapEngine: eng,
		Log:         slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect
	s.events <- &voicev1.BrainEvent{TurnId: "t-err", Node: "laptop", UserText: "зависни"}
	cmd := <-s.cmds
	if !cmd.GetStopMic() || cmd.GetTurnId() != "t-err" || cmd.GetNode() != "laptop" {
		t.Fatalf("cmd on CheapEngine error = %+v, want StopMic=true on laptop/t-err", cmd)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

func TestBrainPreservesAskAgentToolPartsInPendingAndCommitTalk(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()

	var (
		mu          sync.Mutex
		thirdMsgs   []dialog.Message
		enqueuedIDs []string
		commitLog   []struct {
			played string
			parts  []dialog.Part
		}
		stopMicCount atomic.Int32
	)
	committed := make(chan struct{}, 4)

	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		switch {
		case strings.Contains(last, "Проверь заметки") && req.Tools != nil:
			res, err := req.Tools.Call(ctx, "ask_agent", json.RawMessage(`{"task":"check notes"}`))
			if err != nil || res.IsError {
				t.Fatalf("ask_agent = (%+v, %v)", res, err)
			}
			// Calling ask_agent twice with the same TurnId must yield distinct EnqueueTask IDs.
			if res2, err := req.Tools.Call(ctx, "ask_agent", json.RawMessage(`{"task":"check notes 2"}`)); err != nil || res2.IsError {
				t.Fatalf("ask_agent 2 = (%+v, %v)", res2, err)
			}
			callPart := dialog.Part{
				Type:      dialog.ToolCall,
				ID:        "call-1",
				Name:      "ask_agent",
				Arguments: json.RawMessage(`{"task":"check notes"}`),
			}
			respPart := dialog.Part{
				Type:    dialog.ToolResponse,
				ID:      "call-1",
				Name:    "ask_agent",
				Content: res.Content,
			}
			return engine.Reply{
				Message: engine.Message(false, "", "Запустил проверку.", callPart, respPart),
				Usage:   dialog.Usage{InputTokens: 12, OutputTokens: 8},
			}, nil
		case strings.Contains(last, "Тихо проверь") && req.Tools != nil:
			res, err := req.Tools.Call(ctx, "ask_agent", json.RawMessage(`{"task":"silent check"}`))
			if err != nil || res.IsError {
				t.Fatalf("ask_agent = (%+v, %v)", res, err)
			}
			callPart := dialog.Part{
				Type:      dialog.ToolCall,
				ID:        "call-silent",
				Name:      "ask_agent",
				Arguments: json.RawMessage(`{"task":"silent check"}`),
			}
			respPart := dialog.Part{
				Type:    dialog.ToolResponse,
				ID:      "call-silent",
				Name:    "ask_agent",
				Content: res.Content,
			}
			return engine.Reply{
				Message: engine.Message(false, "", "NO_REPLY", callPart, respPart),
				Usage:   dialog.Usage{InputTokens: 5, OutputTokens: 3},
			}, nil
		case strings.Contains(last, "Давай, я жду."):
			mu.Lock()
			thirdMsgs = slices.Clone(req.Messages)
			mu.Unlock()
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Ждём результата.")}, nil
		default:
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Хорошо.")}, nil
		}
	})

	b := brain.New(brain.Config{
		Voice:       vc,
		CheapEngine: eng,
		Snapshot: func() *agent.Snapshot {
			return &agent.Snapshot{System: "You are Duq."}
		},
		EnqueueTask: func(_ context.Context, id, _, _ string) error {
			mu.Lock()
			enqueuedIDs = append(enqueuedIDs, id)
			mu.Unlock()
			return nil
		},
		CommitTalk: func(_ context.Context, _, _, _, playedText string, _ bool, _ dialog.Usage, toolParts ...dialog.Part) error {
			mu.Lock()
			commitLog = append(commitLog, struct {
				played string
				parts  []dialog.Part
			}{played: playedText, parts: slices.Clone(toolParts)})
			mu.Unlock()
			committed <- struct{}{}
			return nil
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect
	// Two in-flight pending turns (t1 with ask_agent without status, t2 regular) before t3.
	s.events <- &voicev1.BrainEvent{TurnId: "t1", Node: "laptop", UserText: "Проверь заметки"}
	cmdT1 := <-s.cmds
	if cmdT1.GetStatusText() != "" || cmdT1.GetText() != "Запустил проверку." {
		t.Fatalf("t1 cmd = %+v, want spoken text without raw-task StatusText", cmdT1)
	}
	s.events <- &voicev1.BrainEvent{TurnId: "t2", Node: "laptop", UserText: "Ещё секунду"}
	<-s.cmds

	// Third utterance must see t2 in pendingMessages; t1 was already committed with its ask_agent ToolCall.
	s.events <- &voicev1.BrainEvent{TurnId: "t3", Node: "laptop", UserText: "Давай, я жду."}
	<-s.cmds

	mu.Lock()
	sawToolInCommit := len(commitLog) >= 1 && slices.ContainsFunc(commitLog[0].parts, func(p dialog.Part) bool {
		return p.Type == dialog.ToolCall && p.Name == "ask_agent"
	})
	sawT2InPending := slices.ContainsFunc(thirdMsgs, func(m dialog.Message) bool {
		return strings.Contains(m.Text(), "Ещё секунду")
	})
	distinctIDs := len(enqueuedIDs) >= 2 && enqueuedIDs[0] != enqueuedIDs[1]
	mu.Unlock()
	if !sawToolInCommit {
		t.Fatalf("t1 commit did not preserve ask_agent ToolCall: %+v", commitLog)
	}
	if !sawT2InPending {
		t.Fatalf("third turn did not see in-flight pending t2: %+v", thirdMsgs)
	}
	if !distinctIDs {
		t.Fatalf("expected distinct EnqueueTask IDs for repeated calls on same turn: %v", enqueuedIDs)
	}

	// PlaybackFinished for already-committed delegated t1 emits Working… without duplicate CommitTalk.
	s.events <- &voicev1.BrainEvent{TurnId: "t1", Node: "laptop", PlaybackFinished: true, Interrupted: true, PlayedText: ""}
	if hold := <-s.cmds; hold.GetStatusText() != "Working…" {
		t.Fatalf("hold = %+v, want Working…", hold)
	}
	<-committed

	// Silent NO_REPLY ask_agent turn without status commits toolParts immediately and emits Working….
	s.events <- &voicev1.BrainEvent{TurnId: "t4", Node: "laptop", UserText: "Тихо проверь"}
	<-committed
	if hold := <-s.cmds; hold.GetStopMic() || hold.GetStatusText() != "Working…" {
		t.Fatalf("silent ask_agent cmd = %+v, want Working… without StopMic", hold)
	}

	mu.Lock()
	gotCommits := slices.Clone(commitLog)
	mu.Unlock()
	if stopMicCount.Load() != 0 {
		t.Fatalf("silent ask_agent sent StopMic unexpectedly")
	}
	if len(gotCommits) != 2 || gotCommits[0].played != "Запустил проверку." || gotCommits[1].played != "" || len(gotCommits[0].parts) != 2 || len(gotCommits[1].parts) != 2 {
		t.Fatalf("commitLog = %+v, want 2 tool-part commits", gotCommits)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

// Pipeline: Disconnected Brain stream clears uncommitted pending turns
func TestPipelineDisconnectedBrainStreamClearsUncommittedPendingTurns(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()

	var (
		mu          sync.Mutex
		secondTurnM []dialog.Message
	)
	eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		if strings.HasSuffix(last, "после реконнекта") {
			mu.Lock()
			secondTurnM = slices.Clone(req.Messages)
			mu.Unlock()
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Принято.")}, nil
	})

	b := brain.New(brain.Config{
		Voice:       vc,
		CheapEngine: eng,
		CommitTalk: func(context.Context, string, string, string, string, bool, dialog.Usage, ...dialog.Part) error {
			return nil
		},
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	// Stream 1: turn t-stale produces a BrainCommand, then stream drops before playback_finished.
	s1 := <-vc.connect
	s1.events <- &voicev1.BrainEvent{TurnId: "t-stale", Node: "laptop", UserText: "призрачный ход"}
	if cmd := <-s1.cmds; cmd.GetText() != "Принято." {
		t.Fatalf("s1 cmd = %+v", cmd)
	}
	close(s1.events)

	// Stream 2: Brain reconnects via cenkalti/backoff/v5; stale turn must not appear in request messages.
	s2 := <-vc.connect
	s2.events <- &voicev1.BrainEvent{TurnId: "t-fresh", Node: "laptop", UserText: "после реконнекта"}
	if cmd := <-s2.cmds; cmd.GetText() != "Принято." {
		t.Fatalf("s2 cmd = %+v", cmd)
	}

	mu.Lock()
	gotMsgs := slices.Clone(secondTurnM)
	mu.Unlock()
	if len(gotMsgs) != 1 || strings.Contains(gotMsgs[0].Text(), "призрачный ход") {
		t.Fatalf("expected stale pending turn cleared on stream disconnect, got messages: %+v", gotMsgs)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

// Pipeline: Hang up silences active playback, cancels server synthesis, and suppresses background Converse.
func TestPipelineHangUpSilencesPlaybackCancelsSpeculationAndSuppressesBackgroundConverse(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	sp := speechtest.New()
	inStep := make(chan struct{}, 1)
	stepCanceled := make(chan struct{}, 1)
	var allowReply atomic.Bool

	eng := enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		if allowReply.Load() {
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Готов.")}, nil
		}
		select {
		case inStep <- struct{}{}:
		default:
		}
		<-ctx.Done()
		select {
		case stepCanceled <- struct{}{}:
		default:
		}
		return engine.Reply{}, ctx.Err()
	})

	hungUpCh := make(chan string, 2)
	resumedCh := make(chan string, 2)
	errCh := make(chan string, 2)

	b := brain.New(brain.Config{
		Voice:       vc,
		Speech:      sp,
		CheapEngine: eng,
		OnHangUp:    func(n string) { hungUpCh <- n },
		OnResume:    func(n string) { resumedCh <- n },
		OnNodeError: func(_ context.Context, n, msg string) { errCh <- n + ":" + msg },
		Log:         slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect
	s.events <- &voicev1.BrainEvent{Node: "phone", ClientError: "AudioTrack underrun"}
	if got := <-errCh; got != "phone:AudioTrack underrun" {
		t.Fatalf("OnNodeError = %q", got)
	}

	s.events <- &voicev1.BrainEvent{TurnId: "t-hang", Node: "phone", UserText: "длинный запрос"}
	if got := <-resumedCh; got != "phone" {
		t.Fatalf("OnResume = %q, want phone", got)
	}
	<-inStep

	s.events <- &voicev1.BrainEvent{HangUp: true}
	s.events <- &voicev1.BrainEvent{Node: "phone", HangUp: true}
	<-stepCanceled
	if got := <-hungUpCh; got != "phone" {
		t.Fatalf("OnHangUp = %q, want phone", got)
	}

	b.NotifyApprovalDone(ctx, "bash", true, "ok")
	if len(sp.Conversed) != 0 {
		t.Fatalf("expected zero Converse on hung-up node, got %+v", sp.Conversed)
	}

	allowReply.Store(true)
	s.events <- &voicev1.BrainEvent{TurnId: "t-next", Node: "phone", UserText: "новый звонок"}
	if got := <-resumedCh; got != "phone" {
		t.Fatalf("second OnResume = %q", got)
	}
	if cmd := <-s.cmds; cmd.GetText() != "Готов." {
		t.Fatalf("cmd = %+v", cmd)
	}
	s.events <- &voicev1.BrainEvent{Node: "phone", HangUp: true}
	<-hungUpCh

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

// Pipeline: Brain fits CheapEngine context by trimming oldest history turns while preserving current utterance
func TestPipelineBrainFitsCheapEngineContextByTrimmingOldestHistoryTurns(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	sp := speechtest.New()

	var (
		mu      sync.Mutex
		gotReqs []engine.Request
		maxLen  int
	)
	reqSize := func(req engine.Request) int {
		n := len(req.Summary)
		for _, m := range req.Messages {
			n += len(m.Text())
		}
		return n
	}

	eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		mu.Lock()
		gotReqs = append(gotReqs, req)
		mu.Unlock()
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Париж.")}, nil
	})

	snapPtr := &atomic.Pointer[agent.Snapshot]{}
	b := brain.New(brain.Config{
		Voice:       vc,
		Speech:      sp,
		CheapEngine: eng,
		Fits: func(req engine.Request) bool {
			mu.Lock()
			lim := maxLen
			mu.Unlock()
			return reqSize(req) <= lim
		},
		Snapshot: func() *agent.Snapshot { return snapPtr.Load() },
		CommitTalk: func(context.Context, string, string, string, string, bool, dialog.Usage, ...dialog.Part) error {
			return nil
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect

	turn1User := dialog.TextMessage(dialog.User, strings.Repeat("A", 120))
	turn1Asst := dialog.TextMessage(dialog.Assistant, strings.Repeat("B", 120))
	turn2User := dialog.TextMessage(dialog.User, strings.Repeat("C", 120))
	turn2Asst := dialog.TextMessage(dialog.Assistant, strings.Repeat("D", 120))
	turn3User := dialog.TextMessage(dialog.User, "короткий вопрос")
	turn3Asst := dialog.TextMessage(dialog.Assistant, "короткий ответ")
	snapPtr.Store(&agent.Snapshot{
		TalkerSystem: "sys",
		Summary:      "краткая сводка",
		Messages:     []dialog.Message{turn1User, turn1Asst, turn2User, turn2Asst, turn3User, turn3Asst},
	})

	// Case 1: Fits holds for full history -> nothing dropped.
	mu.Lock()
	maxLen = 10_000
	mu.Unlock()
	s.events <- &voicev1.BrainEvent{TurnId: "t-full", Node: "laptop", UserText: "столица Франции?"}
	if cmd := <-s.cmds; cmd.GetText() != "Париж." {
		t.Fatalf("t-full cmd = %+v", cmd)
	}
	s.events <- &voicev1.BrainEvent{TurnId: "t-full", Node: "laptop", PlaybackFinished: true, PlayedText: "Париж."}

	// Case 2: Dropping turn 1+2 fits while preserving Summary + turn 3 (starting on dialog.User) + current utterance.
	mu.Lock()
	maxLen = 180
	mu.Unlock()
	s.events <- &voicev1.BrainEvent{TurnId: "t-trim", Node: "laptop", UserText: "столица Франции?"}
	if cmd := <-s.cmds; cmd.GetText() != "Париж." {
		t.Fatalf("t-trim cmd = %+v", cmd)
	}

	// Case 3: Huge Summary alone exceeds Fits -> Summary cleared, current utterance still preserved intact.
	snapPtr.Store(&agent.Snapshot{
		TalkerSystem: "sys",
		Summary:      strings.Repeat("S", 500),
		Messages:     []dialog.Message{turn3User, turn3Asst},
	})
	mu.Lock()
	maxLen = 100
	mu.Unlock()
	b.NotifyApprovalDone(ctx, "bash", true, "ok")

	mu.Lock()
	reqs := slices.Clone(gotReqs)
	mu.Unlock()
	if len(reqs) != 3 {
		t.Fatalf("got %d requests, want 3", len(reqs))
	}
	if len(reqs[0].Messages) != 7 {
		t.Fatalf("case 1 messages len = %d, want 7", len(reqs[0].Messages))
	}
	if reqs[1].Summary != "краткая сводка" || len(reqs[1].Messages) != 3 || reqs[1].Messages[0].Role != dialog.User || reqs[1].Messages[0].Text() != "короткий вопрос" || !strings.Contains(reqs[1].Messages[2].Text(), "столица Франции?") {
		t.Fatalf("case 2 unexpected trimmed request: summary=%q msgs=%+v", reqs[1].Summary, reqs[1].Messages)
	}
	if reqs[2].Summary != "" || len(reqs[2].Messages) != 1 || !strings.Contains(reqs[2].Messages[0].Text(), "Approval for bash") {
		t.Fatalf("case 3 unexpected fallback request: summary=%q msgs=%+v", reqs[2].Summary, reqs[2].Messages)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

// Pipeline: Talker commits talk turn before ask_agent enqueues background task
func TestPipelineTalkerCommitsTalkBeforeAskAgentEnqueuesTask(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	var (
		mu    sync.Mutex
		order []string
	)
	done := make(chan struct{})

	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		res, err := req.Tools.Call(ctx, "ask_agent", json.RawMessage(`{"task":"check weather"}`))
		if err != nil || res.IsError {
			t.Fatalf("ask_agent = (%+v, %v)", res, err)
		}
		mu.Lock()
		order = append(order, "tool_returned:"+res.Content)
		mu.Unlock()
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Проверяю погоду.")}, nil
	})

	b := brain.New(brain.Config{
		Voice:       vc,
		CheapEngine: eng,
		Snapshot: func() *agent.Snapshot {
			return &agent.Snapshot{
				System:         "sys",
				TalkerMessages: []dialog.Message{dialog.TextMessage(dialog.User, "prev"), dialog.TextMessage(dialog.Assistant, "ok")},
			}
		},
		CommitTalk: func(_ context.Context, _, _, _, _ string, _ bool, _ dialog.Usage, _ ...dialog.Part) error {
			mu.Lock()
			order = append(order, "commit_talk")
			mu.Unlock()
			return nil
		},
		EnqueueTask: func(_ context.Context, _, _, _ string) error {
			mu.Lock()
			order = append(order, "enqueue_task")
			mu.Unlock()
			close(done)
			return nil
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect
	s.events <- &voicev1.BrainEvent{TurnId: "t1", Node: "kitchen", UserText: "Какая погода?"}
	<-done
	cmd := <-s.cmds
	if cmd.GetText() != "Проверяю погоду." {
		t.Fatalf("cmd = %+v", cmd)
	}

	mu.Lock()
	got := slices.Clone(order)
	mu.Unlock()
	want := []string{"tool_returned:delegated", "commit_talk", "enqueue_task"}
	if !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

func TestBrainEndCallToolSetsEndCallOnBrainCommand(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		res, err := req.Tools.Call(ctx, "end_call", json.RawMessage(`{}`))
		if err != nil || res.IsError {
			t.Fatalf("end_call = (%+v, %v)", res, err)
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "До встречи!")}, nil
	})
	b := brain.New(brain.Config{
		Voice:       vc,
		CheapEngine: eng,
		Snapshot:    func() *agent.Snapshot { return &agent.Snapshot{System: "sys"} },
		Log:         slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect
	s.events <- &voicev1.BrainEvent{TurnId: "t1", Node: "phone", UserText: "Пока"}
	cmd := <-s.cmds
	if cmd.GetText() != "До встречи!" || !cmd.GetEndCall() {
		t.Fatalf("cmd = %+v, want Text=\"До встречи!\" and EndCall=true", cmd)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

type notifyingSpeech struct {
	*speechtest.Memory
	ch chan string
}

func (n notifyingSpeech) Converse(ctx context.Context, node, prompt string) (bool, error) {
	ok, err := n.Memory.Converse(ctx, node, prompt)
	n.ch <- node + ":" + prompt
	return ok, err
}

// Pipeline: Uninterrupted end_call suppresses post-call voice speech without reopening Working lease
func TestPipelineUninterruptedEndCallSuppressesPostCallVoiceSpeech(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	conversedCh := make(chan string, 8)
	sp := notifyingSpeech{Memory: speechtest.New(), ch: conversedCh}

	uiStarted := make(chan struct{}, 4)
	releaseUI := [3]chan struct{}{make(chan struct{}), make(chan struct{}), make(chan struct{})}
	var uiIdx atomic.Int32
	commitCh := make(chan string, 16)
	hungUpCh := make(chan string, 8)
	resumedCh := make(chan string, 8)

	uiTaskTool := &tools.Tool{
		Name: "ui_task",
		Call: func(ctx context.Context, _ json.RawMessage) (tools.Result, error) {
			idx := uiIdx.Add(1) - 1
			uiStarted <- struct{}{}
			select {
			case <-releaseUI[idx]:
				return tools.Result{Content: "summary: Готово, вкладку закрыл."}, nil
			case <-ctx.Done():
				return tools.Result{}, ctx.Err()
			}
		},
	}

	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		switch {
		case strings.Contains(last, "закрой и пока"):
			if _, err := req.Tools.Call(ctx, "ui_task", json.RawMessage(`{"goal":"Close browser tab","domain":"browser"}`)); err != nil {
				t.Fatalf("ui_task = %v", err)
			}
			if _, err := req.Tools.Call(ctx, "end_call", json.RawMessage(`{}`)); err != nil {
				t.Fatalf("end_call = %v", err)
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Закрываю, пока!")}, nil
		case strings.Contains(last, "тихо положи трубку"):
			if _, err := req.Tools.Call(ctx, "end_call", json.RawMessage(`{}`)); err != nil {
				t.Fatalf("end_call = %v", err)
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
		case strings.Contains(last, "прерванное прощание"):
			if _, err := req.Tools.Call(ctx, "ui_task", json.RawMessage(`{"goal":"Keep working","domain":"browser"}`)); err != nil {
				t.Fatalf("ui_task = %v", err)
			}
			if _, err := req.Tools.Call(ctx, "end_call", json.RawMessage(`{}`)); err != nil {
				t.Fatalf("end_call = %v", err)
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "До скорого!")}, nil
		default:
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Снова на связи.")}, nil
		}
	})

	b := brain.New(brain.Config{
		Voice:       vc,
		Speech:      sp,
		CheapEngine: eng,
		UITask:      uiTaskTool,
		Snapshot:    func() *agent.Snapshot { return &agent.Snapshot{System: "sys"} },
		CommitTalk: func(_ context.Context, _, node, userText, playedText string, _ bool, _ dialog.Usage, _ ...dialog.Part) error {
			commitCh <- node + "|" + userText + "|" + playedText
			return nil
		},
		OnHangUp: func(node string) { hungUpCh <- node },
		OnResume: func(node string) { resumedCh <- node },
		Log:      slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect

	// 1. Uninterrupted end_call with in-flight ui_task: emits EndCall=true, on PlaybackFinished calls OnHangUp,
	// does NOT send Working..., and suppresses late ui_task Speech.Converse + NotifyApprovalDone.
	s.events <- &voicev1.BrainEvent{TurnId: "t-end1", Node: "pc", UserText: "закрой и пока"}
	<-resumedCh
	<-uiStarted
	<-commitCh // delegated turn commit
	cmd1 := <-s.cmds
	if !cmd1.GetEndCall() || cmd1.GetText() != "Закрываю, пока!" {
		t.Fatalf("cmd1 = %+v, want EndCall=true and farewell", cmd1)
	}
	s.events <- &voicev1.BrainEvent{TurnId: "t-end1", Node: "pc", PlaybackFinished: true, Interrupted: false, PlayedText: "Закрываю, пока!"}
	if got := <-hungUpCh; got != "pc" {
		t.Fatalf("OnHangUp = %q, want pc", got)
	}

	// Late ui_task completes after end_call: commits to journal, but Speech.Converse MUST be suppressed!
	close(releaseUI[0])
	if uiCommit := <-commitCh; !strings.Contains(uiCommit, "Готово, вкладку закрыл.") {
		t.Fatalf("uiCommit = %q, want ui_task commit", uiCommit)
	}
	b.NotifyApprovalDone(ctx, "bash", true, "suppressed-after-farewell")
	select {
	case extraCmd := <-s.cmds:
		t.Fatalf("unexpected BrainCommand after uninterrupted end_call (must not send Working...): %+v", extraCmd)
	default:
	}

	// 2. Interrupted end_call farewell: user barged in, so call is NOT ended, Working... IS sent, and ui_task speaks!
	s.events <- &voicev1.BrainEvent{TurnId: "t-int", Node: "pc", UserText: "прерванное прощание"}
	if got := <-resumedCh; got != "pc" {
		t.Fatalf("OnResume = %q, want pc", got)
	}
	<-uiStarted
	<-commitCh
	cmdInt := <-s.cmds
	if !cmdInt.GetEndCall() {
		t.Fatalf("cmdInt = %+v, want EndCall=true", cmdInt)
	}
	s.events <- &voicev1.BrainEvent{TurnId: "t-int", Node: "pc", PlaybackFinished: true, Interrupted: true, PlayedText: "До"}
	holdCmd := <-s.cmds
	if holdCmd.GetStatusText() != "Working…" {
		t.Fatalf("interrupted end_call should keep Working... lease alive, got %+v", holdCmd)
	}
	select {
	case h := <-hungUpCh:
		t.Fatalf("unexpected OnHangUp on interrupted end_call: %q", h)
	default:
	}
	close(releaseUI[1])
	<-commitCh
	if got := <-conversedCh; got != "pc:Готово, вкладку закрыл." {
		t.Fatalf("interrupted end_call Converse = %q, want pc:Готово, вкладку закрыл.", got)
	}

	// 3. Silent end_call (NO_REPLY + end_call): calls OnHangUp immediately, sends EndCall=true, and suppresses speech.
	s.events <- &voicev1.BrainEvent{TurnId: "t-silent-end", Node: "pc", UserText: "тихо положи трубку"}
	<-resumedCh
	silentEndCmd := <-s.cmds
	if !silentEndCmd.GetEndCall() || silentEndCmd.GetText() != "" {
		t.Fatalf("silent end_call cmd = %+v, want EndCall=true and empty Text", silentEndCmd)
	}
	if got := <-hungUpCh; got != "pc" {
		t.Fatalf("OnHangUp after silent end_call = %q, want pc", got)
	}
	b.NotifyApprovalDone(ctx, "bash", true, "suppressed-after-silent-end")

	// 4. Next user voice utterance clears suppression so NotifyApprovalDone speaks again.
	s.events <- &voicev1.BrainEvent{TurnId: "t-back", Node: "pc", UserText: "снова тут"}
	<-resumedCh
	if cmdBack := <-s.cmds; cmdBack.GetText() != "Снова на связи." {
		t.Fatalf("cmdBack = %+v", cmdBack)
	}
	s.events <- &voicev1.BrainEvent{TurnId: "t-back", Node: "pc", PlaybackFinished: true, PlayedText: "Снова на связи."}
	<-commitCh
	b.NotifyApprovalDone(ctx, "bash", true, "resumed-ok")
	if got := <-conversedCh; got != "pc:Снова на связи." {
		t.Fatalf("resumed NotifyApprovalDone Converse = %q, want pc:Снова на связи.", got)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
	if len(sp.Conversed) != 2 {
		t.Fatalf("Speech.Converse = %+v, want 2 total calls and zero post-end_call speech", sp.Conversed)
	}
}

func TestBrainOnConnectRunsOnInitialAndReconnect(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	var connects atomic.Int32
	connected := make(chan struct{}, 4)

	b := brain.New(brain.Config{
		Voice: vc,
		OnConnect: func(context.Context) {
			connects.Add(1)
			connected <- struct{}{}
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s1 := <-vc.connect
	<-connected
	if got := connects.Load(); got != 1 {
		t.Fatalf("connects after initial stream = %d, want 1", got)
	}

	// Simulate stream disconnect / duq-voice restart.
	close(s1.events)
	<-vc.connect
	<-connected
	if got := connects.Load(); got != 2 {
		t.Fatalf("connects after reconnect = %d, want 2", got)
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}
}

// Pipeline: Voice brain executes direct ui_task in parallel with spoken acknowledgement and announces outcome
func TestPipelineVoiceBrainExecutesDirectUITaskInParallelWithSpokenAcknowledgementAndAnnouncesOutcome(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()
	sp := speechtest.New()

	uiStarted := make(chan json.RawMessage, 3)
	releases := [3]chan struct{}{make(chan struct{}), make(chan struct{}), make(chan struct{})}
	var uiCallIdx atomic.Int32
	uiCanceled := make(chan struct{}, 2)
	commitCh := make(chan string, 8)
	var enqueued atomic.Int32

	uiTaskTool := &tools.Tool{
		Name: "ui_task",
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			idx := uiCallIdx.Add(1) - 1
			uiStarted <- raw
			select {
			case <-releases[idx]:
				return tools.Result{
					Content: "status=completed domain=screen target=laptop steps_used=3/12 vision=false\nsummary: Сто сорок четыре умножить на двадцать пять — три тысячи шестьсот. Калькулятор закрыл.",
				}, nil
			case <-ctx.Done():
				select {
				case uiCanceled <- struct{}{}:
				default:
				}
				return tools.Result{}, ctx.Err()
			}
		},
	}

	var seenSessions []string
	var seenMsgCounts []int
	var mu sync.Mutex

	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		mu.Lock()
		seenSessions = append(seenSessions, req.Session)
		seenMsgCounts = append(seenMsgCounts, len(req.Messages))
		mu.Unlock()
		last := req.Messages[len(req.Messages)-1].Text()
		switch {
		case strings.Contains(last, "слышишь меня"):
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, "Да, слышу отлично."),
				Session: "warm-talker-1",
			}, nil
		case strings.Contains(last, "проверка связи"):
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, "На связи."),
				Session: "warm-talker-1",
			}, nil
		case strings.Contains(last, "144 на 25") && req.Tools != nil:
			res, err := req.Tools.Call(ctx, "ui_task", json.RawMessage(`{
				"goal":"Compute 144 * 25 in calculator",
				"domain":"screen",
				"status":"Считаю в калькуляторе"
			}`))
			if err != nil || res.IsError {
				t.Fatalf("ui_task = (%+v, %v)", res, err)
			}
			// Speculative parallel launch: UITask starts BEFORE Talker Pass 2 returns its spoken acknowledgement!
			rawUI := <-uiStarted
			uiStarted <- rawUI
			return engine.Reply{
				Message: dialog.TextMessage(dialog.Assistant, "Считаю в калькуляторе."),
				Session: "warm-talker-1",
			}, nil
		case strings.Contains(last, "отмени до ответа") && req.Tools != nil:
			if _, callErr := req.Tools.Call(ctx, "ui_task", json.RawMessage(`{
				"goal":"Speculative UI before step error",
				"domain":"screen"
			}`)); callErr != nil {
				t.Fatalf("ui_task = %v", callErr)
			}
			<-uiStarted
			return engine.Reply{}, errors.New("simulated talker pass-2 failure")
		default:
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Ок.")}, nil
		}
	})

	longHistory := make([]dialog.Message, 0, 20)
	for i := range 10 {
		longHistory = append(longHistory,
			dialog.TextMessage(dialog.User, "u-"+string(rune('a'+i))),
			dialog.TextMessage(dialog.Assistant, "a-"+string(rune('a'+i))),
		)
	}

	b := brain.New(brain.Config{
		Voice:       vc,
		Speech:      sp,
		CheapEngine: eng,
		UITask:      uiTaskTool,
		Snapshot: func() *agent.Snapshot {
			return &agent.Snapshot{
				TalkerSystem:   "Talker system.",
				Summary:        "<conversation_summary>\nsum\n</conversation_summary>",
				TalkerMessages: longHistory,
			}
		},
		CommitTalk: func(_ context.Context, _, node, userText, playedText string, _ bool, _ dialog.Usage, _ ...dialog.Part) error {
			commitCh <- node + "|" + userText + "|" + playedText
			return nil
		},
		EnqueueTask: func(context.Context, string, string, string) error {
			enqueued.Add(1)
			return nil
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect

	// 1. Sliding window cap (20 messages trimmed to 8 + 1 current = 9) and warm session reuse on back-to-back turns.
	s.events <- &voicev1.BrainEvent{TurnId: "t-hi1", Node: "laptop", UserText: "слышишь меня?"}
	if cmd := <-s.cmds; cmd.GetText() != "Да, слышу отлично." {
		t.Fatalf("t-hi1 cmd = %+v", cmd)
	}
	s.events <- &voicev1.BrainEvent{TurnId: "t-hi2", Node: "laptop", UserText: "проверка связи"}
	if cmd := <-s.cmds; cmd.GetText() != "На связи." {
		t.Fatalf("t-hi2 cmd = %+v", cmd)
	}

	// 2. Direct ui_task execution: Brain emits StatusText + spoken acknowledgement BEFORE UITask finishes, without calling EnqueueTask.
	s.events <- &voicev1.BrainEvent{TurnId: "t-calc", Node: "laptop", UserText: "посчитай 144 на 25 в калькуляторе"}
	stCmd := <-s.cmds
	if stCmd.GetStatusText() != "Считаю в калькуляторе" {
		t.Fatalf("status cmd = %+v, want Считаю в калькуляторе", stCmd)
	}
	ackCmd := <-s.cmds
	if ackCmd.GetText() != "Считаю в калькуляторе." {
		t.Fatalf("ack cmd = %+v, want immediate spoken acknowledgement while ui_task runs", ackCmd)
	}
	rawUI := <-uiStarted
	var gotUIArgs struct {
		Goal   string `json:"goal"`
		Domain string `json:"domain"`
		Target string `json:"target"`
	}
	if err := json.Unmarshal(rawUI, &gotUIArgs); err != nil {
		t.Fatal(err)
	}
	if gotUIArgs.Target != "laptop" || gotUIArgs.Domain != "screen" || !strings.Contains(gotUIArgs.Goal, "Compute 144 * 25 in calculator") {
		t.Fatalf("ui_task args = %+v; want target defaulted to speaking node laptop", gotUIArgs)
	}
	if enqueued.Load() != 0 {
		t.Fatalf("EnqueueTask called %d times, want 0 for direct ui_task", enqueued.Load())
	}

	if firstCommit := <-commitCh; !strings.Contains(firstCommit, "Считаю в калькуляторе.") {
		t.Fatalf("first CommitTalk = %q, want acknowledgement commit", firstCommit)
	}
	close(releases[0])
	if secondCommit := <-commitCh; !strings.Contains(secondCommit, "три тысячи шестьсот") {
		t.Fatalf("second CommitTalk = %q, want completed ui_task outcome commit", secondCommit)
	}

	// 3. Hang-up aborts an in-flight direct ui_task immediately.
	s.events <- &voicev1.BrainEvent{TurnId: "t-calc2", Node: "laptop", UserText: "посчитай 144 на 25"}
	<-s.cmds
	<-s.cmds
	<-uiStarted
	s.events <- &voicev1.BrainEvent{Node: "laptop", HangUp: true}
	<-uiCanceled

	// 4. Uncommitted speculation error aborts speculative ui_task without CommitTalk or Converse.
	s.events <- &voicev1.BrainEvent{TurnId: "t-abort", Node: "laptop", UserText: "отмени до ответа"}
	if stopCmd := <-s.cmds; !stopCmd.GetStopMic() {
		t.Fatalf("t-abort cmd = %+v, want StopMic", stopCmd)
	}
	<-uiCanceled

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}

	if len(sp.Conversed) != 1 || sp.Conversed[0].Node != "laptop" || !strings.Contains(sp.Conversed[0].Prompt, "три тысячи шестьсот") {
		t.Fatalf("Speech.Converse = %+v, want 1 spoken answer on laptop", sp.Conversed)
	}
	mu.Lock()
	gotCounts := slices.Clone(seenMsgCounts)
	gotSessions := slices.Clone(seenSessions)
	mu.Unlock()
	if gotCounts[0] != 21 {
		t.Fatalf("first turn message count = %d, want 21 (20 full history + 1 current)", gotCounts[0])
	}
	if len(gotSessions) < 2 || gotSessions[0] != "" || gotSessions[1] != "warm-talker-1" {
		t.Fatalf("seenSessions = %v, want [\"\", \"warm-talker-1\", ...]", gotSessions)
	}
}

// Pipeline: Voice brain aligns history trimming to 20-message cache chunks and executes read-only journal inline
func TestPipelineVoiceBrainAlignsHistoryTrimmingToCacheChunksAndExecutesJournalInline(t *testing.T) {
	t.Parallel()
	vc := newFakeVoiceClient()

	var (
		mu           sync.Mutex
		histMsgs     []dialog.Message
		seenFirst    []string
		seenCounts   []int
		journalCalls atomic.Int32
		enqueued     atomic.Int32
		commits      []string
		commitCh     = make(chan string, 8)
	)
	for i := range 82 {
		histMsgs = append(histMsgs,
			dialog.TextMessage(dialog.User, fmt.Sprintf("u-%03d", i)),
			dialog.TextMessage(dialog.Assistant, fmt.Sprintf("a-%03d", i)),
		)
	} // 164 messages (> 160 maxTalkerHistoryMessages -> excess 4 -> chunk drop 20 -> starts at u-010, len 144)

	journalTool := &tools.Tool{
		Name:         "journal",
		Description:  "Read journal turns.",
		InputSchema:  json.RawMessage(`{"type":"object","properties":{"turn":{"type":"integer"}}}`),
		Consequences: true, // Brain must force Consequences=false and Bounded=true on read-only Journal.
		Call: func(_ context.Context, _ json.RawMessage) (tools.Result, error) {
			journalCalls.Add(1)
			return tools.Result{Content: `{"turns":[{"turn":9620,"input":"Тестируем перебивание, расскажи длинную историю"}]}`}, nil
		},
	}

	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		mu.Lock()
		seenFirst = append(seenFirst, req.Messages[0].Text())
		seenCounts = append(seenCounts, len(req.Messages))
		mu.Unlock()
		last := req.Messages[len(req.Messages)-1].Text()
		if strings.Contains(last, "на чём мы остановились") && req.Tools != nil {
			list, err := req.Tools.List(ctx)
			if err != nil {
				t.Fatalf("Tools.List = %v", err)
			}
			idx := slices.IndexFunc(list, func(tl tools.Tool) bool { return tl.Name == "journal" })
			if idx < 0 || !list[idx].Bounded || list[idx].Consequences {
				t.Fatalf("journal tool in talkerTools = %+v; want present with Bounded=true, Consequences=false", list)
			}
			res, err := req.Tools.Call(ctx, "journal", json.RawMessage(`{"turn":9620}`))
			if err != nil || res.IsError {
				t.Fatalf("journal call = (%+v, %v)", res, err)
			}
			parts := dialog.ToolCalled("j-1", "journal", json.RawMessage(`{"turn":9620}`), res.Content, false)
			return engine.Reply{
				Message: engine.Message(false, "", "Мы тестировали перебивание на истории про сисадмина.", parts...),
				Session: "warm-journal-1",
			}, nil
		}
		return engine.Reply{
			Message: dialog.TextMessage(dialog.Assistant, "Продолжаем тест."),
			Session: "warm-journal-1",
		}, nil
	})

	b := brain.New(brain.Config{
		Voice:       vc,
		CheapEngine: eng,
		Journal:     journalTool,
		Snapshot: func() *agent.Snapshot {
			mu.Lock()
			cloned := slices.Clone(histMsgs)
			mu.Unlock()
			return &agent.Snapshot{
				TalkerSystem:   "Talker system.",
				Summary:        "<conversation_summary>\nsum\n</conversation_summary>",
				TalkerMessages: cloned,
			}
		},
		CommitTalk: func(_ context.Context, _, node, userText, playedText string, _ bool, _ dialog.Usage, toolParts ...dialog.Part) error {
			mu.Lock()
			commits = append(commits, fmt.Sprintf("%s|%s|%s|tools=%d", node, userText, playedText, len(toolParts)))
			histMsgs = append(histMsgs,
				dialog.TextMessage(dialog.User, userText),
				dialog.TextMessage(dialog.Assistant, playedText),
			)
			mu.Unlock()
			commitCh <- playedText
			return nil
		},
		EnqueueTask: func(context.Context, string, string, string) error {
			enqueued.Add(1)
			return nil
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()

	s := <-vc.connect
	// Turn 1: 164 messages -> trimmed on 20-message chunk to 144 + 1 current = 145, starting at u-010; journal runs inline!
	s.events <- &voicev1.BrainEvent{TurnId: "t-j1", Node: "laptop", UserText: "на чём мы остановились?"}
	cmd1 := <-s.cmds
	if cmd1.GetText() != "Мы тестировали перебивание на истории про сисадмина." {
		t.Fatalf("cmd1 = %+v", cmd1)
	}
	s.events <- &voicev1.BrainEvent{TurnId: "t-j1", Node: "laptop", PlaybackFinished: true, PlayedText: cmd1.GetText()}
	<-commitCh

	// Turn 2: history grew to 166 messages -> excess 6 -> STILL drops 20 (starts at exact same u-010, len 146 + 1 = 147)!
	s.events <- &voicev1.BrainEvent{TurnId: "t-j2", Node: "laptop", UserText: "отлично, идём дальше"}
	cmd2 := <-s.cmds
	if cmd2.GetText() != "Продолжаем тест." {
		t.Fatalf("cmd2 = %+v", cmd2)
	}
	s.events <- &voicev1.BrainEvent{TurnId: "t-j2", Node: "laptop", PlaybackFinished: true, PlayedText: cmd2.GetText()}
	<-commitCh

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}

	if journalCalls.Load() != 1 || enqueued.Load() != 0 {
		t.Fatalf("journalCalls=%d enqueued=%d; want 1 inline journal call and 0 EnqueueTask calls", journalCalls.Load(), enqueued.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(seenFirst, []string{"u-010", "u-010"}) {
		t.Fatalf("seenFirst = %v, want identical chunk-aligned prefix [u-010 u-010]", seenFirst)
	}
	if !slices.Equal(seenCounts, []int{145, 147}) {
		t.Fatalf("seenCounts = %v, want [145 147]", seenCounts)
	}
	if len(commits) != 2 || !strings.HasSuffix(commits[0], "tools=2") {
		t.Fatalf("commits = %v, want 2 playback commits with journal toolParts on first", commits)
	}
}

func TestBrainTelemetryHooksTraceContinuityDurationsAndUsage(t *testing.T) {
	t.Parallel()
	type traceKey struct{}
	type taskKey struct{}

	now := time.Date(2026, 12, 31, 6, 40, 0, 0, time.UTC)
	var clockMu sync.Mutex
	clock := now
	advance := func(d time.Duration) {
		clockMu.Lock()
		clock = clock.Add(d)
		clockMu.Unlock()
	}
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return clock
	}

	type commitRec struct {
		origin    string
		node      string
		userText  string
		played    string
		interrupt bool
		dur       time.Duration
		usage     dialog.Usage
	}
	type turnStartRec struct {
		node   string
		turnID string
		tp     string
		err    error
	}
	type voiceEvRec struct {
		node   string
		turnID string
		tp     string
		count  int
	}

	var (
		mu         sync.Mutex
		stepTasks  []string
		starts     []turnStartRec
		voiceEvs   []voiceEvRec
		commits    []commitRec
		commitChan = make(chan commitRec, 8)
		turnSeq    atomic.Int64
	)

	var stepIdx atomic.Int32
	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		tk, ok := ctx.Value(taskKey{}).(string)
		if !ok {
			tk = ""
		}
		mu.Lock()
		stepTasks = append(stepTasks, tk)
		mu.Unlock()
		idx := stepIdx.Add(1)
		switch idx {
		case 1:
			// Normal talk turn: advance clock 250ms before reply.
			advance(250 * time.Millisecond)
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Привет.")}, nil
		case 2:
			// Silent turn (NO_REPLY): still tagged task="talk".
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
		case 3:
			// Direct ui_task turn: call ui_task, then speak ack.
			advance(120 * time.Millisecond)
			if len(req.Messages) == 0 || req.Tools == nil {
				return engine.Reply{}, errors.New("missing tools")
			}
			res, err := req.Tools.Call(ctx, "ui_task", json.RawMessage(`{"goal":"Check window","domain":"screen"}`))
			if err != nil || res.IsError {
				return engine.Reply{}, fmt.Errorf("ui_task tool err: %+v %w", res, err)
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Проверяю.")}, nil
		case 4:
			// Failing talk step -> finishTurn receives error.
			return engine.Reply{}, errors.New("provider boom")
		case 5:
			// Barge-in step canceled while blocked.
			<-ctx.Done()
			return engine.Reply{}, ctx.Err()
		default:
			// Approval announcement step.
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Готово.")}, nil
		}
	})

	releaseUI := make(chan struct{})
	uiTaskTool := &tools.Tool{
		Name:        "ui_task",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Call: func(context.Context, json.RawMessage) (tools.Result, error) {
			<-releaseUI
			advance(400 * time.Millisecond)
			return tools.Result{Content: "status: completed\nsummary: Окно открыто."}, nil
		},
	}

	vc := newFakeVoiceClient()
	sp := speechtest.New()
	b := brain.New(brain.Config{
		Voice:       vc,
		Speech:      sp,
		CheapEngine: eng,
		UITask:      uiTaskTool,
		Now:         nowFn,
		CommitTalkDuration: func(_ context.Context, origin, node, userText, played string, interrupt bool, dur time.Duration, usage dialog.Usage, _ ...dialog.Part) error {
			rec := commitRec{origin: origin, node: node, userText: userText, played: played, interrupt: interrupt, dur: dur, usage: usage}
			mu.Lock()
			commits = append(commits, rec)
			mu.Unlock()
			commitChan <- rec
			return nil
		},
		TagTask: func(ctx context.Context, task string) context.Context {
			return context.WithValue(ctx, taskKey{}, task)
		},
		StartVoiceTurn: func(ctx context.Context, node, turnID, tp string) (context.Context, func(error)) {
			if tp == "" {
				tp = fmt.Sprintf("00-gen%029d-0000000000000001-01", turnSeq.Add(1))
			}
			turnCtx := context.WithValue(ctx, traceKey{}, tp)
			recIdx := 0
			mu.Lock()
			recIdx = len(starts)
			starts = append(starts, turnStartRec{node: node, turnID: turnID, tp: tp})
			mu.Unlock()
			return turnCtx, func(err error) {
				mu.Lock()
				starts[recIdx].err = err
				mu.Unlock()
			}
		},
		Traceparent: func(ctx context.Context) string {
			tp, ok := ctx.Value(traceKey{}).(string)
			if !ok {
				return ""
			}
			return tp
		},
		RecordVoiceEvents: func(ctx context.Context, node, turnID string, events []*voicev1.TelemetryEvent) {
			tp, ok := ctx.Value(traceKey{}).(string)
			if !ok {
				tp = ""
			}
			mu.Lock()
			voiceEvs = append(voiceEvs, voiceEvRec{node: node, turnID: turnID, tp: tp, count: len(events)})
			mu.Unlock()
		},
		Log: slog.New(slog.DiscardHandler),
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- b.Run(ctx) }()
	s := <-vc.connect

	// 1. User text with empty incoming traceparent generates one, stored for playback_finished (even without ev.Traceparent).
	s.events <- &voicev1.BrainEvent{
		TurnId:          "t1",
		Node:            "laptop",
		UserText:        "привет",
		TelemetryEvents: []*voicev1.TelemetryEvent{{Name: "stt", DurationMs: 90, Ok: true}},
	}
	cmd1 := <-s.cmds
	if cmd1.GetText() != "Привет." || cmd1.GetTraceparent() == "" {
		t.Fatalf("cmd1 = %+v, want text + generated traceparent", cmd1)
	}
	advance(100 * time.Millisecond)
	s.events <- &voicev1.BrainEvent{
		TurnId:           "t1",
		Node:             "laptop",
		PlaybackFinished: true,
		PlayedText:       "Привет.",
		TelemetryEvents:  []*voicev1.TelemetryEvent{{Name: "playback", DurationMs: 100, Ok: true}},
	}
	c1 := <-commitChan
	if c1.dur != 350*time.Millisecond {
		t.Fatalf("t1 CommitTalkDuration = %v, want 350ms", c1.dur)
	}

	// 2. Silent turn (NO_REPLY).
	s.events <- &voicev1.BrainEvent{TurnId: "t2", Node: "laptop", UserText: "шум", Traceparent: "00-11111111111111111111111111111111-2222222222222222-01"}
	cmd2 := <-s.cmds
	if !cmd2.GetStopMic() || cmd2.GetTraceparent() != "00-11111111111111111111111111111111-2222222222222222-01" {
		t.Fatalf("cmd2 = %+v, want StopMic + incoming traceparent", cmd2)
	}

	// 3. Direct ui_task turn: ack commit duration == 120ms, ui_task commit duration == 400ms and UsageUnavailable.
	s.events <- &voicev1.BrainEvent{TurnId: "t3", Node: "laptop", UserText: "открой окно"}
	<-s.cmds
	ackCommit := <-commitChan
	close(releaseUI)
	uiCommit := <-commitChan
	if ackCommit.dur != 120*time.Millisecond {
		t.Fatalf("t3 ack dur = %v, want 120ms", ackCommit.dur)
	}
	if uiCommit.dur != 400*time.Millisecond || uiCommit.usage.UsageState != dialog.UsageUnavailable {
		t.Fatalf("t3 ui_task commit = %+v, want dur=400ms UsageState=unavailable", uiCommit)
	}

	// 4. Failing talk step forwards error to finishTurn.
	s.events <- &voicev1.BrainEvent{TurnId: "t4", Node: "laptop", UserText: "сломайся"}
	if cmd4 := <-s.cmds; !cmd4.GetStopMic() {
		t.Fatalf("cmd4 = %+v, want StopMic", cmd4)
	}

	// 5. Barge-in cancels in-flight speculation; hang_up still records telemetry events.
	s.events <- &voicev1.BrainEvent{TurnId: "t5", Node: "laptop", UserText: "долгий вопрос"}
	waitForStep := func(want int32) {
		deadline := time.Now().Add(2 * time.Second)
		for stepIdx.Load() < want && time.Now().Before(deadline) {
			runtime.Gosched()
		}
	}
	waitForStep(5)
	// 6. Approval notice step tagged "approval_notice" while laptop is still active and unsuppressed.
	b.NotifyApprovalDone(t.Context(), "bash", true, "ok")

	s.events <- &voicev1.BrainEvent{
		TurnId:          "t5",
		Node:            "laptop",
		HangUp:          true,
		TelemetryEvents: []*voicev1.TelemetryEvent{{Name: "hangup", DurationMs: 5, Ok: true}},
	}

	cancel()
	if err := <-runDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	wantTasks := []string{"talk", "talk", "talk", "talk", "talk", "approval_notice"}
	if !slices.Equal(stepTasks, wantTasks) {
		t.Fatalf("stepTasks = %v, want %v", stepTasks, wantTasks)
	}
	// Verify playback_finished for t1 continued cmd1's generated traceparent.
	var sawT1PB, sawHangUp, sawT4Err, sawT5Canceled bool
	for _, ev := range voiceEvs {
		if ev.turnID == "t1" && ev.count == 1 && ev.tp == cmd1.GetTraceparent() {
			sawT1PB = true
		}
		if ev.turnID == "t5" && ev.count == 1 {
			sawHangUp = true
		}
	}
	for _, st := range starts {
		if st.turnID == "t4" && st.err != nil && strings.Contains(st.err.Error(), "provider boom") {
			sawT4Err = true
		}
		if st.turnID == "t5" && errors.Is(st.err, context.Canceled) {
			sawT5Canceled = true
		}
	}
	if !sawT1PB || !sawHangUp || !sawT4Err || !sawT5Canceled {
		t.Fatalf("flags: t1PB=%v hangUp=%v t4Err=%v t5Canceled=%v voiceEvs=%+v starts=%+v", sawT1PB, sawHangUp, sawT4Err, sawT5Canceled, voiceEvs, starts)
	}
	if len(commits) != 3 {
		t.Fatalf("commits len = %d, want 3", len(commits))
	}
}
