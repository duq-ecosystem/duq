package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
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
