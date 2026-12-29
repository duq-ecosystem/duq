package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/agent"
	nodechannel "github.com/duq-ecosystem/duq/internal/channel/node"
	"github.com/duq-ecosystem/duq/internal/client"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/telemetry"
)

func TestClientTelemetryParityWithTool(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 3, 0, 0, 0, time.UTC)
	records := stubRecords{
		turns: []journal.Turn{{
			Events: []journal.Recorded{
				{Event: journal.Event{Seq: 1, Type: "input.received", Data: json.RawMessage(`{"kind":"message","message":{"role":"user","parts":[{"type":"text","content":"hi"}]}}`)}, At: now.Add(-5 * time.Minute)},
				{Event: journal.Event{Seq: 2, Turn: 1, Type: "turn.started", Data: json.RawMessage(`{}`)}, At: now.Add(-5 * time.Minute)},
				{Event: journal.Event{Seq: 3, Turn: 1, Type: "model.replied", Data: json.RawMessage(`{"engine":"native","level":"default","usage":{"input_tokens":400,"output_tokens":60,"cache_read_input_tokens":120},"message":{"role":"assistant","parts":[{"type":"tool_call","id":"c1","name":"tool_call","arguments":{"name":"duq-hub_card_list","arguments":{}}},{"type":"tool_call_response","id":"c1","name":"tool_call","content":"ok"},{"type":"text","content":"ok"}]}}`)}, At: now.Add(-5*time.Minute + 200*time.Millisecond)},
				{Event: journal.Event{Seq: 4, Turn: 1, Type: "turn.finished", Data: json.RawMessage(`{}`)}, At: now.Add(-5*time.Minute + 250*time.Millisecond)},
				{Event: journal.Event{Seq: 5, Turn: 1, Type: "answer.delivered", Data: json.RawMessage(`{}`)}, At: now.Add(-5*time.Minute + 260*time.Millisecond)},
			},
		}},
	}
	col, err := telemetry.New(telemetry.Config{
		Records: records,
		Inspect: inspectTurnRecord,
		Now:     func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	ct := clientTelemetry{collector: col}
	if _, err := ct.Telemetry(t.Context(), "invalid"); !errors.Is(err, client.ErrInvalidTelemetryWindow) {
		t.Fatalf("invalid window err = %v, want ErrInvalidTelemetryWindow", err)
	}

	rpcSnap, err := ct.Telemetry(t.Context(), "24h")
	if err != nil {
		t.Fatalf("Telemetry(24h): %v", err)
	}
	tl, err := col.Tool()
	if err != nil {
		t.Fatalf("Tool: %v", err)
	}
	res, err := tl.Call(t.Context(), json.RawMessage(`{"window":"24h"}`))
	if err != nil || res.IsError {
		t.Fatalf("Tool.Call = (%+v, %v)", res, err)
	}
	var toolSnap telemetry.Snapshot
	if err := json.Unmarshal([]byte(res.Content), &toolSnap); err != nil {
		t.Fatalf("unmarshal tool output: %v", err)
	}
	if rpcSnap.Turns.Total != toolSnap.Turns.Total ||
		rpcSnap.Turns.Answered != toolSnap.Turns.Answered ||
		rpcSnap.Tokens.InputTokens != toolSnap.Tokens.InputTokens ||
		rpcSnap.Tokens.CacheReadTokens != toolSnap.Tokens.CacheReadTokens {
		t.Fatalf("RPC vs tool mismatch: rpc=%+v tool=%+v", rpcSnap, toolSnap)
	}
	if len(rpcSnap.Tools) != 1 || rpcSnap.Tools[0].Name != "duq-hub_card_list" {
		t.Fatalf("rpcSnap.Tools = %+v, want [duq-hub_card_list]", rpcSnap.Tools)
	}
}

func TestServerRecordNodeErrorAndInitVoiceBrain(t *testing.T) {
	t.Parallel()
	col, err := telemetry.New(telemetry.Config{})
	if err != nil {
		t.Fatalf("telemetry.New: %v", err)
	}
	defer func() {
		if shutErr := col.Shutdown(t.Context()); shutErr != nil {
			t.Errorf("Shutdown: %v", shutErr)
		}
	}()

	var logBuf bytes.Buffer
	srv := &server{
		telemetry: col,
		log:       slog.New(telemetry.WrapSlogHandler(slog.NewJSONHandler(&logBuf, nil))),
		agent:     &agent.Agent{},
	}
	srv.recordNodeError(t.Context(), "phone", "AudioRecord read failed (-3)")

	snap, err := col.Snapshot(t.Context(), telemetry.Query{Window: "1h", ErrorsOnly: true})
	if err != nil || len(snap.Spans) != 1 || snap.Spans[0].Name != "duq.node.error" || snap.Spans[0].Error != "AudioRecord read failed (-3)" {
		t.Fatalf("snap = %+v (err=%v)", snap, err)
	}
	if !strings.Contains(logBuf.String(), snap.Spans[0].TraceID) {
		t.Fatalf("log missing trace_id %q: %s", snap.Spans[0].TraceID, logBuf.String())
	}

	var stubVoice struct{ voicev1.VoiceServiceClient }
	nodeCh := nodechannel.New(nil, srv.log)
	srv.initVoiceBrain(setup{}, nodeCh, nil)
	if srv.brain != nil {
		t.Fatal("expected nil brain when voiceClient is nil")
	}
	srv.initVoiceBrain(setup{voiceClient: stubVoice}, nodeCh, nil)
	if srv.brain == nil {
		t.Fatal("expected non-nil brain when voiceClient and nodeCh are provided")
	}

	// Before agent.Start, notifyTokenAlert logs/ignores errNotStarted without ending the server.
	var endedErr error
	srv.end = func(err error) { endedErr = err }
	srv.notifyTokenAlert(t.Context(), telemetry.TokenAlert{
		Engine:          "native",
		Level:           "default",
		EffectiveTokens: 250000,
		Threshold:       200000,
		Multiplier:      1,
		Steps:           4,
		WindowSeconds:   900,
	})
	if endedErr != nil {
		t.Fatalf("notifyTokenAlert before Start ended server: %v", endedErr)
	}
	if !strings.Contains(logBuf.String(), "token watchdog alert") || !strings.Contains(logBuf.String(), "token watchdog notice ignored") {
		t.Fatalf("expected token watchdog logs, got %s", logBuf.String())
	}
}
