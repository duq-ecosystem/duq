package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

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
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

func newMediaTestAgent(t *testing.T, eng engine.Engine, src tools.Source, ch channel.Channel) *Agent {
	t.Helper()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     eng,
		EngineName: "native",
		Gate:       approval.NewGate(src),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      4,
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
	return a
}

// Pipeline: Agent accepts photo or file without text
func TestPipelineAgentAcceptsPhotoOrFileWithoutText(t *testing.T) {
	t.Parallel()
	ch := channeltest.New("telegram")
	mediaCh := ch.Media()

	var gotBlobs []dialog.Part
	eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		if len(req.Messages) > 0 {
			gotBlobs = req.Messages[len(req.Messages)-1].Blobs()
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Nice photo!")}, nil
	})

	a := newMediaTestAgent(t, eng, toolstest.New(), mediaCh)
	if err := a.started.intake.accept(t.Context(), mediaCh, channel.Inbound{
		ID:      "m1",
		Sender:  "42",
		Address: "42",
		Attachments: []channel.Attachment{
			{Name: "photo.jpg", MimeType: "image/jpeg", Data: []byte("jpeg-bytes")},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.turns.advance(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(gotBlobs) != 1 || gotBlobs[0].Name != "photo.jpg" || string(gotBlobs[0].Data) != "jpeg-bytes" {
		t.Fatalf("engine blobs = %+v, want photo.jpg", gotBlobs)
	}
	if calls := ch.Calls(); len(calls) == 0 || !strings.Contains(calls[len(calls)-1], "Nice photo!") {
		t.Fatalf("calls = %v, want Nice photo!", calls)
	}
}

// Pipeline: Agent reports oversized attachment error
func TestPipelineAgentReportsOversizedAttachmentError(t *testing.T) {
	t.Parallel()
	ch := channeltest.New("telegram")
	mediaCh := ch.Media()

	called := false
	eng := enginetest.New(func(_ context.Context, _ engine.Request) (engine.Reply, error) {
		called = true
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "unexpected")}, nil
	})

	a := newMediaTestAgent(t, eng, toolstest.New(), mediaCh)
	if err := a.started.intake.accept(t.Context(), mediaCh, channel.Inbound{
		ID:              "m1",
		Sender:          "42",
		Address:         "42",
		AttachmentError: "File is too large.",
	}); err != nil {
		t.Fatal(err)
	}

	if called {
		t.Fatal("engine should not be called on AttachmentError")
	}
	if calls := ch.Calls(); len(calls) != 1 || !strings.Contains(calls[0], "File is too large.") {
		t.Fatalf("calls = %v, want File is too large.", calls)
	}
}

// Pipeline: Model sends file and image via send_file tool
func TestPipelineModelSendsFileAndImageViaSendFileTool(t *testing.T) {
	t.Parallel()
	ch := channeltest.New("telegram")
	mediaCh := ch.Media()

	sfTool, err := NewSendFile(1024)
	if err != nil {
		t.Fatal(err)
	}
	src := toolstest.New()
	src.Add(sfTool, sfTool.Call)

	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		res1, err := req.Tools.Call(ctx, "send_file", json.RawMessage(`{"filename":"report.txt","content":"hello world","caption":"here is your report"}`))
		if err != nil || res1.IsError {
			t.Errorf("send_file text = %+v, %v", res1, err)
		}
		pngB64 := base64.StdEncoding.EncodeToString([]byte("png-data"))
		res2, err := req.Tools.Call(ctx, "send_file", json.RawMessage(`{"filename":"chart.png","data_base64":"`+pngB64+`","caption":"chart"}`))
		if err != nil || res2.IsError {
			t.Errorf("send_file photo = %+v, %v", res2, err)
		}
		res3, err := req.Tools.Call(ctx, "send_file", json.RawMessage(`{"filename":"big.txt","content":"`+strings.Repeat("x", 2048)+`"}`))
		if err != nil || !res3.IsError {
			t.Errorf("send_file oversized = %+v, %v; want error result", res3, err)
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Sent!")}, nil
	})

	a := newMediaTestAgent(t, eng, src, mediaCh)
	if err := a.started.intake.accept(t.Context(), mediaCh, channel.Inbound{ID: "m1", Sender: "42", Address: "42", Text: "send me files"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.turns.advance(t.Context()); err != nil {
		t.Fatal(err)
	}

	calls := ch.Calls()
	if len(calls) < 3 {
		t.Fatalf("calls = %v, want at least 3", calls)
	}
	if !strings.Contains(calls[0], "document 42: report.txt (text/plain, 11 bytes) | here is your report") {
		t.Fatalf("call[0] = %q", calls[0])
	}
	if !strings.Contains(calls[1], "photo 42: chart.png (image/png, 8 bytes) | chart") {
		t.Fatalf("call[1] = %q", calls[1])
	}
	if !strings.Contains(calls[2], "Sent!") {
		t.Fatalf("call[2] = %q", calls[2])
	}
}

func TestSendFileSpoilerAndReplyToOptions(t *testing.T) {
	t.Parallel()
	ch := channeltest.New("telegram")
	richCh := ch.Rich()

	sfTool, err := NewSendFile(1024)
	if err != nil {
		t.Fatal(err)
	}
	src := toolstest.New()
	src.Add(sfTool, sfTool.Call)

	pngB64 := base64.StdEncoding.EncodeToString([]byte("png-data"))
	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		r1, err := req.Tools.Call(ctx, "send_file", json.RawMessage(`{"filename":"secret.png","data_base64":"`+pngB64+`","caption":"peek","spoiler":true,"reply_to":"42"}`))
		if err != nil || r1.IsError {
			t.Errorf("send_file photo options = (%+v, %v)", r1, err)
		}
		r2, err := req.Tools.Call(ctx, "send_file", json.RawMessage(`{"filename":"note.txt","content":"hello","caption":"doc","reply_to":"42"}`))
		if err != nil || r2.IsError {
			t.Errorf("send_file doc options = (%+v, %v)", r2, err)
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
	})

	a := newMediaTestAgent(t, eng, src, richCh)
	if err := a.started.intake.accept(t.Context(), richCh, channel.Inbound{ID: "m1", Sender: "42", Address: "42", MessageID: "42", Text: "send"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.turns.advance(t.Context()); err != nil {
		t.Fatal(err)
	}

	photos := ch.RecordedPhotoOptions()
	if len(photos) != 1 || !photos[0].Opts.Spoiler || photos[0].Opts.ReplyTo != "42" || photos[0].Opts.Caption != "peek" {
		t.Fatalf("RecordedPhotoOptions = %+v", photos)
	}
	docs := ch.RecordedDocumentOptions()
	if len(docs) != 1 || docs[0].Opts.ReplyTo != "42" || docs[0].Opts.Caption != "doc" {
		t.Fatalf("RecordedDocumentOptions = %+v", docs)
	}
}

func TestWithinStripsBlobsAndLookbackSummarizesBlobs(t *testing.T) {
	t.Parallel()

	big := dialog.Part{Type: dialog.Blob, Name: "big.png", MimeType: "image/png", Data: []byte(strings.Repeat("a", 500))}
	req := engine.Request{
		Messages: []dialog.Message{
			{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "first"}, big}},
			dialog.TextMessage(dialog.Assistant, "ok"),
			{Role: dialog.User, Parts: []dialog.Part{{Type: dialog.Text, Content: "second"}, big}},
		},
	}
	got, err := within(req, func(r engine.Request) bool {
		return !r.Messages[0].HasBlobs()
	})
	if err != nil {
		t.Fatalf("within() error = %v", err)
	}
	if got.Messages[0].HasBlobs() {
		t.Fatal("expected earlier blob to be stripped")
	}
	if !got.Messages[2].HasBlobs() {
		t.Fatal("expected current-turn blob to remain intact")
	}
	if s := inputSummary(inputData{Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{big}}}); s != "[file: big.png]" {
		t.Fatalf("inputSummary() = %q", s)
	}
	raw, err := json.Marshal(inputData{Message: dialog.Message{Role: dialog.User, Parts: []dialog.Part{big}}})
	if err != nil {
		t.Fatal(err)
	}
	cleaned, err := cleanEventData(raw, 200)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cleaned), "[base64 omitted:") {
		t.Fatalf("cleanEventData() = %s, want base64 omitted marker", cleaned)
	}
}

