## Why

Runaway tool/trigger cycles or unexpectedly heavy conversation steps inside `Duq` itself can burn model token quotas silently when no anomaly alert exists. Because `internal/telemetry` already wraps every `engine.Engine` step across all model levels and `Agent.Notify` delivers core notices to the owner in the default channel, adding a SOLID rolling-window token watchdog inside `internal/telemetry` gives the owner immediate awareness of abnormal token burn without adding any separate daemon, polling loop, or mechanical step killer.

## What Changes

- **What is stored:** Nothing new in Postgres (`0` tables, `0` migrations, `0` secrets, `0` `.env.example` variables); rolling-window token counters live in memory inside `telemetry.Collector`.
- **What is deliberately absent:** No separate process or timer/polling goroutine (`A-18`), no automatic turn/step cancellation, and no `.env.example` prompt added to `duq install`.
- Add `TokenAlert`, `TokenAlertFunc`, `DefaultTokenWarnThreshold` (`200000` effective tokens), `DefaultTokenWarnWindow` (`15m`), and `Collector.SetTokenAlert` in `internal/telemetry`, firing at exponential `1x, 2x, 4x...` milestones per rolling window (`uncached_input + output + cache_read/10`) so notice turns themselves never cause an infinite self-notification loop.
- Wire `Collector.SetTokenAlert` in `cmd/duq` (`core.go`) to deliver a concise notice via `Agent.Notify`.

## Capabilities

### Modified Capabilities
- `telemetry`: Add rolling-window exponential token anomaly watchdog in `internal/telemetry` wired to `Agent.Notify` in `cmd/duq`.

## Impact

- Modified packages: `internal/telemetry`, `cmd/duq`.
- Strict `depguard` boundaries preserved (`internal/telemetry` imports zero `internal/agent` or `internal/channel` packages).
