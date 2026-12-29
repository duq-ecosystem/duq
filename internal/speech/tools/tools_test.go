package tools_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	gate := approval.NewGate(sourceStub{list: speechtools.List(mem, nil)})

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
	res, err = callTool(t.Context(), t, turnTools, "voice_call", json.RawMessage(`{"node":"phone","prompt":"Server alert"}`))
	if err != nil || res.IsError || res.Content != "accepted" {
		t.Fatalf("voice_call = (%+v, %v), want Content=\"accepted\"", res, err)
	}
	if len(mem.Called) != 1 || mem.Called[0].Node != "phone" || mem.Called[0].Prompt != "Server alert" || mem.Called[0].Timeout != 30*time.Second {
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
	gate := approval.NewGate(sourceStub{list: speechtools.List(mem, nil)})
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
	gate := approval.NewGate(sourceStub{list: speechtools.List(mem, nil)})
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

type memVoiceprintStore struct {
	raw     []byte
	loadErr error
	saveErr error
}

func (m *memVoiceprintStore) OwnerVoiceprint(context.Context) ([]byte, error) {
	if m.loadErr != nil {
		return nil, m.loadErr
	}
	return slices.Clone(m.raw), nil
}

func (m *memVoiceprintStore) SaveOwnerVoiceprint(_ context.Context, vp []byte) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	m.raw = slices.Clone(vp)
	return nil
}

// Pipeline: Voice profile tool enrolls, blends, reports status, and clears owner voiceprint
func TestVoiceProfileTool(t *testing.T) {
	t.Parallel()
	mem := speechtest.New()
	store := &memVoiceprintStore{}
	gate := approval.NewGate(sourceStub{list: []tools.Tool{speechtools.ProfileTool(mem, store)}})
	var pending []approval.Pending
	turnTools := gate.ForTurn(func(p approval.Pending) { pending = append(pending, p) })

	// Initial status reports unenrolled.
	res, err := callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(`{"action":"status"}`))
	if err != nil || res.IsError || res.Content != "enrolled=false dim=0" {
		t.Fatalf("status(initial) = (%+v, %v)", res, err)
	}

	// enroll_last extracts from node's last utterance, stores, and syncs to duq-voice.
	mem.ExtractEmbedding = []float32{1, 0, 0, 0}
	res, err = callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(`{"action":"enroll_last","node":"kitchen","threshold":0.75}`))
	if err != nil || res.IsError || !strings.Contains(res.Content, "dim=4") || !strings.Contains(res.Content, "blended=false") {
		t.Fatalf("enroll_last = (%+v, %v)", res, err)
	}
	if len(pending) != 0 {
		t.Fatalf("unexpected pending approval: %+v", pending)
	}
	if got := len(mem.Extracted); got != 1 || mem.Extracted[0].Node != "kitchen" {
		t.Fatalf("mem.Extracted = %+v", mem.Extracted)
	}
	if len(mem.OwnerVoiceprint) != 4 || mem.OwnerThreshold != 0.75 {
		t.Fatalf("mem.OwnerVoiceprint = %v, threshold = %v", mem.OwnerVoiceprint, mem.OwnerThreshold)
	}

	// enroll_file blends with existing voiceprint when replace is false.
	wavPath := filepath.Join(t.TempDir(), "sample.wav")
	if err := os.WriteFile(wavPath, []byte("wav-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	mem.ExtractEmbedding = []float32{0, 1, 0, 0}
	rawFile, err := json.Marshal(map[string]any{"action": "enroll_file", "file_path": wavPath})
	if err != nil {
		t.Fatal(err)
	}
	res, err = callTool(t.Context(), t, turnTools, "voice_profile", rawFile)
	if err != nil || res.IsError || !strings.Contains(res.Content, "blended=true") {
		t.Fatalf("enroll_file(blend) = (%+v, %v)", res, err)
	}
	wantBlended := float32(1 / math.Sqrt2)
	if math.Abs(float64(mem.OwnerVoiceprint[0]-wantBlended)) > 1e-5 || math.Abs(float64(mem.OwnerVoiceprint[1]-wantBlended)) > 1e-5 {
		t.Fatalf("blended OwnerVoiceprint = %v, want [%v %v 0 0]", mem.OwnerVoiceprint, wantBlended, wantBlended)
	}

	// enroll_last with replace=true overwrites without blending.
	mem.ExtractEmbedding = []float32{0, 0, 1, 0}
	res, err = callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(`{"action":"enroll_last","replace":true}`))
	if err != nil || res.IsError || !strings.Contains(res.Content, "blended=false") {
		t.Fatalf("enroll_last(replace) = (%+v, %v)", res, err)
	}
	if !slices.Equal(mem.OwnerVoiceprint, []float32{0, 0, 1, 0}) {
		t.Fatalf("replaced OwnerVoiceprint = %v, want [0 0 1 0]", mem.OwnerVoiceprint)
	}

	// status reports enrolled=true dim=4.
	res, err = callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(`{"action":"status"}`))
	if err != nil || res.IsError || res.Content != "enrolled=true dim=4" {
		t.Fatalf("status(enrolled) = (%+v, %v)", res, err)
	}

	// clear wipes store and clears active voiceprint in duq-voice.
	res, err = callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(`{"action":"clear"}`))
	if err != nil || res.IsError {
		t.Fatalf("clear = (%+v, %v)", res, err)
	}
	if len(store.raw) != 0 || len(mem.OwnerVoiceprint) != 0 {
		t.Fatalf("after clear: store=%v mem=%v; want empty", store.raw, mem.OwnerVoiceprint)
	}

	// Error cases.
	for _, raw := range []string{`{bad`, `{"action":"unknown"}`, `{"action":"enroll_file"}`, `{"action":"enroll_file","file_path":"/nonexistent.wav"}`} {
		res, err = callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(raw))
		if err != nil || !res.IsError {
			t.Fatalf("voice_profile(%s) = (%+v, %v), want IsError=true", raw, res, err)
		}
	}
}

