package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	nodechannel "github.com/duq-ecosystem/duq/internal/channel/node"
	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/telemetry"
	"github.com/duq-ecosystem/duq/internal/tools"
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

// Pipeline: Core wires failure alerts to Agent.Notify without self-triggering loops
func TestPipelineCoreWiresFailureAlertsToAgentNotifyWithoutSelfTriggeringLoops(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var logBuf bytes.Buffer
		log := slog.New(telemetry.WrapSlogHandler(slog.NewJSONHandler(&logBuf, nil)))

		col, err := telemetry.New(telemetry.Config{
			ToolFailureThreshold: 2,
		})
		if err != nil {
			t.Fatalf("telemetry.New: %v", err)
		}
		defer func() {
			if shutErr := col.Shutdown(t.Context()); shutErr != nil {
				t.Errorf("Shutdown: %v", shutErr)
			}
		}()

		var endedErr error
		srv := &server{
			telemetry: col,
			log:       log,
			agent:     &agent.Agent{},
			end:       func(err error) { endedErr = err },
		}

		// Before agent.Start, notifyFailureAlert logs and ignores errNotStarted without ending the server.
		srv.notifyFailureAlert(t.Context(), telemetry.FailureAlert{
			Category:      "node",
			Subject:       "phone",
			Count:         1,
			Threshold:     1,
			Multiplier:    1,
			WindowSeconds: 900,
			LastError:     "mic disconnected",
		})
		if endedErr != nil {
			t.Fatalf("notifyFailureAlert before Start ended server: %v", endedErr)
		}
		if !strings.Contains(logBuf.String(), "operational failure alert") || !strings.Contains(logBuf.String(), "operational failure notice ignored") {
			t.Fatalf("expected pre-start failure alert logs, got %s", logBuf.String())
		}

		// Full end-to-end synctest loop: operational failure -> SetFailureAlert(srv.notifyFailureAlert) -> Agent.Notify -> observation turn.
		ch := channeltest.New("telegram")
		id := identitytest.New()
		if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
			t.Fatal(err)
		}
		j := journaltest.New()
		telTool, err := col.Tool()
		if err != nil {
			t.Fatal(err)
		}
		wrappedTools := col.WrapSource(staticToolSource{
			list: []tools.Tool{
				telTool,
				{
					Name:        "flaky_mcp",
					Description: "Failing MCP tool",
					InputSchema: json.RawMessage(`{"type":"object"}`),
					Call: func(context.Context, json.RawMessage) (tools.Result, error) {
						return tools.Result{Content: "503 upstream unavailable", IsError: true}, nil
					},
				},
			},
		})

		var step int
		var sawObservationNotice bool
		wrappedEng := col.WrapEngine("native", "gemini-3", "default", enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			step++
			switch step {
			case 1:
				// Startup version greeting turn -> silent.
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY")}, nil
			case 2:
				// Observation notice turn: verify notice header, inspect read-only telemetry, and even invoke flaky_mcp 3 times (must NOT self-loop!).
				last := req.Messages[len(req.Messages)-1].Text()
				sawObservationNotice = strings.Contains(last, "[notice]\n[observation: node/laptop]")
				if res, callErr := req.Tools.Call(ctx, "telemetry", json.RawMessage(`{"window":"1h","errors_only":true}`)); callErr != nil || res.IsError {
					return engine.Reply{}, errors.New("telemetry call failed")
				}
				for range 3 {
					if _, callErr := req.Tools.Call(ctx, "flaky_mcp", json.RawMessage(`{}`)); callErr != nil {
						return engine.Reply{}, callErr
					}
				}
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Laptop microphone failed to initialize.")}, nil
			default:
				return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "unexpected extra turn")}, nil
			}
		}))

		a, err := agent.New(agent.Parts{
			Log:        log,
			Engine:     wrappedEng,
			EngineName: "native",
			Gate:       approval.NewGate(wrappedTools),
			Tools: func(src tools.Source) tools.Provider {
				return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return src.List(ctx) })
			},
			Journal:        j,
			Identity:       id,
			Fits:           func(engine.Request) bool { return true },
			KeepTurns:      2,
			Version:        agent.Version{Name: "1.0.0", Notes: func(string) ([]agent.Note, error) { return nil, nil }},
			DefaultChannel: "telegram",
			Channels:       []channel.Channel{ch.Approvals()},
		})
		if err != nil {
			t.Fatal(err)
		}
		srv.agent = a
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		if err := a.Start(ctx); err != nil {
			t.Fatal(err)
		}
		col.SetFailureAlert(srv.notifyFailureAlert)

		agentDone := make(chan error, 1)
		go func() { agentDone <- a.Run(ctx) }()
		synctest.Wait()

		// Trigger operational node failure -> wakes Duq once via Agent.Notify without recursive loop.
		srv.recordNodeError(ctx, "laptop", "PipeWire capture device disappeared")
		synctest.Wait()

		cancel()
		if err := <-agentDone; err != nil {
			t.Fatal(err)
		}

		if !sawObservationNotice || step != 2 {
			t.Fatalf("sawObservationNotice=%v step=%d, want true and exact 2 steps (greeting + single observation turn)", sawObservationNotice, step)
		}
		if got, want := ch.Calls(), []string{"send 42: Laptop microphone failed to initialize."}; !slices.Equal(got, want) {
			t.Fatalf("channel calls = %q, want %q", got, want)
		}
	})
}

