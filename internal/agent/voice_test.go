package agent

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
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/speech/speechtest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

func runtimeGosched() { runtime.Gosched() }

type voiceCapableChannel struct {
	*channeltest.Channel
	mu        sync.Mutex
	sentVoice [][]byte
	drafts    int
}

func (v *voiceCapableChannel) Draft(_ context.Context, _ string, _ int64, _ channel.Draft) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.drafts++
}

func (v *voiceCapableChannel) SendVoice(_ context.Context, _ string, oggBytes []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.sentVoice = append(v.sentVoice, append([]byte(nil), oggBytes...))
	return nil
}

// Pipeline: Telegram voice note records modality=voice in input.received
// Pipeline: Inbound Telegram voice message is transcribed and answered by voice
func TestAgentTelegramVoiceNoteAndReply(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	ch := &voiceCapableChannel{Channel: channeltest.New("telegram")}
	sp := speechtest.New()
	sp.TranscribeText = "сколько времени"
	sp.SynthesizeAudio = []byte("OggS-answer")

	var seenPrompt string
	eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		if len(req.Messages) > 0 {
			seenPrompt = req.Messages[len(req.Messages)-1].Text()
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Сейчас полдень.")}, nil
	})

	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     eng,
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{ch},
		Speech:         sp,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := a.started.intake.accept(t.Context(), ch, channel.Inbound{
		ID:      "v1",
		Sender:  "42",
		Address: "42",
		Voice:   &channel.VoiceAttachment{Audio: []byte("ogg-in"), MimeType: "audio/ogg"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.turns.advance(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(sp.Transcribed) != 1 {
		t.Fatalf("Transcribe calls = %d, want 1", len(sp.Transcribed))
	}
	wantTag := "[channel: telegram, modality: voice, reply_modes: text,voice]\nсколько времени"
	if seenPrompt != wantTag {
		t.Fatalf("model saw %q, want %q", seenPrompt, wantTag)
	}
	ch.mu.Lock()
	defer ch.mu.Unlock()
	if len(ch.sentVoice) != 1 || string(ch.sentVoice[0]) != "OggS-answer" {
		t.Fatalf("sentVoice = %q, want [OggS-answer]", ch.sentVoice)
	}
	if ch.drafts != 0 {
		t.Fatalf("Draft calls on voice-modality turn = %d, want 0", ch.drafts)
	}

	events, err := j.Read(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var foundInput bool
	for _, ev := range events {
		if ev.Type == string(inputReceived) {
			var d inputData
			if err := json.Unmarshal(ev.Data, &d); err != nil {
				t.Fatal(err)
			}
			if d.Modality == "voice" && d.Message.Text() == "сколько времени" {
				foundInput = true
			}
		}
	}
	if !foundInput {
		t.Fatal("expected input.received with modality=voice and transcribed text")
	}
}

// Pipeline: Talker turn preserves pending Telegram approval card
// Pipeline: Committed talker reply appends atomic kind=talk batch with played_text
func TestCommitTalkPreservesPendingApprovalsAndUpdatesSnapshot(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	ch := channeltest.New("telegram")
	eng := enginetest.New(func(context.Context, engine.Request) (engine.Reply, error) {
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok")}, nil
	})

	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     eng,
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{ch},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	// Simulate an open approval in state.
	a.ledger.approvals = append(a.ledger.approvals, &openApproval{
		approvalRequestedData: approvalRequestedData{ID: "4-1", Tool: "run", Channel: "telegram", Address: "42"},
	})

	if err := a.CommitTalk(t.Context(), "voice:talk-1", "kitchen", "Привет", "Хорошо, посмотрю.", false, dialog.Usage{}); err != nil {
		t.Fatalf("CommitTalk() error = %v", err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatalf("refresh() error = %v", err)
	}
	if len(a.ledger.pending()) != 1 || a.ledger.pending()[0].ID != "4-1" {
		t.Fatalf("pending approvals = %+v, want 4-1 preserved", a.ledger.pending())
	}
	snap := a.Snapshot()
	if snap == nil || !slices.ContainsFunc(snap.Messages, func(m dialog.Message) bool {
		return strings.Contains(m.Text(), "Хорошо, посмотрю.")
	}) {
		t.Fatalf("Snapshot() missing committed talk reply: %+v", snap)
	}
	events, err := j.Read(t.Context(), 0)
	if err != nil && !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if len(events) != 5 {
		t.Fatalf("journal events count = %d, want 5", len(events))
	}
	types := make([]string, 0, len(events))
	for _, ev := range events {
		types = append(types, ev.Type)
	}
	wantTypes := []string{"input.received", "turn.started", "model.replied", "turn.finished", "answer.delivered"}
	if !slices.Equal(types, wantTypes) {
		t.Fatalf("event types = %v, want %v", types, wantTypes)
	}
	_ = journal.Event{}
}

type failingVoiceChannel struct {
	*channeltest.Channel
	err error
}

func (f *failingVoiceChannel) SendVoice(context.Context, string, []byte) error { return f.err }

func TestAgentVoiceEdgeCasesAndReplyMode(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	ch := &failingVoiceChannel{Channel: channeltest.New("telegram"), err: errors.New("send-voice-fail")}
	sp := speechtest.New()
	eng := enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		speech.SetReplyMode(ctx, "voice")
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Голосовой ответ")}, nil
	})
	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     eng,
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{ch},
		Speech:         sp,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	// Empty transcript falls back to tellOnlyText.
	sp.TranscribeText = "   "
	if err := a.started.intake.accept(t.Context(), ch, channel.Inbound{
		ID:      "v-empty",
		Sender:  "42",
		Address: "42",
		Voice:   &channel.VoiceAttachment{Audio: []byte("ogg"), MimeType: "audio/ogg"},
	}); err != nil {
		t.Fatalf("accept(empty transcript) error = %v", err)
	}

	// Transcribe error propagates.
	sp.TranscribeErr = errors.New("stt-fail")
	if err := a.started.intake.accept(t.Context(), ch, channel.Inbound{
		ID:      "v-err",
		Sender:  "42",
		Address: "42",
		Voice:   &channel.VoiceAttachment{Audio: []byte("ogg"), MimeType: "audio/ogg"},
	}); err == nil {
		t.Fatal("accept(stt-fail) expected error")
	}

	// Text turn with SetReplyMode("voice") exercises deliverVoice -> SendVoice error -> sendFailed.
	if err := a.started.intake.accept(t.Context(), ch, channel.Inbound{
		ID:      "t-voice",
		Sender:  "42",
		Address: "42",
		Text:    "ответь голосом",
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.turns.advance(t.Context()); err != nil {
		t.Fatalf("advance(SendVoice error) = %v", err)
	}

	// Synthesize error also hits deliverVoice -> sendFailed.
	sp.SynthesizeErr = errors.New("tts-fail")
	if err := a.started.intake.accept(t.Context(), ch, channel.Inbound{
		ID:      "t-tts-err",
		Sender:  "42",
		Address: "42",
		Text:    "ещё раз",
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.turns.advance(t.Context()); err != nil {
		t.Fatalf("advance(Synthesize error) = %v", err)
	}
}

// Pipeline: Node channel runs without channel_accounts or secrets
// Pipeline: Talk turn invalidates stale Default engine session
// Pipeline: Concurrent talk turn preserves completion-time chronology and safe compaction
func TestUnifiedSessionChronologyCompactionAndNodeChannel(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	tg := &voiceCapableChannel{Channel: channeltest.New("telegram")}
	nodeCh := channeltest.New("node")
	sp := speechtest.New()
	sp.TranscribeText = "voice note"
	sp.SynthesizeAudio = []byte("ogg-voice")

	inFlightStarted := make(chan struct{})
	releaseInFlight := make(chan struct{})
	mem := toolstest.New()
	mem.Add(tools.Tool{
		Name:         "deploy_app",
		Description:  "Deploy",
		Consequences: true,
		InputSchema:  json.RawMessage(`{"type":"object"}`),
	}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: "ok"}, nil
	})

	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1].Text()
		switch {
		case strings.HasSuffix(last, "tg-1"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ans-tg-1"), Session: "s1"}, nil
		case strings.HasSuffix(last, "voice note"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ans-tg-voice"), Session: "s2"}, nil
		case strings.HasSuffix(last, "tg-long"):
			close(inFlightStarted)
			<-releaseInFlight
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ans-tg-long"), Session: "s-stale"}, nil
		case strings.HasSuffix(last, "after-talk"):
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ans-after-talk"), Session: "s3"}, nil
		case strings.HasSuffix(last, "run deploy"):
			if _, err := req.Tools.Call(ctx, "deploy_app", json.RawMessage(`{}`)); err != nil {
				return engine.Reply{}, err
			}
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "need approval on telegram")}, nil
		case last == compaction:
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "compacted")}, nil
		default:
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok")}, nil
		}
	})

	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     eng,
		EngineName: "native",
		Gate:       approval.NewGate(mem),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      1,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{tg, nodeCh},
		Speech:         sp,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runDone := make(chan error, 1)
	go func() { runDone <- a.Run(ctx) }()

	// 1. Telegram text -> 2. Telegram voice.
	if err := tg.Hand(channel.Inbound{ID: "m1", Sender: "42", Address: "42", Text: "tg-1"}); err != nil {
		t.Fatal(err)
	}
	if err := tg.Hand(channel.Inbound{ID: "m2", Sender: "42", Address: "42", Voice: &channel.VoiceAttachment{Audio: []byte("ogg"), MimeType: "audio/ogg"}}); err != nil {
		t.Fatal(err)
	}

	// 3. Start tg-long (Default) and commit talk while tg-long is in flight.
	longDone := make(chan error, 1)
	go func() {
		longDone <- tg.Hand(channel.Inbound{ID: "m3", Sender: "42", Address: "42", Text: "tg-long"})
	}()
	<-inFlightStarted
	if err := a.CommitTalk(ctx, "voice:talk-99", "laptop", "laptop-talk", "laptop-reply", false, dialog.Usage{}); err != nil {
		t.Fatal(err)
	}
	close(releaseInFlight)
	if err := <-longDone; err != nil {
		t.Fatal(err)
	}
	for !slices.ContainsFunc(tg.Calls(), func(c string) bool { return strings.Contains(c, "ans-tg-long") }) {
		select {
		case <-ctx.Done():
			t.Fatal("timeout waiting for ans-tg-long")
		default:
			runtimeGosched()
		}
	}

	// 4. Next Default turn must have Session == "" (invalidated by CommitTalk) and see laptop-reply before tg-long.
	if err := tg.Hand(channel.Inbound{ID: "m4", Sender: "42", Address: "42", Text: "after-talk"}); err != nil {
		t.Fatal(err)
	}
	for !slices.ContainsFunc(tg.Calls(), func(c string) bool { return strings.Contains(c, "ans-after-talk") }) {
		select {
		case <-ctx.Done():
			t.Fatal("timeout waiting for ans-after-talk")
		default:
			runtimeGosched()
		}
	}
	// 5. Node channel message (no channel_accounts row) triggers approval card on telegram and answer on node.
	if err := nodeCh.Hand(channel.Inbound{ID: "n1", Sender: "owner", Address: "laptop", Text: "run deploy"}); err != nil {
		t.Fatal(err)
	}

	// Wait until nodeCh receives its answer.
	for !slices.ContainsFunc(nodeCh.Calls(), func(c string) bool { return strings.Contains(c, "need approval on telegram") }) {
		select {
		case <-ctx.Done():
			t.Fatal("timeout waiting for nodeCh answer")
		default:
			runtimeGosched()
		}
	}
	cancel()
	if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	reqs := eng.Requests()
	var afterTalkReq *engine.Request
	var nodeReq *engine.Request
	for i := range reqs {
		last := reqs[i].Messages[len(reqs[i].Messages)-1].Text()
		if strings.HasSuffix(last, "after-talk") {
			afterTalkReq = &reqs[i]
		}
		if strings.HasSuffix(last, "run deploy") {
			nodeReq = &reqs[i]
		}
	}
	if afterTalkReq == nil || afterTalkReq.Session != "" {
		t.Fatalf("after-talk request = %+v, want Session == \"\" (invalidated)", afterTalkReq)
	}
	// Chronological order: laptop-talk -> laptop-reply -> tg-long -> ans-tg-long -> after-talk.
	texts := make([]string, 0, len(afterTalkReq.Messages))
	for _, m := range afterTalkReq.Messages {
		texts = append(texts, m.Text())
	}
	idxTalk := slices.Index(texts, "[channel: node/laptop, modality: voice]\nlaptop-talk")
	idxLong := slices.Index(texts, "[channel: telegram, modality: text]\ntg-long")
	if idxTalk < 0 || idxLong < 0 || idxTalk >= idxLong {
		t.Fatalf("expected talk before tg-long in completion order, got %q", texts)
	}
	if nodeReq == nil || nodeReq.Messages[len(nodeReq.Messages)-1].Text() != "[channel: node/laptop, modality: voice]\nrun deploy" {
		t.Fatalf("nodeReq = %+v", nodeReq)
	}
	// Approval card went to telegram, answer went to node.
	if !slices.ContainsFunc(tg.Calls(), func(c string) bool { return strings.Contains(c, "deploy_app") }) {
		t.Fatalf("telegram calls = %q, want approval card for deploy_app", tg.Calls())
	}
	if !slices.Contains(nodeCh.Calls(), "send laptop: need approval on telegram") {
		t.Fatalf("nodeCh calls = %q, want send laptop: need approval on telegram", nodeCh.Calls())
	}

	// Verify compact through talkTurn removes talkTurn and earlier, keeping tg-long!
	var talkSeq int64
	events, err := j.Read(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range events {
		if ev.Origin == "voice:talk-99" {
			talkSeq = ev.Seq
			break
		}
	}
	if talkSeq == 0 {
		t.Fatal("missing voice:talk-99 event")
	}
	if err := a.ledger.compact(nil, compactedData{Summary: "sum", Through: talkSeq}); err != nil {
		t.Fatal(err)
	}
	mainCtx := a.ledger.mainThread().context
	if !slices.ContainsFunc(mainCtx, func(e entry) bool { return strings.Contains(e.message.Text(), "tg-long") }) {
		t.Fatalf("tg-long was dropped by compact(through=%d): %+v", talkSeq, mainCtx)
	}
	if slices.ContainsFunc(mainCtx, func(e entry) bool { return strings.Contains(e.message.Text(), "laptop-talk") }) {
		t.Fatalf("laptop-talk was not compacted: %+v", mainCtx)
	}
}

func TestAgentSpeechSendAudioInTurn(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	ch := &voiceCapableChannel{Channel: channeltest.New("telegram")}
	eng := enginetest.New(func(ctx context.Context, _ engine.Request) (engine.Reply, error) {
		if err := speech.SendAudio(ctx, []byte("direct-ogg")); err != nil {
			return engine.Reply{}, err
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Sent audio.")}, nil
	})
	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     eng,
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{ch},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.intake.accept(t.Context(), ch, channel.Inbound{ID: "t1", Sender: "42", Address: "42", Text: "say hi"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.turns.advance(t.Context()); err != nil {
		t.Fatal(err)
	}
	ch.mu.Lock()
	defer ch.mu.Unlock()
	if len(ch.sentVoice) != 1 || string(ch.sentVoice[0]) != "direct-ogg" {
		t.Fatalf("sentVoice = %q, want [direct-ogg]", ch.sentVoice)
	}
}

// Pipeline: CommitTalk updates Snapshot while a Default turn is blocked
func TestCommitTalkUpdatesSnapshotDuringRunningDefaultTurn(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	ch := channeltest.New("telegram")

	var once sync.Once
	entered := make(chan struct{})
	release := make(chan struct{})
	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if len(req.Messages) == 0 || !strings.Contains(req.Messages[len(req.Messages)-1].Text(), "long task") {
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "greeted")}, nil
		}
		once.Do(func() { close(entered) })
		select {
		case <-release:
		case <-ctx.Done():
			return engine.Reply{}, ctx.Err()
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "done")}, nil
	})

	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     eng,
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{ch},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runErr := make(chan error, 1)
	go func() { runErr <- a.Run(ctx) }()
	for ch.Posted() == 0 {
		runtimeGosched()
	}

	if err := ch.Hand(channel.Inbound{ID: "m1", Sender: "42", Address: "42", Text: "long task"}); err != nil {
		t.Fatal(err)
	}
	<-entered

	if err := a.CommitTalk(ctx, "voice:live-1", "laptop", "какой цвет?", "Синий.", false, dialog.Usage{}); err != nil {
		t.Fatal(err)
	}
	snap := a.Snapshot()
	if snap == nil ||
		!slices.ContainsFunc(snap.Messages, func(m dialog.Message) bool { return strings.Contains(m.Text(), "какой цвет?") }) ||
		!slices.ContainsFunc(snap.Messages, func(m dialog.Message) bool { return strings.Contains(m.Text(), "Синий.") }) {
		t.Fatalf("Snapshot() during running Default turn missing talk turn: %+v", snap)
	}

	close(release)
	for ch.Posted() < 2 {
		runtimeGosched()
	}
	// Trigger a post-refresh fold (wake) and verify messages remain present without duplication.
	a.ledger.signalWake()
	for len(a.Snapshot().Messages) == 0 {
		runtimeGosched()
	}
	// After refresh, messages must remain present without duplication.
	snapAfter := a.Snapshot()
	var count int
	for _, m := range snapAfter.Messages {
		if m.Text() == "Синий." {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("post-refresh talk reply count = %d, want 1", count)
	}

	cancel()
	if err := <-runErr; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

// Pipeline: CommitTalk does not stop joining on a running Telegram turn
func TestCommitTalkDoesNotBreakJoiningOnRunningTurn(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	ch := channeltest.New("telegram")

	var once sync.Once
	entered := make(chan struct{})
	joined := make(chan string, 1)
	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if len(req.Messages) == 0 || !strings.Contains(req.Messages[len(req.Messages)-1].Text(), "first") {
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "greeted")}, nil
		}
		once.Do(func() { close(entered) })
		select {
		case msg := <-req.Joining:
			joined <- msg.Text()
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "joined"), Joined: 1}, nil
		case <-ctx.Done():
			return engine.Reply{}, ctx.Err()
		}
	})

	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     eng,
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{ch},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	runErr := make(chan error, 1)
	go func() { runErr <- a.Run(ctx) }()
	for ch.Posted() == 0 {
		runtimeGosched()
	}

	if err := ch.Hand(channel.Inbound{ID: "tg-1", Sender: "42", Address: "42", Text: "first"}); err != nil {
		t.Fatal(err)
	}
	<-entered

	// CommitTalk wakes ledger.wake while joining is listening; joining must NOT abort.
	if err := a.CommitTalk(ctx, "voice:join-1", "laptop", "talk", "ok", false, dialog.Usage{}); err != nil {
		t.Fatal(err)
	}
	// Give joining goroutine a chance to process the wake signal before delivering tg-2.
	for range 100 {
		runtimeGosched()
	}

	if err := ch.Hand(channel.Inbound{ID: "tg-2", Sender: "42", Address: "42", Text: "follow-up"}); err != nil {
		t.Fatal(err)
	}
	got := <-joined
	if !strings.Contains(got, "follow-up") {
		t.Fatalf("joined message = %q, want follow-up", got)
	}
	for ch.Posted() < 2 {
		runtimeGosched()
	}

	cancel()
	if err := <-runErr; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
}