func TestVoiceProfileToolErrors(t *testing.T) {
	t.Parallel()
	mem := speechtest.New()

	// Nil store returns IsError=true.
	nilGate := approval.NewGate(sourceStub{list: []tools.Tool{speechtools.ProfileTool(mem, nil)}})
	nilTurn := nilGate.ForTurn(func(approval.Pending) {})
	res, err := callTool(t.Context(), t, nilTurn, "voice_profile", json.RawMessage(`{"action":"status"}`))
	if err != nil || !res.IsError {
		t.Fatalf("nil store = (%+v, %v), want IsError=true", res, err)
	}

	boom := errors.New("boom")
	store := &memVoiceprintStore{loadErr: boom}
	gate := approval.NewGate(sourceStub{list: []tools.Tool{speechtools.ProfileTool(mem, store)}})
	turnTools := gate.ForTurn(func(approval.Pending) {})

	// status and enroll_last fail when store.OwnerVoiceprint fails.
	for _, raw := range []string{`{"action":"status"}`, `{"action":"enroll_last"}`} {
		res, err = callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(raw))
		if err != nil || !res.IsError {
			t.Fatalf("loadErr %s = (%+v, %v), want IsError=true", raw, res, err)
		}
	}

	// enroll_last fails when save fails, and clear fails when save fails.
	store.loadErr = nil
	store.saveErr = boom
	for _, raw := range []string{`{"action":"enroll_last"}`, `{"action":"clear"}`} {
		res, err = callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(raw))
		if err != nil || !res.IsError {
			t.Fatalf("saveErr %s = (%+v, %v), want IsError=true", raw, res, err)
		}
	}

	// enroll_last and clear fail when SetOwnerVoiceprint fails.
	store.saveErr = nil
	mem.SetVoiceprintErr = boom
	for _, raw := range []string{`{"action":"enroll_last"}`, `{"action":"clear"}`} {
		res, err = callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(raw))
		if err != nil || !res.IsError {
			t.Fatalf("SetVoiceprintErr %s = (%+v, %v), want IsError=true", raw, res, err)
		}
	}

	// enroll_last fails when ExtractVoiceprint returns empty embedding or error.
	mem.SetVoiceprintErr = nil
	mem.ExtractEmbedding = nil
	res, err = callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(`{"action":"enroll_last"}`))
	if err != nil || !res.IsError {
		t.Fatalf("empty embedding = (%+v, %v), want IsError=true", res, err)
	}

	mem.ExtractErr = boom
	res, err = callTool(t.Context(), t, turnTools, "voice_profile", json.RawMessage(`{"action":"enroll_last"}`))
	if err != nil || !res.IsError {
		t.Fatalf("ExtractErr = (%+v, %v), want IsError=true", res, err)
	}
}

func TestSpeechToolsNodeResolution(t *testing.T) {
	t.Parallel()
	mem := speechtest.New()
	const phoneUUID = "11111111-2222-3333-4444-555555555555"
	resolver := func(_ context.Context, ref string) (string, error) {
		switch ref {
		case phoneUUID, "phone":
			return "phone", nil
		default:
			return "", errors.New("invalid node reference")
		}
	}
	gate := approval.NewGate(sourceStub{list: speechtools.List(mem, resolver)})
	turnTools := gate.ForTurn(func(approval.Pending) {})

	// 1) voice_call without node returns IsError: true.
	res, err := callTool(t.Context(), t, turnTools, "voice_call", json.RawMessage(`{"prompt":"Hello"}`))
	if err != nil || !res.IsError {
		t.Fatalf("voice_call without node = (%+v, %v), want IsError=true", res, err)
	}

	// 2) voice_call with a UUID resolves via NodeResolver to the node slug and passes it to Speech.Call.
	res, err = callTool(t.Context(), t, turnTools, "voice_call", json.RawMessage(`{"node":"`+phoneUUID+`","prompt":"Check in"}`))
	if err != nil || res.IsError || res.Content != "accepted" {
		t.Fatalf("voice_call(UUID) = (%+v, %v), want Content=\"accepted\"", res, err)
	}
	if len(mem.Called) != 1 || mem.Called[0].Node != "phone" {
		t.Fatalf("mem.Called = %+v, want Node=\"phone\"", mem.Called)
	}

	// 3) voice_call with an invalid/unknown ref returns IsError: true.
	res, err = callTool(t.Context(), t, turnTools, "voice_call", json.RawMessage(`{"node":"unknown-node","prompt":"Check in"}`))
	if err != nil || !res.IsError {
		t.Fatalf("voice_call(invalid) = (%+v, %v), want IsError=true", res, err)
	}

	// 4) voice_converse resolves UUID via NodeResolver and rejects empty node.
	res, err = callTool(t.Context(), t, turnTools, "voice_converse", json.RawMessage(`{"node":"","prompt":"Hi"}`))
	if err != nil || !res.IsError {
		t.Fatalf("voice_converse(empty) = (%+v, %v), want IsError=true", res, err)
	}
	res, err = callTool(t.Context(), t, turnTools, "voice_converse", json.RawMessage(`{"node":"`+phoneUUID+`","prompt":"Follow up"}`))
	if err != nil || res.IsError || !strings.Contains(res.Content, "node=phone") {
		t.Fatalf("voice_converse(UUID) = (%+v, %v), want node=phone", res, err)
	}
	if len(mem.Conversed) != 1 || mem.Conversed[0].Node != "phone" {
		t.Fatalf("mem.Conversed = %+v, want Node=\"phone\"", mem.Conversed)
	}
}
