# telemetry Specification

## Purpose

The `telemetry` capability instruments Duq with standard OpenTelemetry traces, metrics, and log correlation (`A-19`) and exposes a dual-horizon operational snapshot (durable journal history plus live in-process spans and latencies) to both the owner and Duq itself (`A-6`, `A-24`, `A-26`).

## Requirements

### Requirement: OpenTelemetry spans, metrics, and log correlation across core boundaries

`internal/telemetry` SHALL use `go.opentelemetry.io/otel` with an isolated `TracerProvider` (no default `ManualReader`; `MeterProvider` only with opt-in OTLP), `MaskingSpanProcessor`, and dual exporters to trace `duq.turn`, `duq.engine.step`, `duq.tool.call` (`gen_ai.operation.name`: `invoke_agent`, `chat`, `execute_tool`), speech, triggers, and RPCs, adding `trace_id`/`span_id` to `slog`. Canceled contexts (`ctx.Err() != nil`) SHALL NOT count as errors.

#### Scenario: Pipeline: Engine step and child tool calls record correlated OpenTelemetry spans and log trace IDs
- **GIVEN** a `telemetry.Collector` wrapping an `engine.Engine`, a `tools.Source`, and a JSON `slog.Handler`
- **WHEN** `Step` runs on a context carrying a `duq.turn` parent span and invokes a tool call that logs with `slog.InfoContext`
- **THEN** `duq.turn` (`gen_ai.operation.name="invoke_agent"`), `duq.engine.step` (`"chat"`), and child `duq.tool.call` (`"execute_tool"`) share the same `trace_id`, the tool span's `parent_span_id` equals the engine span's `span_id`, and the JSON log line carries matching `trace_id` and `span_id`

#### Scenario: Pipeline: Stopped context cancellation is not recorded as an operational telemetry error
- **GIVEN** a `telemetry.Collector` wrapping an `engine.Engine` whose `Step` returns `context.Canceled` on an already-canceled context
- **WHEN** `Step` finishes
- **THEN** the `duq.engine.step` span status is not `error`, operational engine error count stays `0`, and `duq.canceled` is recorded

#### Scenario: Pipeline: Span ring buffer retains the newest bounded spans in reverse chronological order
- **GIVEN** a `telemetry.Collector` configured with `SpanCapacity` equal to `3` and no external span store
- **WHEN** 5 spans complete in order
- **THEN** `Snapshot` returns the 3 newest spans in reverse chronological order (newest first), and `errors_only=true` filters to spans with `status == "error"`

### Requirement: Dual-horizon telemetry snapshot from journal events and live OpenTelemetry state

`Collector.Snapshot` and `ClientService.GetTelemetry` SHALL merge `journal.Records` turns with persistent `telemetry_spans` and `telemetry_usage` over `1h`, `24h` (default), and `7d` (in-process ring fallback only without a store) so latencies (including `p95_duration_ms`), token counts, `dropped_spans`/`dropped_usage`, and spans survive restarts. `Collector.Tool` SHALL expose read-only `summary`, `failures`, and `trace` modes returning valid JSON within `ResultLimit`.

#### Scenario: Pipeline: Telemetry snapshot aggregates durable turn usage, latencies, tool counts, and categorized failures within window
- **GIVEN** a `journal.Records` holding turns inside and outside the `24h` window with answered, silent, compacted, and failed turns across engine, tool, delivery, approval, and fault events alongside persisted `telemetry_spans` and `telemetry_usage`
- **WHEN** a new `Collector` instance calls `Snapshot` with window `24h` after restart
- **THEN** only records within `24h` are counted in `Turns`, `Tokens`, `Engines`, `Tools`, and `Failures` with persistent non-zero `avg`/`p95`/`max` durations, drop counts, and categorized failures

#### Scenario: Pipeline: Telemetry tool validates arguments and bounds UTF-8 output
- **GIVEN** `Collector.Tool()` with a tight `ResultLimit` and multi-byte UTF-8 failure messages
- **WHEN** called with invalid `window` (`"30d"`), invalid `mode` (`"bogus"`), invalid `span_limit` (`0`), a valid `{"window":"24h"}` exceeding `ResultLimit`, and a degenerate `ResultLimit` smaller than any summary
- **THEN** invalid arguments return `IsError: true` without failing the step, oversized output compacts progressively into valid UTF-8 JSON within `ResultLimit` with `"truncated": true`, and degenerate limits return `{"truncated":true}`

