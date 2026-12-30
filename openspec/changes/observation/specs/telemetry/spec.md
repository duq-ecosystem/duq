## ADDED Requirements

### Requirement: Event-driven rolling-window exponential operational failure observer

`internal/telemetry.Collector` SHALL observe operational failures without polling (`A-18`) over `DefaultFailureWarnWindow = 15m` per `(category, subject)` at `1x, 2x, 4x...` milestones (threshold `1` for `node`, `speech`, `trigger`, and non-`default` `engine`; `DefaultToolFailureThreshold = 3` for `tool`), recording `duq.failure_alerts` and `duq.failure_alert.multiplier` and invoking `FailureAlertFunc` (`SetFailureAlert`) with `[observation: <category>/<subject>]` `FormatNotice()`.

#### Scenario: Pipeline: Failure observer emits exponential alerts across operational boundaries and resets after window expiry
- **GIVEN** a `telemetry.Collector` configured with `FailureWarnWindow` and wired to a `FailureAlertFunc`
- **WHEN** operational errors occur on `RecordNodeError` (`threshold=1`), `WrapSpeech` (`threshold=1`), `RecordTriggerFire` (`threshold=1`), `WrapEngine` at `level="cheap"` (`threshold=1`) and `level="default"` (ignored), and `WrapSource` (`threshold=3`) across `1x`, `2x`, and `4x` milestones and again after `FailureWarnWindow` elapses
- **THEN** `FailureAlertFunc` fires only at exponential milestones per isolated `(category, subject)` key with `[observation: <category>/<subject>]` notices, `duq.failure_alerts` and `duq.failure_alert.multiplier` record each fired milestone, `level="default"` engine errors emit no `FailureAlert`, and expired buckets reset cleanly to `1x`

### Requirement: Failure observer ignores canceled contexts and suppresses observation-turn loops

`internal/telemetry.Collector` SHALL NOT count canceled contexts (`ctx.Err() != nil`) as operational failures, and `WrapEngine` steps (and all child calls running in their `spanCtx`) servicing an `[observation:` notice turn SHALL suppress `FailureAlert` emission so notice handling never triggers recursive failure alerts.

#### Scenario: Pipeline: Failure observer ignores canceled contexts and suppresses alerts during observation notice turns
- **GIVEN** a `telemetry.Collector` wired to a `FailureAlertFunc` wrapping an `engine.Engine`, `tools.Source`, and `speech.Speech`
- **WHEN** calls fail on a canceled context (`ctx.Err() != nil`), and an engine step servicing a `[notice]\n[observation: ...]` turn invokes failing tools, speech operations, and nested non-default engine steps on its `spanCtx`, followed by a normal owner turn
- **THEN** canceled calls and all failures inside the `[observation:` turn emit zero `FailureAlert` callbacks, whereas operational failures on subsequent normal turns (including after owner messages mentioning `[observation:`) emit alerts normally
