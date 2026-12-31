package agent

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
)

func TestInspectTurnTelemetry_AnsweredWithCompactionAndTools(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)
	turn := journal.Turn{
		Events: []journal.Recorded{
			{Event: journal.Event{Seq: 10, Type: "input.received", Data: json.RawMessage(`{"kind":"message","message":{"role":"user","parts":[{"type":"text","content":"hi"}]}}`)}, At: base},
			{Event: journal.Event{Seq: 11, Turn: 10, Type: "turn.started", Data: json.RawMessage(`{}`)}, At: base.Add(10 * time.Millisecond)},
			{Event: journal.Event{Seq: 12, Turn: 10, Type: "context.compacted", Data: json.RawMessage(`{"summary":"s","through":9,"usage":{"input_tokens":500,"output_tokens":50,"cache_read_input_tokens":100}}`)}, At: base.Add(100 * time.Millisecond)},
			{Event: journal.Event{Seq: 13, Turn: 10, Type: "model.replied", Data: json.RawMessage(`{"engine":"native","level":"default","usage":{"input_tokens":300,"output_tokens":40,"cache_read_input_tokens":150},"message":{"role":"assistant","parts":[{"type":"tool_call","id":"c1","name":"telemetry"},{"type":"tool_call_response","id":"c1","name":"telemetry","content":"ok"},{"type":"tool_call","id":"c2","name":"journal"},{"type":"tool_call_response","id":"c2","name":"journal","content":"bad arg","is_error":true},{"type":"text","content":"done"}]}}`)}, At: base.Add(400 * time.Millisecond)},
			{Event: journal.Event{Seq: 14, Turn: 10, Type: "approval.requested", Data: json.RawMessage(`{"id":"ap-1","tool":"srv_act","description":"d","arguments":{}}`)}, At: base.Add(410 * time.Millisecond)},
			{Event: journal.Event{Seq: 15, Turn: 10, Type: "tool.executed", Data: json.RawMessage(`{"id":"ap-1","content":"denied","is_error":true}`)}, At: base.Add(420 * time.Millisecond)},
			{Event: journal.Event{Seq: 16, Turn: 10, Type: "turn.finished", Data: json.RawMessage(`{}`)}, At: base.Add(510 * time.Millisecond)},
			{Event: journal.Event{Seq: 17, Turn: 10, Type: "answer.delivered", Data: json.RawMessage(`{}`)}, At: base.Add(520 * time.Millisecond)},
		},
	}

	got := InspectTurnTelemetry(turn)
	if got.Turn != 10 || got.Kind != "message" || got.Outcome != "answered" || got.Engine != "native" || got.Level != "default" {
		t.Fatalf("InspectTurnTelemetry header = %+v", got)
	}
	if got.Duration != 500*time.Millisecond {
		t.Fatalf("Duration = %v, want 500ms", got.Duration)
	}
	if got.InputTokens != 800 || got.OutputTokens != 90 || got.CacheReadTokens != 250 || got.Compactions != 1 {
		t.Fatalf("tokens/compactions = %+v", got)
	}
	if len(got.Tools) != 3 || got.Tools[0].Name != "srv_act" || !got.Tools[0].IsError ||
		got.Tools[1].Name != "telemetry" || got.Tools[1].IsError ||
		got.Tools[2].Name != "journal" || !got.Tools[2].IsError {
		t.Fatalf("Tools = %+v", got.Tools)
	}
	if len(got.Failures) != 2 || got.Failures[0].Category != "tool" || got.Failures[1].Category != "tool" {
		t.Fatalf("Failures = %+v", got.Failures)
	}
}

