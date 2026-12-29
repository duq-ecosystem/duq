## Context

`internal/telemetry.Collector.WrapEngine` already intercepts every `engine.Engine.Step` completion across all `models.Level` entries with a fakeable `Now` clock and records `InputTokens`, `OutputTokens`, and `CacheReadInputTokens`. In `duq`, `dialog.Usage.InputTokens` represents total input tokens (including `CacheReadInputTokens`).

## Goals / Non-Goals

**Goals:**
- Keep token anomaly detection pure and machine-free inside `internal/telemetry/watchdog.go`, communicating outward solely through `TokenAlertFunc func(context.Context, TokenAlert)` (SOLID Single Responsibility + Dependency Inversion).
- Compute effective quota tokens as `max(InputTokens-CacheReadInputTokens, 0) + OutputTokens + CacheReadInputTokens/10` over a rolling `15m` window (`DefaultTokenWarnThreshold = 200000`).
- Guarantee loop-freedom via exponential `1x, 2x, 4x...` milestones within each rolling window: a notice turn triggered at `1x` (`200k`) consumes far less than the `2x` (`400k`) delta and cannot self-oscillate.
- Record `duq.engine.token_alerts` OpenTelemetry counter and `duq.token_alert.multiplier` span attribute, and wire `Collector.SetTokenAlert` in `cmd/duq` to `Agent.Notify`.

**Non-Goals:**
- Aborting or refusing model calls when a threshold is crossed.
- Polling timers, background goroutines, database tables, or new `.env.example` installer prompts.

## Decisions

1. **Synchronous Evaluation on `WrapEngine.Step`:**
   - Evaluated inline at the end of `tracedEngine.Step` when `effective > 0` using `Collector.now()`. Zero background goroutines or `time.Ticker` (`A-18`).
2. **Late Binding via `Collector.SetTokenAlert`:**
   - `cmd/duq` constructs `telemetry.Collector` before `agent.New`; `SetTokenAlert` binds `server.notifyTokenAlert` cleanly once `server.agent` exists, ignoring notices before `agent.Start` completes.
