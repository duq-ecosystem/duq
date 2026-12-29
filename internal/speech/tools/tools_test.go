package tools_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/speech/speechtest"
	speechtools "github.com/duq-ecosystem/duq/internal/speech/tools"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type sourceStub struct {
	list []tools.Tool
}

func (s sourceStub) List(context.Context) ([]tools.Tool, error)    { return s.list, nil }
func (s sourceStub) Groups(context.Context) ([]tools.Group, error) { return nil, nil }

func callTool(ctx context.Context, t *testing.T, src tools.Source, name string, raw json.RawMessage) (tools.Result, error) {
	t.Helper()
	list, err := src.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	i := slices.IndexFunc(list, func(tl tools.Tool) bool { return tl.Name == name })
	if i < 0 {
		t.Fatalf("tool %q not found", name)
	}
	return list[i].Call(ctx, raw)
}

// Pipeline: Built-in voice_converse tool invokes Speech.Converse
func TestSpeechToolsThroughApprovalGate(t *testing.T) {
	t.Parallel()
	mem := speechtest.New()
	gate := approval.NewGate(sourceStub{list: speechtools.List(mem)})

	var pending []approval.Pending
	turnTools := gate.ForTurn(func(p approval.Pending) {
		pending = append(pending, p)
	})

	// voice_converse succeeds without an approval card and records Converse("kitchen", "Dinner is ready.").
	res, err := callTool(t.Context(), t, turnTools, "voice_converse", json.RawMessage(`{"node":"kitchen","prompt":"Dinner is ready."}`))
	if err != nil {
		t.Fatalf("voice_converse error = %v", err)
	}
	if res.IsError {
		t.Fatalf("voice_converse IsError = true: %s", res.Content)
	}
	if len(pending) != 0 {
		t.Fatalf("unexpected pending approvals: %+v", pending)
	}
	if len(mem.Conversed) != 1 || mem.Conversed[0].Node != "kitchen" || mem.Conversed[0].Prompt != "Dinner is ready." {
		t.Fatalf("mem.Conversed = %+v, want [{kitchen Dinner is ready.}]", mem.Conversed)
	}

	// voice_call succeeds without an approval card and returns the call outcome.
	res, err = callTool(t.Context(), t, turnTools, "voice_call", json.RawMessage(`{"prompt":"Server alert"}`))
	if err != nil || res.IsError || res.Content != "accepted" {
		t.Fatalf("voice_call = (%+v, %v), want Content=\"accepted\"", res, err)
	}
	if len(mem.Called) != 1 || mem.Called[0].Prompt != "Server alert" || mem.Called[0].Timeout != 30*time.Second {
		t.Fatalf("mem.Called = %+v", mem.Called)
	}

	// voice_synthesize and voice_transcribe.
	res, err = callTool(t.Context(), t, turnTools, "voice_synthesize", json.RawMessage(`{"text":"Привет"}`))
	if err != nil || res.IsError {
		t.Fatalf("voice_synthesize = (%+v, %v)", res, err)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte("raw-audio"))
	res, err = callTool(t.Context(), t, turnTools, "voice_transcribe", json.RawMessage(`{"audio_base64":"`+encoded+`","mime_type":"audio/ogg"}`))
	if err != nil || res.IsError || res.Content != mem.TranscribeText {
		t.Fatalf("voice_transcribe = (%+v, %v)", res, err)
	}

	// set_reply invokes the context callback.
	var gotModality string
	ctx := speechtools.WithReplyMode(t.Context(), func(m string) { gotModality = m })
	res, err = callTool(ctx, t, turnTools, "set_reply", json.RawMessage(`{"modality":"voice"}`))
	if err != nil || res.IsError {
		t.Fatalf("set_reply = (%+v, %v)", res, err)
	}
	if gotModality != "voice" {
		t.Fatalf("gotModality = %q, want %q", gotModality, "voice")
	}
}