func TestCoreWiresTokenAlertsToAgentNotifyWithoutSelfTriggeringLoops(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var logBuf bytes.Buffer
		log := slog.New(telemetry.WrapSlogHandler(slog.NewJSONHandler(&logBuf, nil)))
		col, err := telemetry.New(telemetry.Config{
			TokenWarnThreshold: 1000,
			TokenWarnWindow:    15 * time.Minute,
		})
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if shutErr := col.Shutdown(t.Context()); shutErr != nil {
				t.Errorf("Shutdown: %v", shutErr)
			}
		}()

		ch := channeltest.New("telegram")
		id := identitytest.New()
		if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
			t.Fatal(err)
		}
		j := journaltest.New()

		var (
			step            int
			sawWatchdogTurn bool
		)
		wrappedEng := col.WrapEngine("antigravity", "gemini-4", "default", enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
			step++
			switch step {
			case 1:
				// Startup version greeting (kind="version").
				return engine.Reply{
					Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY"),
					Usage:   dialog.Usage{InputTokens: 100, OutputTokens: 5},
				}, nil
			case 2:
				// Owner message crosses 1000 effective tokens -> fires 1x token watchdog alert.
				return engine.Reply{
					Message: dialog.TextMessage(dialog.Assistant, "Готово."),
					Usage:   dialog.Usage{InputTokens: 1500, OutputTokens: 50},
				}, nil
			case 3:
				// Resulting kind="notice" [token watchdog] turn burns 5000 uncached tokens (5x threshold!) -> MUST NOT self-trigger 2x/4x!
				last := req.Messages[len(req.Messages)-1].Text()
				sawWatchdogTurn = strings.Contains(last, "[token watchdog] Abnormal token usage")
				return engine.Reply{
					Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY"),
					Usage:   dialog.Usage{InputTokens: 5000, OutputTokens: 10},
				}, nil
			default:
				return engine.Reply{
					Message: dialog.TextMessage(dialog.Assistant, "NO_REPLY"),
					Usage:   dialog.Usage{InputTokens: 5000, OutputTokens: 10},
				}, nil
			}
		}))

		a, err := agent.New(agent.Parts{
			Log:        log,
			Engine:     wrappedEng,
			EngineName: "antigravity",
			Gate:       approval.NewGate(staticToolSource{}),
			Tools: func(src tools.Source) tools.Provider {
				return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return src.List(ctx) })
			},
			Journal:        j,
			Identity:       id,
			Fits:           func(engine.Request) bool { return true },
			KeepTurns:      2,
			Version:        agent.Version{Name: "1.0.0", Notes: func(string) ([]agent.Note, error) { return nil, nil }},
			DefaultChannel: "telegram",
			Channels:       []channel.Channel{ch.Approvals()},
			StartTurn:      startAgentTurn(col),
		})
		if err != nil {
			t.Fatal(err)
		}
		srv := &server{telemetry: col, log: log, agent: a, end: func(error) {}}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		if err := a.Start(ctx); err != nil {
			t.Fatal(err)
		}
		col.SetTokenAlert(srv.notifyTokenAlert)

		agentDone := make(chan error, 1)
		go func() { agentDone <- a.Run(ctx) }()
		synctest.Wait()

		ch.Deliver(channel.Inbound{ID: "m1", Sender: "42", Address: "42", Text: "проверь заметки"})
		synctest.Wait()

		cancel()
		if err := <-agentDone; err != nil {
			t.Fatal(err)
		}
		if !sawWatchdogTurn || step != 3 {
			t.Fatalf("sawWatchdogTurn=%v step=%d, want true and exact 3 steps (greeting + owner turn + 1 non-recursive watchdog notice)", sawWatchdogTurn, step)
		}
	})
}
