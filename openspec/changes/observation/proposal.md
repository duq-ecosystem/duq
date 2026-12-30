# Proposal: observation

## Summary

Deliver the `observation` capability (*"Duq notices its own failures and reports them to the owner"*) by adding an event-driven, rolling-window exponential operational failure observer (`FailureAlert`, `FailureAlertFunc`, `SetFailureAlert`, `duq.failure_alerts`) in `internal/telemetry` (`A-18`, `A-19`), documenting `[observation: ...]` under `# Protocol` in `internal/persona/agent.md` within `MaxAgentBytes = 3600`, and wiring `s.telemetry.SetFailureAlert(s.notifyFailureAlert)` to `Agent.Notify` in `cmd/duq/core.go` (`A-1`, `A-7`) with strict cancellation and self-loop suppression.

## Motivation

Primary turn failures (`WrapEngine` at `level == "default"`) and failed message deliveries (`send.failed`) are already surfaced on the turn itself, whereas asynchronous and internal operational failures — paired node client errors (`RecordNodeError`), `duq-voice` RPC errors (`WrapSpeech`), trigger and connector signal wake failures (`RecordTriggerFire`), internal model-level errors (`WrapEngine` at `level != "default"`, such as live voice `cheap` or `ui_task`), and repeatedly failing tools or MCP connectors (`WrapSource`) — previously recorded OpenTelemetry error spans without proactively waking Duq to tell the owner. Adding a non-polling exponential rolling-window detector over those existing telemetry boundaries lets Duq notice real operational breakage once, inspect `telemetry` if needed, and report plainly to the owner (or stay silent with `NO_REPLY` on noise) without flooding the chat or entering self-triggering alert loops.

## What is stored and what is deliberately absent

- **Stored in Postgres (`A-6`, `A-7`)**: Nothing new in schema — zero new tables, columns, migrations, secrets, or `.env.example` variables. When a failure milestone fires while the agent is running, `Agent.Notify` appends a standard `input.received` (`kind: "notice"`) event to the existing `events` journal table.
- **In-process state**: Ephemeral rolling-window failure counters per `(category, subject)` live in `telemetry.Collector` alongside `tokenWatchdog` (bounded to active keys in a `15m` window; never persisted across restarts per `AGENTS.md`).
- **Deliberately absent**: No background polling goroutine or timer (`A-18`), no duplicate alerts for `WrapEngine` `level == "default"` (already handled by turn failure reporting), no alerts on canceled contexts (`ctx.Err() != nil`), and no alert emission from engine steps (or child calls in their `spanCtx`) that service an `[observation: ...]` notice turn itself.

## Size budget

- `internal/telemetry`: +150..225 working lines, +350..430 test lines.
- `internal/persona`: net <= 0 bytes on compiled `Agent` contour (`<= 3600` bytes), +20..40 test lines.
- `cmd/duq`: +10..25 working lines, +120..160 test lines.