#### Scenario: Pipeline: Telemetry tool serves summary, failures, and trace modes
- **GIVEN** `Collector.Tool()` backed by persisted spans, error spans (including non-zero shell exit codes), and usage rows across multiple turns
- **WHEN** called with `mode="summary"` (with `limit` and `span_limit`), `mode="failures"`, `mode="trace"` for an existing `trace_id`/`turn`, and `mode="trace"` for an unknown `trace_id`
- **THEN** each mode returns valid JSON (`limit` taking precedence over `span_limit` for the primary list), and an unknown `trace_id`/`turn` returns `IsError: false` with empty `spans`/`usage` and `"found": false`

#### Scenario: Duq inspects its own telemetry in chat without an approval card
- **GIVEN** the production installation after recent turns
- **WHEN** the owner asks Duq in chat to check its own telemetry for the last 24 hours
- **THEN** Duq calls `telemetry` without an approval card and reports turn counts, latencies, and token usage matching `ClientService.GetTelemetry`

### Requirement: Rolling-window exponential token anomaly watchdog

`internal/telemetry.Collector` SHALL evaluate effective step tokens (`max(input-cache, 0) + output + cache/10`) across a rolling window (`DefaultTokenWarnWindow = 15m`, `DefaultTokenWarnThreshold = 1000000`) at exponential `1x, 2x, 4x...` milestones without failing `Step` or polling (`A-18`), stamping `duq.token_alert.multiplier` and invoking `TokenAlertFunc` (`SetTokenAlert` -> `Agent.Notify`), while excluding `kind="notice"` turns from watchdog accumulation and alerting.

#### Scenario: Pipeline: Rolling-window token watchdog emits exponential alerts without self-triggering loops and resets after window expiry
- **GIVEN** a `telemetry.Collector` configured with `TokenWarnThreshold` and `TokenWarnWindow` wrapping an `engine.Engine` and wired to a `TokenAlertFunc` (including `cmd/duq` `notifyTokenAlert` over `Agent.Notify`)
- **WHEN** engine steps accumulate effective tokens (`max(input-cache, 0) + output + cache/10`) below `1x`, crossing `1x`, running a `kind="notice"` turn (even above `2x` tokens), crossing `2x` and `4x` on normal turns, and running again after `TokenWarnWindow` elapses
- **THEN** `TokenAlertFunc` fires once at `1x`, ignores `kind="notice"` turns without self-triggering or inflating the bucket, fires at `2x` and `4x` with matching `duq.token_alert.multiplier` span attributes without failing `Step`, and resets cleanly to `1x` after `TokenWarnWindow` elapses

### Requirement: Node client error telemetry spans and correlated log records

`Collector.RecordNodeError` SHALL record an OpenTelemetry error span `duq.node.error` with `duq.node.name` and `duq.error.message` persisted in `telemetry_spans` (and increment `duq.node.errors` only when opt-in OTLP metrics are enabled) so paired desktop and mobile node errors reported over `AudioUp.client_error` appear in `Snapshot` (`Spans`, `errors_only=true`) and correlated `slog` logs.

#### Scenario: Pipeline: Client error reported by a paired node appears in telemetry error spans
- **GIVEN** a `telemetry.Collector` wired to `Brain` receiving `BrainEvent{node: "phone", client_error: "AudioRecord failed to initialize"}`
- **WHEN** `Collector.Snapshot` is queried with `errors_only=true`
- **THEN** `Spans` contains an error span named `duq.node.error` carrying `duq.node.name="phone"` and status message `"AudioRecord failed to initialize"`

### Requirement: Event-driven rolling-window exponential operational failure observer

`internal/telemetry.Collector` SHALL observe failures without polling (`A-18`) over `DefaultFailureWarnWindow = 15m` per `(category, subject)` at `1x, 2x, 4x...` (threshold `1` for `node`, `speech`, `trigger`, non-`default` `engine`; `DefaultToolFailureThreshold = 3` for `tool`), stamping `duq.failure_alert.multiplier` on `telemetry_spans` (incrementing `duq.failure_alerts` only with opt-in OTLP metrics) and invoking `FailureAlertFunc` with `[observation: <category>/<subject>]` `FormatNotice()`.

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

