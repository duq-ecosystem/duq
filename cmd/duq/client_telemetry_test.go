package main

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/client"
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