func TestCommitTalkSkipsEmptyTextWithoutPlaceholders(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     enginetest.New(enginetest.Answer("ok")),
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{channeltest.New("telegram")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.CommitTalk(t.Context(), "voice:empty-1", "laptop", "стой", "", true, dialog.Usage{}); err != nil {
		t.Fatal(err)
	}
	if err := a.CommitTalk(t.Context(), "voice:empty-2", "laptop", "проверь", "  ", false, dialog.Usage{}); err != nil {
		t.Fatal(err)
	}
	if evs, err := j.Read(t.Context(), 0); err != nil || len(evs) != 0 {
		t.Fatalf("journal events = (%d, %v), want 0 events", len(evs), err)
	}
}

// Pipeline: Agent turn metadata includes node title and description
func TestPipelineAgentTurnMetadataIncludesNodeTitleAndDescription(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     enginetest.New(enginetest.Answer("ok")),
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{channeltest.New("telegram")},
		NodeLabel: func(name string) string {
			if name == "laptop" {
				return "Ноутбук — Рабочий ноутбук"
			}
			return ""
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.CommitTalk(t.Context(), "voice:label-1", "laptop", "Привет", "Привет!", false, dialog.Usage{}); err != nil {
		t.Fatal(err)
	}
	snap := a.Snapshot()
	if snap == nil || !slices.ContainsFunc(snap.Messages, func(m dialog.Message) bool {
		return strings.Contains(m.Text(), "[channel: node/laptop (Ноутбук — Рабочий ноутбук), modality: voice]")
	}) {
		t.Fatalf("Snapshot() = %+v, want enriched node label", snap)
	}
}

func TestCommitTalkPreservesToolPartsAndQueuedActiveTasks(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     enginetest.New(enginetest.Answer("ok")),
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{channeltest.New("telegram")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	// Unstarted queued task (started=false, finished=false, answered=false) must appear in ActiveTasks.
	if err := a.ledger.put(t.Context(), "node:laptop-q1", inputData{
		Kind:    kindMessage,
		Channel: "node",
		Address: "laptop",
		User:    "owner",
		Message: dialog.TextMessage(dialog.User, "check vault notes"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	a.ledger.publishSnapshot(nil)
	snap := a.Snapshot()
	if snap == nil || !slices.ContainsFunc(snap.ActiveTasks, func(s string) bool {
		return strings.Contains(s, "check vault notes")
	}) {
		t.Fatalf("ActiveTasks = %+v, want queued unstarted task", snap)
	}

	// CommitTalk with toolParts (even with empty playedText) persists ToolCall + ToolResponse in Snapshot.
	callPart := dialog.Part{Type: dialog.ToolCall, ID: "c1", Name: "ask_agent", Arguments: json.RawMessage(`{"task":"check vault notes"}`)}
	respPart := dialog.Part{Type: dialog.ToolResponse, ID: "c1", Name: "ask_agent", Content: "Task queued."}
	if err := a.CommitTalk(t.Context(), "voice:tool-only-1", "laptop", "Проверь заметки", "", false, dialog.Usage{}, callPart, respPart); err != nil {
		t.Fatal(err)
	}
	snap = a.Snapshot()
	hasToolCall := slices.ContainsFunc(snap.Messages, func(m dialog.Message) bool {
		return slices.ContainsFunc(m.Parts, func(p dialog.Part) bool {
			return p.Type == dialog.ToolCall && p.Name == "ask_agent"
		})
	})
	if !hasToolCall {
		t.Fatalf("Snapshot().Messages missing ToolCall part: %+v", snap.Messages)
	}
}

func TestDelegatedNodeTaskUsesKindTaskPreservesApprovalsAndFormatsBackgroundLookup(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	nodeCh := channeltest.New("node")
	var (
		mu       sync.Mutex
		seenUser string
	)
	eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		mu.Lock()
		seenUser = req.Messages[len(req.Messages)-1].Text()
		mu.Unlock()
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Репозиторий в порядке.")}, nil
	})

	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     eng,
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{channeltest.New("telegram"), nodeCh},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Simulate an open approval that must NOT be closed by a delegated voice lookup.
	a.ledger.approvals = append(a.ledger.approvals, &openApproval{
		approvalRequestedData: approvalRequestedData{ID: "4-1", Tool: "run", Channel: "telegram", Address: "42"},
	})

	if err := a.started.intake.accept(t.Context(), nodeCh, channel.Inbound{
		ID:        "ask-boot-t1-1",
		Sender:    "owner",
		Address:   "laptop",
		Text:      "check Cipher Sync on GitHub",
		Modality:  "voice",
		Delegated: true,
	}); err != nil {
		t.Fatal(err)
	}

	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.turns.advance(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(a.ledger.pending()) != 1 || a.ledger.pending()[0].ID != "4-1" {
		t.Fatalf("pending approvals = %+v, want 4-1 preserved", a.ledger.pending())
	}
	mu.Lock()
	gotUser := seenUser
	mu.Unlock()
	wantUser := "[channel: node/laptop, modality: voice]\n[background lookup]\ncheck Cipher Sync on GitHub"
	if gotUser != wantUser {
		t.Fatalf("seen user = %q, want %q", gotUser, wantUser)
	}
	turns, err := j.Turns(t.Context(), journal.Query{Limit: 5})
	if err != nil || len(turns) == 0 {
		t.Fatalf("Turns() = (%v, %v)", turns, err)
	}
	sum := SummarizeTurn(turns[0])
	if sum.Kind != "task" || sum.Outcome != "answered" {
		t.Fatalf("SummarizeTurn = %+v, want Kind=task Outcome=answered", sum)
	}
}

func TestTalkerMessagesCapAndFoldedTalksRaceAndActiveNodeTasks(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     enginetest.Scripted(enginetest.Script{}),
		EngineName: "stub",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{channeltest.New("telegram")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	// 1. Add 32 talk turns, a signal turn, and a withheld trigger turn, then compact.
	var lastSeq int64
	for i := range 32 {
		origin := fmt.Sprintf("voice:talk-%02d", i)
		callPart := dialog.Part{Type: dialog.ToolCall, ID: "c", Name: "ask_agent", Arguments: json.RawMessage(`{}`)}
		if err := a.CommitTalk(t.Context(), origin, "kitchen", fmt.Sprintf("u-%02d", i), fmt.Sprintf("a-%02d", i), false, dialog.Usage{}, callPart); err != nil {
			t.Fatal(err)
		}
		if i == 10 {
			if err := a.ledger.refresh(t.Context()); err != nil {
				t.Fatal(err)
			}
			lastSeq = a.ledger.last
		}
	}
	if err := a.ledger.put(t.Context(), "sig-1", inputData{Kind: kindSignal, Channel: "telegram", Connector: "gh", URI: "u", Message: dialog.TextMessage(dialog.User, "noise")}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	sigTurn := a.ledger.open[len(a.ledger.open)-1]
	if err := a.ledger.start(t.Context(), sigTurn); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.append(t.Context(), sigTurn.seq, modelReplied.of(repliedData{Message: dialog.TextMessage(dialog.Assistant, "sig-reply")}), turnFinished.of(finishedData{}), answerWithheld.of(noData{})); err != nil {
		t.Fatal(err)
	}

	if err := a.ledger.put(t.Context(), "trig-1", inputData{Kind: kindTrigger, TriggerName: "t", TriggerID: "1", Message: dialog.TextMessage(dialog.User, "check")}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	trigTurn := a.ledger.open[len(a.ledger.open)-1]
	if err := a.ledger.start(t.Context(), trigTurn); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.append(t.Context(), trigTurn.seq, modelReplied.of(repliedData{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}), turnFinished.of(finishedData{}), answerWithheld.of(noData{})); err != nil {
		t.Fatal(err)
	}

	// Compact through turn 10: TalkerMessages must survive compaction and stay capped at 30 turns (60 messages).
	if err := a.ledger.compact(nil, compactedData{Summary: "sum", Through: lastSeq}); err != nil {
		t.Fatal(err)
	}
	a.ledger.publishSnapshot(nil)
	snap := a.Snapshot()
	if len(snap.TalkerMessages) != 60 {
		t.Fatalf("len(TalkerMessages) = %d, want 60 (30 turns)", len(snap.TalkerMessages))
	}
	if !strings.Contains(snap.TalkerMessages[0].Text(), "u-02") {
		t.Fatalf("oldest TalkerMessages[0] = %q, want u-02", snap.TalkerMessages[0].Text())
	}
	for _, m := range snap.TalkerMessages {
		if strings.Contains(m.Text(), "sig-reply") || strings.Contains(m.Text(), "NO_REPLY") {
			t.Fatalf("TalkerMessages leaked signal/withheld trigger: %q", m.Text())
		}
		for _, p := range m.Parts {
			if p.Type == dialog.ToolCall || p.Type == dialog.ToolResponse {
				t.Fatalf("TalkerMessages leaked tool part: %+v", p)
			}
		}
	}

	// 2. foldedTalks race fix: recordTalk with already-folded voice: origin must NOT re-add to pendingTalks.
	a.ledger.recordTalk("voice:talk-31", dialog.TextMessage(dialog.User, "dup"), dialog.TextMessage(dialog.Assistant, "dup"), false)
	if len(a.ledger.pendingTalks) != 0 {
		t.Fatalf("pendingTalks = %+v, want empty when origin already in foldedTalks", a.ledger.pendingTalks)
	}

	// 3. ActiveNodeTasks tracks open non-talk tasks per node.
	if err := a.ledger.put(t.Context(), "node:task-1", inputData{Kind: kindTask, Channel: "node", Address: "kitchen", Node: "kitchen", Message: dialog.TextMessage(dialog.User, "check stove")}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	snap = a.Snapshot()
	if snap.ActiveNodeTasks["kitchen"] != 1 {
		t.Fatalf("ActiveNodeTasks[kitchen] = %d, want 1", snap.ActiveNodeTasks["kitchen"])
	}
}

// Pipeline: TalkerMessages retains all uncompacted interactive turns beyond 30, drops silent notices, and marks interrupted speech
func TestPipelineTalkerMessagesRetainsUncompactedTurnsDropsSilentNoticesAndMarksInterruptedSpeech(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     enginetest.Scripted(enginetest.Script{}),
		EngineName: "stub",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{channeltest.New("telegram")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	// Early turn + initial compaction.
	if err := a.CommitTalk(t.Context(), "voice:early-0", "laptop", "early-u", "early-a", false, dialog.Usage{}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	firstThrough := a.ledger.last
	if err := a.ledger.compact(nil, compactedData{Summary: "early-sum", Through: firstThrough}); err != nil {
		t.Fatal(err)
	}

	// Record 45 uncompacted interactive turns (including interrupted speech and tool-only delegated turn),
	// interspersed with silent kindNotice (NO_REPLY), visible kindNotice, kindSignal, and kindTrigger.
	for i := range 45 {
		interrupted := i == 12
		replyText := fmt.Sprintf("ans-%02d", i)
		var toolParts []dialog.Part
		if i == 20 {
			replyText = ""
			toolParts = []dialog.Part{{Type: dialog.ToolCall, ID: "tc1", Name: "ask_agent", Arguments: json.RawMessage(`{"task":"x"}`)}}
		}
		if err := a.CommitTalk(t.Context(), fmt.Sprintf("voice:uncomp-%02d", i), "laptop", fmt.Sprintf("usr-%02d", i), replyText, interrupted, dialog.Usage{}, toolParts...); err != nil {
			t.Fatal(err)
		}
		if i == 12 {
			// Verify pendingTalk overlay immediately marks [interrupted mid-speech] before refresh folds it.
			liveSnap := a.Snapshot()
			lastMsg := liveSnap.TalkerMessages[len(liveSnap.TalkerMessages)-1].Text()
			if !strings.HasSuffix(lastMsg, " [interrupted mid-speech]") {
				t.Fatalf("live pendingTalk missing interrupted mark: %q", lastMsg)
			}
		}
		if i == 15 {
			// Silent autonomous notice (e.g. token watchdog -> NO_REPLY) must NOT pollute TalkerMessages.
			if err := a.ledger.put(t.Context(), "notice:watchdog-1", inputData{Kind: kindNotice, Channel: "telegram", Address: "42", User: "owner", Message: dialog.TextMessage(dialog.User, "[token watchdog] spike")}); err != nil {
				t.Fatal(err)
			}
			if err := a.ledger.refresh(t.Context()); err != nil {
				t.Fatal(err)
			}
			nt := a.ledger.open[len(a.ledger.open)-1]
			if err := a.ledger.start(t.Context(), nt); err != nil {
				t.Fatal(err)
			}
			if err := a.ledger.append(t.Context(), nt.seq, modelReplied.of(repliedData{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}), turnFinished.of(finishedData{}), answerWithheld.of(noData{})); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	snap := a.Snapshot()
	// 1 early turn + 45 uncompacted interactive turns = 46 turns (92 messages), zero gap after Summary!
	// Wait: uncompacted = 45, max(30, 45) = 45 -> trims the 1 already-compacted early turn so all 45 uncompacted turns stay!
	if len(snap.TalkerMessages) != 90 {
		t.Fatalf("len(TalkerMessages) before 2nd compaction = %d, want 90 (all 45 uncompacted interactive turns)", len(snap.TalkerMessages))
	}
	if !strings.Contains(snap.TalkerMessages[0].Text(), "usr-00") {
		t.Fatalf("oldest uncompacted TalkerMessages[0] = %q, want usr-00 (zero gap after Summary)", snap.TalkerMessages[0].Text())
	}
	var sawInterrupted, sawDelegatedPlaceholder bool
	for _, m := range snap.TalkerMessages {
		txt := m.Text()
		if strings.Contains(txt, "token watchdog") || strings.Contains(txt, "NO_REPLY") {
			t.Fatalf("TalkerMessages leaked silent notice or NO_REPLY: %q", txt)
		}
		if txt == "ans-12 [interrupted mid-speech]" {
			sawInterrupted = true
		}
		if txt == "[delegated]" {
			sawDelegatedPlaceholder = true
		}
	}
	if !sawInterrupted || !sawDelegatedPlaceholder {
		t.Fatalf("sawInterrupted=%v sawDelegatedPlaceholder=%v; want both true", sawInterrupted, sawDelegatedPlaceholder)
	}

	// Second compaction through the latest turn trims TalkerMessages back down to 30 turns (60 messages).
	secondThrough := a.ledger.last
	if err := a.ledger.compact(nil, compactedData{Summary: "full-sum", Through: secondThrough}); err != nil {
		t.Fatal(err)
	}
	a.ledger.publishSnapshot(nil)
	afterSnap := a.Snapshot()
	if len(afterSnap.TalkerMessages) != 60 {
		t.Fatalf("len(TalkerMessages) after 2nd compaction = %d, want 60 (30 turns)", len(afterSnap.TalkerMessages))
	}
	if !strings.Contains(afterSnap.TalkerMessages[0].Text(), "usr-15") {
		t.Fatalf("oldest TalkerMessages[0] after 2nd compaction = %q, want usr-15", afterSnap.TalkerMessages[0].Text())
	}
}

type errSetVoiceprintIdentity struct {
	*identitytest.Identity
	err error
}

func (e errSetVoiceprintIdentity) SetVoiceprint(ctx context.Context, userID string, voiceprint []byte) error {
	if e.err != nil {
		return e.err
	}
	return e.Identity.SetVoiceprint(ctx, userID, voiceprint)
}

func TestAutoEnrollOwnerVoiceprint(t *testing.T) {
	t.Parallel()

	newHarness := func(t *testing.T, id identity.Identity, sp *speechtest.Memory) (*Agent, *voiceCapableChannel, *journaltest.Journal) {
		t.Helper()
		j := journaltest.New()
		ch := &voiceCapableChannel{Channel: channeltest.New("telegram")}
		eng := enginetest.New(func(_ context.Context, _ engine.Request) (engine.Reply, error) {
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "ok")}, nil
		})
		a, err := New(Parts{
			Log:        slog.New(slog.DiscardHandler),
			Engine:     eng,
			EngineName: "native",
			Gate:       approval.NewGate(toolstest.New()),
			Tools: func(s tools.Source) tools.Provider {
				return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
			},
			Journal:        j,
			Identity:       id,
			Fits:           func(engine.Request) bool { return true },
			KeepTurns:      2,
			Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
			DefaultChannel: "telegram",
			Channels:       []channel.Channel{ch},
			Speech:         sp,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		return a, ch, j
	}

	t.Run("first owner voice message >= 1500ms enrolls and skips subsequent", func(t *testing.T) {
		t.Parallel()
		id := identitytest.New()
		if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
			t.Fatal(err)
		}
		sp := speechtest.New()
		sp.TranscribeText = "hello"
		sp.ExtractEmbedding = []float32{0.25, 0.5, 0.75}
		sp.ExtractDurationMs = 1800

		a, ch, _ := newHarness(t, id, sp)
		msg := channel.Inbound{
			ID:      "v1",
			Sender:  "42",
			Address: "42",
			Voice:   &channel.VoiceAttachment{Audio: []byte("ogg-1"), MimeType: "audio/ogg"},
		}
		if err := a.started.intake.accept(t.Context(), ch, msg); err != nil {
			t.Fatal(err)
		}
		if len(sp.Extracted) != 1 || len(sp.SetVoiceprints) != 1 {
			t.Fatalf("Extracted=%d SetVoiceprints=%d, want 1/1", len(sp.Extracted), len(sp.SetVoiceprints))
		}
		owner, _, ok, err := id.Owner(t.Context())
		if err != nil || !ok {
			t.Fatalf("Owner() = (%v, %v), want ok", ok, err)
		}
		wantVP := speech.EncodeVoiceprint([]float32{0.25, 0.5, 0.75})
		if string(owner.Voiceprint) != string(wantVP) {
			t.Fatalf("stored Voiceprint = %x, want %x", owner.Voiceprint, wantVP)
		}
		if !slices.Equal(sp.OwnerVoiceprint, []float32{0.25, 0.5, 0.75}) {
			t.Fatalf("sp.OwnerVoiceprint = %v, want [0.25 0.5 0.75]", sp.OwnerVoiceprint)
		}

		// Subsequent voice message must NOT re-extract or overwrite.
		msg.ID = "v2"
		if err := a.started.intake.accept(t.Context(), ch, msg); err != nil {
			t.Fatal(err)
		}
		if len(sp.Extracted) != 1 || len(sp.SetVoiceprints) != 1 {
			t.Fatalf("after 2nd message: Extracted=%d SetVoiceprints=%d, want 1/1", len(sp.Extracted), len(sp.SetVoiceprints))
		}
	})

	t.Run("short voice message < 1500ms does not enroll and still delivers", func(t *testing.T) {
		t.Parallel()
		id := identitytest.New()
		if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
			t.Fatal(err)
		}
		sp := speechtest.New()
		sp.TranscribeText = "hi"
		sp.ExtractDurationMs = 1200

		a, ch, j := newHarness(t, id, sp)
		if err := a.started.intake.accept(t.Context(), ch, channel.Inbound{
			ID:      "v-short",
			Sender:  "42",
			Address: "42",
			Voice:   &channel.VoiceAttachment{Audio: []byte("ogg-short"), MimeType: "audio/ogg"},
		}); err != nil {
			t.Fatal(err)
		}
		if len(sp.SetVoiceprints) != 0 {
			t.Fatalf("SetVoiceprints = %d, want 0", len(sp.SetVoiceprints))
		}
		owner, _, ok, err := id.Owner(t.Context())
		if err != nil || !ok {
			t.Fatalf("Owner() = (%v, %v), want ok", ok, err)
		}
		if len(owner.Voiceprint) != 0 {
			t.Fatalf("Voiceprint = %x, want empty", owner.Voiceprint)
		}
		events, err := j.Read(t.Context(), 0)
		if err != nil || len(events) == 0 {
			t.Fatalf("journal events = %d, err = %v; want delivered message", len(events), err)
		}
	})

	t.Run("extract, save, and sync errors are non-fatal", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name   string
			setup  func(*speechtest.Memory)
			wrapID func(*identitytest.Identity) identity.Identity
		}{
			{
				name:  "extract error",
				setup: func(sp *speechtest.Memory) { sp.ExtractErr = errors.New("extract boom") },
			},
			{
				name:  "save error",
				setup: func(sp *speechtest.Memory) { sp.ExtractDurationMs = 2000 },
				wrapID: func(id *identitytest.Identity) identity.Identity {
					return errSetVoiceprintIdentity{Identity: id, err: errors.New("save boom")}
				},
			},
			{
				name: "sync error",
				setup: func(sp *speechtest.Memory) {
					sp.ExtractDurationMs = 2000
					sp.SetVoiceprintErr = errors.New("sync boom")
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				baseID := identitytest.New()
				if err := baseID.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
					t.Fatal(err)
				}
				var id identity.Identity = baseID
				if tc.wrapID != nil {
					id = tc.wrapID(baseID)
				}
				sp := speechtest.New()
				sp.TranscribeText = "hello"
				tc.setup(sp)

				a, ch, j := newHarness(t, id, sp)
				if err := a.started.intake.accept(t.Context(), ch, channel.Inbound{
					ID:      "v-err",
					Sender:  "42",
					Address: "42",
					Voice:   &channel.VoiceAttachment{Audio: []byte("ogg-err"), MimeType: "audio/ogg"},
				}); err != nil {
					t.Fatalf("accept() = %v, want nil", err)
				}
				events, err := j.Read(t.Context(), 0)
				if err != nil || len(events) == 0 {
					t.Fatalf("journal events = %d, err = %v; want delivered message", len(events), err)
				}
			})
		}
	})
}
