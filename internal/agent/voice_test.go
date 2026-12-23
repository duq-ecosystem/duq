package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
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
