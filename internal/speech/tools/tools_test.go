package tools_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"testing"

	"github.com/duq-ecosystem/duq/internal/approval"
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
		{"voice_synthesize", `{"text":"hi"}`},
		{"voice_transcribe", `{bad`},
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
