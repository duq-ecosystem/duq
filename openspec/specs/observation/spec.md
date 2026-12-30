# observation Specification

## Purpose

The `observation` capability wakes Duq on exponential rolling-window operational failure milestones across paired nodes, speech, triggers, non-default model levels, and repeatedly failing tools or connectors (`A-1`, `A-7`, `A-18`, `A-19`) so Duq proactively reports breakage to its owner in plain words without polling or self-triggering loops.

## Requirements

### Requirement: Proactive operational failure notices and persona protocol

Duq SHALL wire `telemetry.Collector.SetFailureAlert` in `cmd/duq` to log correlated warnings and enqueue `alert.FormatNotice()` via `Agent.Notify` (`A-1`, `A-7`), and `internal/persona` SHALL document `[observation: ...]` under `# Protocol` within `persona.MaxAgentBytes = 3600` so Duq checks read-only `telemetry` when needed and briefly tells the owner in plain words what broke and what matters, or replies `NO_REPLY` when the event is noise or already reported.

#### Scenario: Pipeline: Compiled Agent persona documents observation protocol within MaxAgentBytes
- **GIVEN** `persona.Capabilities` with all runtime capabilities enabled and the core's `persona.Marks`
- **WHEN** `persona.Compile` builds `Compiled.Agent`
- **THEN** `len(Compiled.Agent)` is at most `3600` bytes and `# Protocol` documents `[observation: ...]` instructing Duq to check read-only `telemetry` if needed and report plainly what broke or reply `NO_REPLY`

#### Scenario: Pipeline: Core wires failure alerts to Agent.Notify without self-triggering loops
- **GIVEN** a running core `Agent` and `telemetry.Collector` wired with `SetFailureAlert(srv.notifyFailureAlert)`
- **WHEN** an operational failure crosses its milestone and triggers an `[observation: <category>/<subject>]` notice turn during which a tool call also errors
- **THEN** the alert is logged with trace correlation and delivered to `Agent.Notify`, the observation turn's child tool error emits no recursive `FailureAlert`, and the owner receives Duq's single report in the default channel

#### Scenario: Duq notices an operational failure and reports it to the owner
- **GIVEN** the production installation deployed on `master`
- **WHEN** an operational failure milestone occurs (or repeated tool errors trigger `[observation: tool/<name>]`)
- **THEN** Duq wakes on the `[observation: ...]` notice without entering a loop and reports plainly to the owner (or withholds redundant noise via `NO_REPLY`)
