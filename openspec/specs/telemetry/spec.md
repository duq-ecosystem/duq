# telemetry Specification

## Purpose

The `telemetry` capability instruments Duq with standard OpenTelemetry traces, metrics, and log correlation (`A-19`) and exposes a dual-horizon operational snapshot (durable journal history plus live in-process spans and latencies) to both the owner and Duq itself (`A-6`, `A-24`, `A-26`).

## Requirements

### Requirement: OpenTelemetry spans, metrics, and log correlation across core boundaries

`internal/telemetry` SHALL use the OpenTelemetry Go API and SDK (`go.opentelemetry.io/otel`) with an isolated per-collector `TracerProvider` (bounded ring buffer) and `MeterProvider` (`ManualReader`) to trace engine steps, tool calls, speech calls, trigger fires, and `ClientService` RPCs, and SHALL inject `trace_id` and `span_id` into `slog` records logged with an active span context. Stopped contexts (`ctx.Err() != nil`) SHALL NOT be recorded as operational errors.

#### Scenario: Pipeline: Engine step and child tool calls record correlated OpenTelemetry spans and log trace IDs
- **GIVEN** a `telemetry.Collector` wrapping an `engine.Engine`, a `tools.Source`, and a JSON `slog.Handler`
- **WHEN** `Step` runs on a context and invokes a tool call that logs with `slog.InfoContext`
- **THEN** `duq.engine.step` and child `duq.tool.call` share the same `trace_id`, the tool span's `parent_span_id` equals the engine span's `span_id`, and the JSON log line carries matching `trace_id` and `span_id`

#### Scenario: Pipeline: Stopped context cancellation is not recorded as an operational telemetry error
- **GIVEN** a `telemetry.Collector` wrapping an `engine.Engine` whose `Step` returns `context.Canceled` on an already-canceled context
- **WHEN** `Step` finishes
- **THEN** the `duq.engine.step` span status is not `error`, operational engine error count stays `0`, and `duq.canceled` is recorded

#### Scenario: Pipeline: Span ring buffer retains the newest bounded spans in reverse chronological order
- **GIVEN** a `telemetry.Collector` configured with `SpanCapacity` equal to `3`
- **WHEN** 5 spans complete in order
- **THEN** `Snapshot` returns the 3 newest spans in reverse chronological order (newest first), and `errors_only=true` filters to spans with `status == "error"`

### Requirement: Dual-horizon telemetry snapshot from journal events and live OpenTelemetry state

`Collector.Snapshot` SHALL aggregate durable turns, latencies, token usage, cache reads, per-engine/level stats, per-tool call/error stats, and categorized failures (`engine`, `tool`, `delivery`, `approval`, `fault`) from `journal.Records` over windows `1h`, `24h` (default), and `7d`, merged with live OpenTelemetry process uptime, sub-step latencies, and recent spans. `Collector.Tool` SHALL expose the read-only `telemetry` tool over the same `Snapshot` action with UTF-8 bounded output.

#### Scenario: Pipeline: Telemetry snapshot aggregates durable turn usage, latencies, tool counts, and categorized failures within window
- **GIVEN** a `journal.Records` holding turns inside and outside the `24h` window with answered, silent, compacted, and failed turns across engine, tool, delivery, approval, and fault events
- **WHEN** `Snapshot` is called with window `24h`
- **THEN** only turns within `24h` are counted in `Turns`, `Tokens`, `Engines`, `Tools`, and `Failures` with accurate `avg`/`p95`/`max` durations and categorized failures

#### Scenario: Pipeline: Telemetry tool validates arguments and bounds UTF-8 output
- **GIVEN** `Collector.Tool()` with a tight `ResultLimit` and multi-byte UTF-8 failure messages
- **WHEN** called with an invalid window (`{"window":"30d"}`), invalid `span_limit` (`{"span_limit":0}`), and a valid `{"window":"24h"}` exceeding `ResultLimit`
- **THEN** the first two return tool error results (`IsError: true`) without failing the step, and the third returns valid UTF-8 truncated at `ResultLimit` followed by `… (cut: the result was <n> bytes)`

#### Scenario: Duq inspects its own telemetry in chat without an approval card
- **GIVEN** the production installation after recent turns
- **WHEN** the owner asks Duq in chat to check its own telemetry for the last 24 hours
- **THEN** Duq calls `telemetry` without an approval card and reports turn counts and token usage matching `ClientService.GetTelemetry`

### Requirement: Rolling-window exponential token anomaly watchdog

`internal/telemetry.Collector` SHALL evaluate effective step tokens (`max(input-cache, 0) + output + cache/10`) across a rolling window (`DefaultTokenWarnWindow = 15m`, `DefaultTokenWarnThreshold = 200000`) at exponential `1x, 2x, 4x...` milestones without failing `Step` or polling (`A-18`), stamping `duq.token_alert.multiplier` and invoking `TokenAlertFunc` (wired in `cmd/duq` via `SetTokenAlert` to `Agent.Notify`).

#### Scenario: Pipeline: Rolling-window token watchdog emits exponential alerts without self-triggering loops and resets after window expiry
- **GIVEN** a `telemetry.Collector` configured with `TokenWarnThreshold` and `TokenWarnWindow` wrapping an `engine.Engine` and wired to a `TokenAlertFunc` (including `cmd/duq` `notifyTokenAlert` over `Agent.Notify`)
- **WHEN** engine steps accumulate effective tokens (`max(input-cache, 0) + output + cache/10`) below `1x`, crossing `1x`, staying below `2x` (as during the resulting notice turn), crossing `2x` and `4x`, and then running again after `TokenWarnWindow` elapses
- **THEN** `TokenAlertFunc` fires once at `1x`, does not re-fire below `2x`, fires at `2x` and `4x` with matching `duq.token_alert.multiplier` span attributes without failing `Step`, and resets cleanly to `1x` after `TokenWarnWindow` elapses

### Requirement: Node client error telemetry spans and correlated log records

`Collector.RecordNodeError` SHALL record an OpenTelemetry error span `duq.node.error` with `duq.node.name` and `duq.error.message` attributes and increment `duq.node.errors` so paired desktop and mobile node errors reported over `AudioUp.client_error` appear in `Snapshot` (`Spans`, `errors_only=true`) and correlated `slog` logs.

#### Scenario: Pipeline: Client error reported by a paired node appears in telemetry error spans
- **GIVEN** a `telemetry.Collector` wired to `Brain` receiving `BrainEvent{node: "phone", client_error: "AudioRecord failed to initialize"}`
- **WHEN** `Collector.Snapshot` is queried with `errors_only=true`
- **THEN** `Spans` contains an error span named `duq.node.error` carrying `duq.node.name="phone"` and status message `"AudioRecord failed to initialize"`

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
