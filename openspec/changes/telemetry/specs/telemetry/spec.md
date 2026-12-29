## ADDED Requirements

### Requirement: Rolling-window exponential token anomaly watchdog

`internal/telemetry.Collector` SHALL evaluate effective step tokens (`max(input-cache, 0) + output + cache/10`) across a rolling window (`DefaultTokenWarnWindow = 15m`, `DefaultTokenWarnThreshold = 200000`) at exponential `1x, 2x, 4x...` milestones without failing `Step` or polling (`A-18`), stamping `duq.token_alert.multiplier` and invoking `TokenAlertFunc` (wired in `cmd/duq` via `SetTokenAlert` to `Agent.Notify`).

#### Scenario: Pipeline: Rolling-window token watchdog emits exponential alerts without self-triggering loops and resets after window expiry
- **GIVEN** a `telemetry.Collector` configured with `TokenWarnThreshold` and `TokenWarnWindow` wrapping an `engine.Engine` and wired to a `TokenAlertFunc` (including `cmd/duq` `notifyTokenAlert` over `Agent.Notify`)
- **WHEN** engine steps accumulate effective tokens (`max(input-cache, 0) + output + cache/10`) below `1x`, crossing `1x`, staying below `2x` (as during the resulting notice turn), crossing `2x` and `4x`, and then running again after `TokenWarnWindow` elapses
- **THEN** `TokenAlertFunc` fires once at `1x`, does not re-fire below `2x`, fires at `2x` and `4x` with matching `duq.token_alert.multiplier` span attributes without failing `Step`, and resets cleanly to `1x` after `TokenWarnWindow` elapses