### Requirement: Exact token usage accounting across engine adapters, ui_task, Brain, and compaction

`dialog.Usage` and `duq.engine.v2.Usage` SHALL add `CacheCreationInputTokens`, `ReasoningOutputTokens`, and `UsageState` (`""` | `"unavailable"`), enforcing `InputTokens >= CacheReadInputTokens + CacheCreationInputTokens` across `native`, `claude`, `antigravity`, and `remote`. Primary turns, `ui_task`, `VoiceService.Brain`, and compaction SHALL persist `telemetry_usage` rows by `task`, marking absent counts `"unavailable"`.

#### Scenario: Pipeline: Usage invariant and extended token fields survive all engine adapters and remote transport
- **GIVEN** provider responses with cache read, cache creation, and reasoning token counts for `native`, `claude`, `antigravity`, and `remote`
- **WHEN** each adapter converts its response into `engine.Reply` and forwards it through `engine/remote`
- **THEN** `CacheCreationInputTokens` and `ReasoningOutputTokens` are preserved losslessly (including `antigravity` `call.answer` deltas without double-counting `thoughtTokens` into `OutputTokens`) and `InputTokens >= CacheReadInputTokens + CacheCreationInputTokens` holds for every reply

#### Scenario: Pipeline: Missing provider usage is marked unavailable and persisted per task
- **GIVEN** a `telemetry.Collector` wired to a persistent usage store covering `turn`, `compaction`, `ui_task`, and `talk` invocations
- **WHEN** invocations complete both with reported token counts and without reported usage
- **THEN** each invocation persists one `telemetry_usage` row with matching `task`, unmeasured calls store `usage_state="unavailable"`, and `Snapshot` reports `usage_unavailable_count` distinctly from zero-token usage

### Requirement: Persistent Postgres telemetry tables, MaskingSpanProcessor, TTL retention, and opt-in OTLP export

`0027_telemetry.sql` SHALL create `telemetry_spans` and `telemetry_usage` with required indexes (no redundant `(trace_id)` index), leaving `events` immutable. `MaskingSpanProcessor` SHALL redact secrets and base64 media before exporting to non-blocking `internal/telemetry/postgres` (`dropped_spans`/`dropped_usage`) and opt-in `otlptracehttp` (only if `OTEL_EXPORTER_OTLP_ENDPOINT` is non-empty). Rows older than `DUQ_TELEMETRY_RETENTION_DAYS` (default `14`) SHALL be pruned asynchronously.

#### Scenario: Pipeline: MaskingSpanProcessor redacts secrets and strips raw base64 payloads before dual export
- **GIVEN** a `MaskingSpanProcessor` wrapping an in-memory capture exporter and spans containing bearer tokens, API key attributes, `data:image/jpeg;base64,...`, and oversized base64 `ui_task` screenshots
- **WHEN** the spans complete
- **THEN** exported attributes, errors, and events contain redacted secret placeholders and no raw base64 media payloads while preserving non-sensitive operational fields

#### Scenario: Pipeline: Batch Postgres exporter persists spans and usage across restarts, tracks drops, and prunes expired rows
- **GIVEN** `internal/telemetry/postgres` backed by Postgres with a bounded queue and configured retention window
- **WHEN** spans and usage rows are enqueued (including overflowing the queue under burst load), flushed across a restart, and pruned with rows older than the retention window
- **THEN** non-dropped rows persist idempotently in `telemetry_spans` and `telemetry_usage`, overflow never blocks callers and increments `dropped_spans`/`dropped_usage`, and expired rows are deleted while recent rows remain

#### Scenario: Pipeline: OTLP exporter activates only when OTEL_EXPORTER_OTLP_ENDPOINT is non-empty
- **GIVEN** core telemetry setup invoked from `cmd/duq/main.go` and `cmd/duq/outside.go` once with `OTEL_EXPORTER_OTLP_ENDPOINT=""` and once with a test collector URL
- **WHEN** spans complete and flush
- **THEN** empty config initializes zero OTLP exporters or default `ManualReader`s, while a non-empty endpoint exports masked spans via explicit `otlptracehttp.WithEndpointURL`