func TestInspectTurnTelemetry_FailureCategoriesAndOutcomes(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)

	t.Run("failure categories", func(t *testing.T) {
		t.Parallel()
		turn := journal.Turn{
			Events: []journal.Recorded{
				{Event: journal.Event{Seq: 20, Type: "input.received", Data: json.RawMessage(`{"kind":"trigger"}`)}, At: base},
				{Event: journal.Event{Seq: 21, Turn: 20, Type: "turn.started", Data: json.RawMessage(`{}`)}, At: base},
				{Event: journal.Event{Seq: 22, Turn: 20, Type: "engine.awaited", Data: json.RawMessage(`{"error":"slow"}`)}, At: base},
				{Event: journal.Event{Seq: 23, Turn: 20, Type: "approval.decided", Data: json.RawMessage(`{"id":"a1","status":"unshown","error":"blocked"}`)}, At: base},
				{Event: journal.Event{Seq: 24, Turn: 20, Type: "fault.noted", Data: json.RawMessage(`{"action":"pair","error":"bad"}`)}, At: base},
				{Event: journal.Event{Seq: 25, Turn: 20, Type: "turn.finished", Data: json.RawMessage(`{"error":"engine down"}`)}, At: base.Add(2 * time.Second)},
				{Event: journal.Event{Seq: 26, Turn: 20, Type: "send.failed", Data: json.RawMessage(`{"error":"timeout"}`)}, At: base.Add(3 * time.Second)},
			},
		}
		got := InspectTurnTelemetry(turn)
		if got.Outcome != "send failed" || len(got.Failures) != 5 {
			t.Fatalf("got = %+v", got)
		}
		cats := []string{got.Failures[0].Category, got.Failures[1].Category, got.Failures[2].Category, got.Failures[3].Category, got.Failures[4].Category}
		want := []string{"engine", "approval", "fault", "engine", "delivery"}
		for i := range want {
			if cats[i] != want[i] {
				t.Fatalf("cats = %v, want %v", cats, want)
			}
		}
	})

	t.Run("silent talk and joined", func(t *testing.T) {
		t.Parallel()
		silent := InspectTurnTelemetry(journal.Turn{
			Events: []journal.Recorded{
				{Event: journal.Event{Seq: 30, Type: "input.received", Data: json.RawMessage(`{"kind":"talk"}`)}, At: base},
				{Event: journal.Event{Seq: 31, Turn: 30, Type: "model.replied", Data: json.RawMessage(`{"engine":"native","level":"cheap","usage":{"input_tokens":10,"output_tokens":5},"message":{"role":"assistant","parts":[{"type":"text","content":"NO_REPLY"}]}}`)}, At: base.Add(50 * time.Millisecond)},
				{Event: journal.Event{Seq: 32, Turn: 30, Type: "answer.withheld", Data: json.RawMessage(`{}`)}, At: base.Add(60 * time.Millisecond)},
			},
		})
		if silent.Outcome != "silent" || silent.Level != "cheap" || silent.Duration != 50*time.Millisecond {
			t.Fatalf("silent = %+v", silent)
		}

		joined := InspectTurnTelemetry(journal.Turn{
			Events: []journal.Recorded{
				{Event: journal.Event{Seq: 40, Type: "input.received", Data: json.RawMessage(`{"kind":"message"}`)}, At: base},
				{Event: journal.Event{Seq: 41, Turn: 40, Type: "turn.joined", Data: json.RawMessage(`{"into":39}`)}, At: base},
			},
		})
		if joined.Outcome != "joined" {
			t.Fatalf("joined = %+v", joined)
		}
	})

	t.Run("tool_call unwrapping and cross-turn approval", func(t *testing.T) {
		t.Parallel()
		reqTurn := InspectTurnTelemetry(journal.Turn{
			Events: []journal.Recorded{
				{Event: journal.Event{Seq: 50, Type: "input.received", Data: json.RawMessage(`{"kind":"message"}`)}, At: base},
				{Event: journal.Event{Seq: 51, Turn: 50, Type: "model.replied", Data: json.RawMessage(`{"engine":"native","usage":{"input_tokens":10,"output_tokens":5},"message":{"role":"assistant","parts":[{"type":"tool_call","id":"c1","name":"tool_call","arguments":{"name":"duq-hub_card_list","arguments":{}}},{"type":"tool_call_response","id":"c1","name":"tool_call","content":"ok"},{"type":"tool_call","id":"c2","name":"node_exec","arguments":{"command":"ls"}},{"type":"tool_call_response","id":"c2","name":"node_exec","content":"Confirmation requested"}]}}`)}, At: base},
				{Event: journal.Event{Seq: 52, Turn: 50, Type: "approval.requested", Data: json.RawMessage(`{"id":"50-1","tool":"node_exec","description":"run","arguments":{}}`)}, At: base},
			},
		})
		if len(reqTurn.Tools) != 1 || reqTurn.Tools[0].Name != "duq-hub_card_list" {
			t.Fatalf("reqTurn.Tools = %+v, want [duq-hub_card_list]", reqTurn.Tools)
		}
		if len(reqTurn.Approvals) != 1 || reqTurn.Approvals[0].ID != "50-1" || reqTurn.Approvals[0].Tool != "node_exec" {
			t.Fatalf("reqTurn.Approvals = %+v", reqTurn.Approvals)
		}

		execTurn := InspectTurnTelemetry(journal.Turn{
			Events: []journal.Recorded{
				{Event: journal.Event{Seq: 55, Type: "input.received", Data: json.RawMessage(`{"kind":"approval","approval_id":"50-1","approved":true}`)}, At: base},
				{Event: journal.Event{Seq: 56, Turn: 55, Type: "tool.executed", Data: json.RawMessage(`{"id":"50-1","content":"exit 1","is_error":true}`)}, At: base},
			},
		})
		if len(execTurn.Tools) != 1 || execTurn.Tools[0].Name != "approved_tool" || execTurn.Tools[0].ApprovalID != "50-1" || !execTurn.Tools[0].IsError {
			t.Fatalf("execTurn.Tools = %+v", execTurn.Tools)
		}
		if len(execTurn.Failures) != 1 || execTurn.Failures[0].ApprovalID != "50-1" || execTurn.Failures[0].Message != "exit 1" {
			t.Fatalf("execTurn.Failures = %+v", execTurn.Failures)
		}
	})
}