// Pipeline: voice_synthesize sends audio to current channel when send_to_channel is true
func TestSpeechToolsFilesAndSendToChannel(t *testing.T) {
	t.Parallel()
	mem := speechtest.New()
	mem.SynthesizeAudio = []byte("ogg-bytes-data")
	mem.TranscribeText = "transcribed from file"
	gate := approval.NewGate(sourceStub{list: speechtools.List(mem)})
	turnTools := gate.ForTurn(func(approval.Pending) {})

	dir := t.TempDir()
	inTxt := filepath.Join(dir, "in.txt")
	outOgg := filepath.Join(dir, "out.ogg")
	outTxt := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(inTxt, []byte("Read from file"), 0o600); err != nil {
		t.Fatal(err)
	}

	var sent []byte
	ctx := speech.WithAudioSender(t.Context(), func(b []byte) error {
		sent = slices.Clone(b)
		return nil
	})
	rawSyn, err := json.Marshal(map[string]any{
		"input_path":      inTxt,
		"output_path":     outOgg,
		"send_to_channel": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := callTool(ctx, t, turnTools, "voice_synthesize", rawSyn)
	if err != nil || res.IsError {
		t.Fatalf("voice_synthesize(file+send) = (%+v, %v)", res, err)
	}
	if !bytes.Equal(sent, mem.SynthesizeAudio) {
		t.Fatalf("sent = %q, want %q", sent, mem.SynthesizeAudio)
	}
	gotFile, err := os.ReadFile(outOgg) //nolint:gosec // test temp dir path.
	if err != nil || !bytes.Equal(gotFile, mem.SynthesizeAudio) {
		t.Fatalf("out.ogg = (%q, %v), want %q", gotFile, err, mem.SynthesizeAudio)
	}

	// voice_transcribe with file_path (auto-detected mime_type) and output_path.
	inWav := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(inWav, []byte("wav-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	rawTr, err := json.Marshal(map[string]any{
		"file_path":   inWav,
		"output_path": outTxt,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err = callTool(t.Context(), t, turnTools, "voice_transcribe", rawTr)
	if err != nil || res.IsError || res.Content != "transcribed from file" {
		t.Fatalf("voice_transcribe(file) = (%+v, %v)", res, err)
	}
	if mem.Transcribed[len(mem.Transcribed)-1].MimeType != "audio/wav" {
		t.Fatalf("auto-detected mime = %q, want audio/wav", mem.Transcribed[len(mem.Transcribed)-1].MimeType)
	}
	gotTxt, err := os.ReadFile(outTxt) //nolint:gosec // test temp dir path.
	if err != nil || string(gotTxt) != "transcribed from file" {
		t.Fatalf("out.txt = (%q, %v)", gotTxt, err)
	}

	// send_to_channel without audio sender in context returns IsError=true.
	res, err = callTool(t.Context(), t, turnTools, "voice_synthesize", json.RawMessage(`{"text":"hi","send_to_channel":true}`))
	if err != nil || !res.IsError {
		t.Fatalf("send_to_channel without sender = (%+v, %v), want IsError=true", res, err)
	}
	// send_to_channel when sender returns error returns IsError=true.
	errCtx := speech.WithAudioSender(t.Context(), func([]byte) error { return errors.New("send boom") })
	res, err = callTool(errCtx, t, turnTools, "voice_synthesize", json.RawMessage(`{"text":"hi","send_to_channel":true}`))
	if err != nil || !res.IsError {
		t.Fatalf("send_to_channel with failing sender = (%+v, %v), want IsError=true", res, err)
	}
}

func TestSpeechToolsErrors(t *testing.T) {
	t.Parallel()
	mem := speechtest.New()
	mem.TranscribeErr = context.DeadlineExceeded
	mem.SynthesizeErr = context.DeadlineExceeded
	mem.ConverseErr = context.DeadlineExceeded
	gate := approval.NewGate(sourceStub{list: speechtools.List(mem)})
	turnTools := gate.ForTurn(func(approval.Pending) {})

	cases := []struct {
		name string
		raw  string
	}{
		{"voice_synthesize", `{bad`},
		{"voice_synthesize", `{}`},
		{"voice_synthesize", `{"input_path":"/nonexistent/path/file.txt"}`},
		{"voice_synthesize", `{"text":"hi"}`},
		{"voice_transcribe", `{bad`},
		{"voice_transcribe", `{}`},
		{"voice_transcribe", `{"file_path":"/nonexistent/path/clip.ogg"}`},
		{"voice_transcribe", `{"audio_base64":"YQ=="}`},
		{"voice_transcribe", `{"audio_base64":"!!!","mime_type":"audio/ogg"}`},
		{"voice_transcribe", `{"audio_base64":"YQ==","mime_type":"audio/ogg"}`},
		{"voice_converse", `{bad`},
		{"voice_converse", `{"node":"kitchen","prompt":"hi"}`},
		{"set_reply", `{bad`},
		{"set_reply", `{"modality":"video"}`},
	}
	for _, tc := range cases {
		res, err := callTool(t.Context(), t, turnTools, tc.name, json.RawMessage(tc.raw))
		if err != nil || !res.IsError {
			t.Fatalf("%s(%s) = (%+v, %v), want IsError=true", tc.name, tc.raw, res, err)
		}
	}
}