func TestNodeTextTurnMediaAndExtractTurnMedia(t *testing.T) {
	t.Parallel()

	tg := channeltest.New("telegram")
	rawNode := channeltest.New("node")
	nodeCh := rawNode.Media()
	sendTool, err := NewSendFile(1024)
	if err != nil {
		t.Fatal(err)
	}
	src := toolstest.New()
	src.Add(sendTool, sendTool.Call)

	var seenPrompt string
	eng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		seenPrompt = req.Messages[len(req.Messages)-1].Text()
		speech.SetReplyMode(ctx, "voice")
		res, callErr := req.Tools.Call(ctx, "send_file", json.RawMessage(`{"filename":"out.txt","content":"reply-file"}`))
		if callErr != nil || res.IsError {
			t.Errorf("send_file on node = (%+v, %v)", res, callErr)
		}
		replyMsg := dialog.Message{
			Role: dialog.Assistant,
			Parts: append(
				dialog.ToolCalled("c1", "send_file", json.RawMessage(`{"filename":"out.txt","content":"reply-file"}`), res.Content, false),
				dialog.Part{Type: dialog.Text, Content: "Done!"},
			),
		}
		return engine.Reply{Message: replyMsg}, nil
	})

	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     eng,
		EngineName: "native",
		Gate:       approval.NewGate(src),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      4,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{tg, nodeCh},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.intake.accept(t.Context(), nodeCh, channel.Inbound{
		ID:       "hud-1",
		Sender:   "owner",
		Address:  "laptop",
		Modality: "text",
		Text:     "see clip",
		Attachments: []channel.Attachment{{
			Name:     "clip.mp4",
			MimeType: "video/mp4",
			Data:     []byte("mp4-raw"),
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.ledger.refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.started.turns.advance(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(seenPrompt, "[channel: node/laptop, modality: text]\nsee clip") {
		t.Fatalf("seenPrompt = %q", seenPrompt)
	}
	// Silent text turn on node must not trigger ch.Send (no unprompted TTS).
	for _, call := range rawNode.Calls() {
		if strings.HasPrefix(call, "send ") {
			t.Fatalf("unexpected node ch.Send on text turn: %q", call)
		}
	}

	turns, err := j.Turns(t.Context(), journal.Query{Limit: 1})
	if err != nil || len(turns) != 1 {
		t.Fatalf("Turns = (%d, %v)", len(turns), err)
	}
	sum := SummarizeTurn(turns[0])
	if len(sum.Media) != 2 ||
		sum.Media[0].Name != "clip.mp4" || sum.Media[0].MimeType != "video/mp4" || sum.Media[0].Role != "user" ||
		sum.Media[1].Name != "out.txt" || sum.Media[1].MimeType != "text/plain" || sum.Media[1].Role != "assistant" {
		t.Fatalf("SummarizeTurn.Media = %+v", sum.Media)
	}

	b0, ok0 := ExtractTurnMedia(turns[0], 0)
	b1, ok1 := ExtractTurnMedia(turns[0], 1)
	_, okBad := ExtractTurnMedia(turns[0], 2)
	_, okNeg := ExtractTurnMedia(turns[0], -1)
	if !ok0 || string(b0.Data) != "mp4-raw" || !ok1 || string(b1.Data) != "reply-file" || okBad || okNeg {
		t.Fatalf("ExtractTurnMedia = (%+v,%v) (%+v,%v) bad=%v neg=%v", b0, ok0, b1, ok1, okBad, okNeg)
	}
}

type stubAgentSpeech struct {
	text string
	err  error
}

func (s stubAgentSpeech) Transcribe(context.Context, []byte, string) (string, error) {
	return s.text, s.err
}
func (s stubAgentSpeech) Synthesize(context.Context, string, string) ([]byte, error) {
	return nil, nil
}
func (s stubAgentSpeech) Converse(context.Context, string, string) (bool, error) {
	return false, nil
}
func (s stubAgentSpeech) Call(context.Context, string, string, string, time.Duration) (speech.CallResult, error) {
	return speech.CallResult{Outcome: speech.CallOffline}, nil
}
func (s stubAgentSpeech) ExtractVoiceprint(context.Context, []byte, string, string) ([]float32, uint32, error) {
	return nil, 0, nil
}
func (s stubAgentSpeech) SetOwnerVoiceprint(context.Context, []float32, float32) (bool, error) {
	return false, nil
}

func TestAcceptNodeVoiceAndModality(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	ch := channeltest.New("node")
	a, err := New(Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     enginetest.Scripted(enginetest.Script{}),
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      4,
		Version:        Version{Name: "1.0.0", Notes: func(string) ([]Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{channeltest.New("telegram"), ch},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	in := a.started.intake

	if err := in.acceptNode(t.Context(), ch, channel.Inbound{ID: "n1", Address: "lap", Voice: &channel.VoiceAttachment{}}); err != nil {
		t.Fatal(err)
	}
	in.speech = stubAgentSpeech{err: context.DeadlineExceeded}
	if err := in.acceptNode(t.Context(), ch, channel.Inbound{ID: "n2", Address: "lap", Voice: &channel.VoiceAttachment{}}); err == nil {
		t.Fatal("expected transcribe error")
	}
	in.speech = stubAgentSpeech{text: "   "}
	if err := in.acceptNode(t.Context(), ch, channel.Inbound{ID: "n3", Address: "lap", Voice: &channel.VoiceAttachment{}}); err != nil {
		t.Fatal(err)
	}
	if err := in.acceptNode(t.Context(), ch, channel.Inbound{ID: "n4", Address: "lap"}); err != nil {
		t.Fatal(err)
	}
	in.speech = stubAgentSpeech{text: "spoken hello"}
	if err := in.acceptNode(t.Context(), ch, channel.Inbound{ID: "n5", Address: "lap", Voice: &channel.VoiceAttachment{Audio: []byte("ogg"), MimeType: "audio/ogg"}}); err != nil {
		t.Fatal(err)
	}
	if err := in.acceptNode(t.Context(), ch, channel.Inbound{ID: "n6", Address: "lap", Text: "def"}); err != nil {
		t.Fatal(err)
	}
	turns, err := j.Turns(t.Context(), journal.Query{Limit: 10})
	if err != nil || len(turns) != 2 {
		t.Fatalf("recorded turns = (%d, %v), want 2", len(turns), err)
	}
}

func TestMediaHelpersEdgeCases(t *testing.T) {
	t.Parallel()
	if _, err := NewSendFile(0); err == nil {
		t.Fatal("expected NewSendFile(0) error")
	}
	for _, args := range []sendFileArgs{
		{Filename: "a.txt"},
		{Filename: "a.txt", Content: "x", DataBase64: "eA=="},
		{Filename: "a.txt", DataBase64: "!!!"},
		{Filename: "a.txt", Content: "12345"},
		{Filename: ".", Content: "ok"},
	} {
		if _, _, _, msg := decodeSendFilePayload(args, 3); msg == "" {
			t.Fatalf("expected error for %+v", args)
		}
	}
	if defaultBlobName("", "image/jpeg") != "photo.jpg" || defaultBlobName("", "audio/mpeg") != "attachment" || defaultBlobName("a", "") != "a" {
		t.Fatal("defaultBlobName mismatch")
	}
	if defaultBlobMime("") != "application/octet-stream" || defaultBlobMime("audio/ogg") != "audio/ogg" {
		t.Fatal("defaultBlobMime mismatch")
	}
	if resolveMime("a.unknown", "", true) != "text/plain" || resolveMime("a.unknown", "", false) != "application/octet-stream" {
		t.Fatal("resolveMime fallback mismatch")
	}
	if _, ok := ExtractTurnMedia(journal.Turn{}, 0); ok {
		t.Fatal("expected false for empty turn")
	}
	if _, ok := ExtractTurnMedia(journal.Turn{Events: []journal.Recorded{{Data: []byte("{bad")}}}, 0); ok {
		t.Fatal("expected false for invalid json")
	}
}
