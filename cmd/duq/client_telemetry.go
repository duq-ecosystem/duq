package main

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/telemetry"
)

func inspectTurnRecord(t journal.Turn) telemetry.TurnRecord {
	got := agent.InspectTurnTelemetry(t)
	toolsOut := make([]telemetry.TurnToolCall, len(got.Tools))
	for i, tc := range got.Tools {
		toolsOut[i] = telemetry.TurnToolCall{Name: tc.Name, IsError: tc.IsError, ApprovalID: tc.ApprovalID}
	}
	failOut := make([]telemetry.TurnFailure, len(got.Failures))
	for i, f := range got.Failures {
		failOut[i] = telemetry.TurnFailure{Category: f.Category, Message: f.Message, ApprovalID: f.ApprovalID}
	}
	approvalsOut := make([]telemetry.ApprovalTool, len(got.Approvals))
	for i, a := range got.Approvals {
		approvalsOut[i] = telemetry.ApprovalTool{ID: a.ID, Tool: a.Tool}
	}
	return telemetry.TurnRecord{
		Turn:            got.Turn,
		At:              got.At,
		Duration:        got.Duration,
		Kind:            got.Kind,
		Outcome:         got.Outcome,
		Engine:          got.Engine,
		Level:           got.Level,
		InputTokens:     got.InputTokens,
		OutputTokens:    got.OutputTokens,
		CacheReadTokens: got.CacheReadTokens,
		Compactions:     got.Compactions,
		Tools:           toolsOut,
		Failures:        failOut,
		Approvals:       approvalsOut,
	}
}

type clientTelemetry struct {
	collector *telemetry.Collector
}

func (c clientTelemetry) Telemetry(ctx context.Context, window string) (client.TelemetrySnapshot, error) {
	if c.collector == nil {
		return client.TelemetrySnapshot{}, errors.New("telemetry not initialized")
	}
	snap, err := c.collector.Snapshot(ctx, telemetry.Query{
		Window:       window,
		SpanLimit:    30,
		FailureLimit: 20,
	})
	if errors.Is(err, telemetry.ErrInvalidWindow) {
		return client.TelemetrySnapshot{}, client.ErrInvalidTelemetryWindow
	}
	if err != nil {
		return client.TelemetrySnapshot{}, err
	}
	return toClientTelemetry(snap), nil
}

func toClientTelemetry(s telemetry.Snapshot) client.TelemetrySnapshot {
	return client.TelemetrySnapshot{
		Window:        s.Window,
		GeneratedAt:   s.GeneratedAt,
		UptimeSeconds: s.UptimeSeconds,
		Turns: client.TurnTelemetry{
			Total:         s.Turns.Total,
			Answered:      s.Turns.Answered,
			Silent:        s.Turns.Silent,
			Failed:        s.Turns.Failed,
			Compactions:   s.Turns.Compactions,
			AvgDurationMs: s.Turns.AvgDurationMs,
			P95DurationMs: s.Turns.P95DurationMs,
			MaxDurationMs: s.Turns.MaxDurationMs,
		},
		Tokens: client.TokenTelemetry{
			InputTokens:     s.Tokens.InputTokens,
			OutputTokens:    s.Tokens.OutputTokens,
			CacheReadTokens: s.Tokens.CacheReadTokens,
		},
		Engines:  toClientEngines(s.Engines),
		Tools:    toClientTools(s.Tools),
		Failures: toClientFailures(s.Failures),
		Spans:    toClientSpans(s.Spans),
	}
}

func toClientEngines(in []telemetry.EngineStats) []client.EngineTelemetry {
	out := make([]client.EngineTelemetry, len(in))
	for i, e := range in {
		out[i] = client.EngineTelemetry{
			Engine:          e.Engine,
			Level:           e.Level,
			Calls:           e.Calls,
			Errors:          e.Errors,
			InputTokens:     e.InputTokens,
			OutputTokens:    e.OutputTokens,
			CacheReadTokens: e.CacheReadTokens,
			AvgDurationMs:   e.AvgDurationMs,
		}
	}
	return out
}

func toClientTools(in []telemetry.ToolStats) []client.ToolTelemetry {
	out := make([]client.ToolTelemetry, len(in))
	for i, t := range in {
		out[i] = client.ToolTelemetry{
			Name:          t.Name,
			Calls:         t.Calls,
			Errors:        t.Errors,
			AvgDurationMs: t.AvgDurationMs,
			MaxDurationMs: t.MaxDurationMs,
		}
	}
	return out
}

func toClientFailures(in []telemetry.FailureItem) []client.TelemetryFailure {
	out := make([]client.TelemetryFailure, len(in))
	for i, f := range in {
		out[i] = client.TelemetryFailure{
			Turn:     f.Turn,
			At:       f.At,
			Kind:     f.Kind,
			Category: f.Category,
			Message:  f.Message,
		}
	}
	return out
}

func toClientSpans(in []telemetry.SpanItem) []client.TelemetrySpan {
	out := make([]client.TelemetrySpan, len(in))
	for i, sp := range in {
		out[i] = client.TelemetrySpan{
			TraceID:      sp.TraceID,
			SpanID:       sp.SpanID,
			ParentSpanID: sp.ParentSpanID,
			Name:         sp.Name,
			StartedAt:    sp.StartedAt,
			DurationMs:   sp.DurationMs,
			Status:       sp.Status,
			Error:        sp.Error,
			Attributes:   sp.Attributes,
		}
	}
	return out
}