### Requirement: Cross-process W3C traceparent correlation and lightweight duq-voice lifecycle events

Duq SHALL propagate W3C `traceparent` across `duq`, `duq engine`, `duq nest`, and `duq-node` via `otelgrpc`, across `mcpbridge` via `_meta.traceparent` (active-step fallback), using `WrapSlogHandler` in `cmd/duq` and a minimal local trace `slog.Handler` in `cmd/duq-node`. `duq-voice` SHALL avoid Python OTel SDK dependencies, sending `traceparent` and `TelemetryEvent` records alongside existing `turn_id` over `VoiceService.Brain` for `telemetry_spans`.

#### Scenario: Pipeline: W3C traceparent correlates core, gRPC peers, mcpbridge tools, and slog records
- **GIVEN** an active `duq.engine.step` span calling across `otelgrpc` to a peer service and invoking an `mcpbridge` tool call both with and without `_meta.traceparent`
- **WHEN** the RPC and tool execute and emit `slog` records
- **THEN** peer handlers, `duq.tool.call` spans, and daemon log lines share the same `trace_id`

#### Scenario: Pipeline: VoiceService.Brain propagates traceparent and persists structured duq-voice lifecycle events
- **GIVEN** `internal/voice/brain` connected to a fake `VoiceService.Brain` emitting `BrainEvent` with `turn_id`, `traceparent`, and `speaker_verified`, `smart_turn`, `stt_ms`, `tts_ttfa_ms`, and `barge_in` `TelemetryEvent` records
- **WHEN** the voice turn executes
- **THEN** the talker `duq.engine.step` span and persisted `telemetry_spans` voice events share the same `trace_id` and `turn_id` without any Python OpenTelemetry SDK import in `voice/`

### Requirement: Shell exit code telemetry for bash and node_exec

Aligned with PR #704 and `internal/ui/tools/host_exec.go:78`, `bash` (`internal/nest/tools`) and `node_exec` (`internal/nodes/manager`) SHALL return `IsError: res.ExitCode != 0` with `exit_code=%d` preserved in `Content` and zero changes to `tools.Result` or `tools.Result.Equal`, surfacing non-zero exits in `telemetry_spans`, `mode="failures"`, and `Tools[i].Errors` with `DefaultToolFailureThreshold = 3`.

#### Scenario: Pipeline: Non-zero bash and node_exec exit codes surface as error spans and tool errors
- **GIVEN** a `telemetry.Collector` wrapping `bash` and `node_exec`
- **WHEN** each tool completes with `exit_code=0` and later completes with `exit_code=1`
- **THEN** `exit_code=0` returns `IsError: false` and `status="ok"`, while `exit_code=1` returns `IsError: true`, records `status="error"` in `telemetry_spans`, increments `Tools[i].Errors`, and appears in `mode="failures"`

### Requirement: Telemetry architectural isolation boundaries

`internal/agent` SHALL NOT import `internal/telemetry` or `go.opentelemetry.io/otel*`, receiving narrow hooks on `agent.Parts` from `cmd/duq`. `internal/telemetry` SHALL NOT import `github.com/jackc/pgx/v5` or `database/sql`; `internal/telemetry/postgres` SHALL be restricted to `cmd/duq` and tests, and `DUQ_TELEMETRY_RETENTION_DAYS` / `OTEL_EXPORTER_OTLP_ENDPOINT` SHALL be listed in `deploy/.env.example` and read only in `cmd/duq/main.go`.

#### Scenario: Pipeline: Linter keeps internal/agent free of telemetry and internal/telemetry free of pgx
- **GIVEN** `.golangci.yaml` `depguard` rules for `agent`, `telemetry`, `only-telemetry`, `telemetry-postgres`, `only-telemetry-postgres`, and `otelgrpc` peer packages
- **WHEN** `golangci-lint run` executes across the repository
- **THEN** `internal/agent` cannot import `internal/telemetry` or `go.opentelemetry.io/otel*`, `internal/telemetry` cannot import `pgx` or `database/sql`, and `internal/telemetry/postgres` is restricted to `cmd/duq` and `test/**`