func TestCommitTalkDurationAndInspectTurnTelemetry(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	a := &Agent{parts: Parts{Journal: j, EngineName: "native"}, ledger: &ledger{}}

	if err := a.CommitTalkDuration(t.Context(), "voice:dur-1", "laptop", "привет", "привет!", false, 420*time.Millisecond, dialog.Usage{}); err != nil {
		t.Fatalf("CommitTalkDuration(420ms) = %v", err)
	}
	if err := a.CommitTalkDuration(t.Context(), "voice:dur-sub", "laptop", "а", "б", false, 500*time.Microsecond, dialog.Usage{}); err != nil {
		t.Fatalf("CommitTalkDuration(500us) = %v", err)
	}
	if err := a.CommitTalk(t.Context(), "voice:dur-0", "laptop", "в", "г", false, dialog.Usage{}); err != nil {
		t.Fatalf("CommitTalk(0) = %v", err)
	}

	turns, err := j.Turns(t.Context(), journal.Query{Limit: 10})
	if err != nil || len(turns) != 3 {
		t.Fatalf("Turns = (%d, %v), want 3", len(turns), err)
	}
	// journal.Turns returns newest first (dur-0, dur-sub, dur-1).
	if got := InspectTurnTelemetry(turns[2]); got.Duration != 420*time.Millisecond {
		t.Fatalf("420ms turn Duration = %v, want 420ms", got.Duration)
	}
	if got := InspectTurnTelemetry(turns[1]); got.Duration != time.Millisecond {
		t.Fatalf("500us turn Duration = %v, want 1ms", got.Duration)
	}
	if got := InspectTurnTelemetry(turns[0]); got.Duration != 0 {
		t.Fatalf("0ms turn Duration = %v, want 0", got.Duration)
	}
	for _, ev := range turns[0].Events {
		if ev.Type == string(modelReplied) && strings.Contains(string(ev.Data), "duration_ms") {
			t.Fatalf("zero duration should be omitted from model.replied: %s", ev.Data)
		}
	}

	// Explicit fallback when duration_ms is absent: finishedAt - startedAt.
	base := time.Date(2026, 12, 31, 6, 0, 0, 0, time.UTC)
	fallback := InspectTurnTelemetry(journal.Turn{
		Events: []journal.Recorded{
			{Event: journal.Event{Seq: 1, Type: "input.received", Data: json.RawMessage(`{"kind":"talk"}`)}, At: base},
			{Event: journal.Event{Seq: 2, Turn: 1, Type: "turn.started", Data: json.RawMessage(`{}`)}, At: base},
			{Event: journal.Event{Seq: 3, Turn: 1, Type: "model.replied", Data: json.RawMessage(`{"engine":"native","level":"cheap","message":{"role":"assistant","parts":[{"type":"text","content":"ok"}]}}`)}, At: base},
			{Event: journal.Event{Seq: 4, Turn: 1, Type: "turn.finished", Data: json.RawMessage(`{}`)}, At: base.Add(350 * time.Millisecond)},
		},
	})
	if fallback.Duration != 350*time.Millisecond {
		t.Fatalf("fallback Duration = %v, want 350ms", fallback.Duration)
	}
}
