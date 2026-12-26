package brain_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/speech/speechtest"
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
			res, err := req.Tools.Call(ctx, "ask_agent", json.RawMessage(`{"task":"check my calendar"}`))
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
		CommitTalk: func(_ context.Context, origin, node, userText, playedText string, interrupted bool, usage dialog.Usage) error {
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
	if statusCmd.GetTurnId() != "t1" || statusCmd.GetNode() != "kitchen" || statusCmd.GetStatusText() == "" || statusCmd.GetText() != "" {
		t.Fatalf("status BrainCommand = %+v, want StatusText set and empty Text", statusCmd)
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

	// Playback finished with barge-in.
	stream.events <- &voicev1.BrainEvent{
		TurnId:           "t1",
		Node:             "kitchen",
		PlaybackFinished: true,
		Interrupted:      true,
		PlayedText:       "Checking",
	}

	<-committed

	mu.Lock()
	if len(enqueued) != 1 || enqueued[0] != "t1:kitchen:check my calendar" {
		t.Fatalf("enqueued = %v", enqueued)
	}
	if len(commits) != 1 || commits[0].node != "kitchen" || commits[0].userText != "check calendar" ||
		commits[0].playedText != "Checking" || !commits[0].interrupted || commits[0].usage.InputTokens != 10 {
		t.Fatalf("commits = %+v", commits)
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
		CommitTalk: func(context.Context, string, string, string, string, bool, dialog.Usage) error {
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
		CommitTalk: func(_ context.Context, _, _, userText, playedText string, _ bool, _ dialog.Usage) error {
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
