## Why

Duq's current telemetry implementation (`internal/telemetry`) loses critical operational data, resets latency history on every core restart, and leaves cross-process blind spots across voice, UI automation, and host execution:

1. **Token loss across adapters and background paths**: `dialog.Usage` and `duq.engine.v2.Usage` only track `input_tokens`, `output_tokens`, and `cache_read_input_tokens`. `internal/engine/claude` folds `cache_creation_input_tokens` into `InputTokens` and drops it as a distinct count; `internal/engine/antigravity` drops `cachedWriteTokens` and `thoughtTokens`; `internal/engine/native` drops `completion_tokens_details.reasoning_tokens` and any cache-creation counts. Calls inside `ui_task`, `VoiceService.Brain` talker turns, and context compaction are not persisted independently with task attribution, and missing usage cannot be distinguished from measured zero tokens.
2. **Zero `avg_duration_ms` after restart**: `engineSamples`, `toolSamples`, and the 200-span `spanRing` live solely in RAM inside `Collector`. After any deploy or restart, `avg_duration_ms`, `max_duration_ms`, and recent spans drop to zero/empty even though `events` remains intact.
3. **Dead `ManualReader`**: `Collector` constructs `sdkmetric.NewManualReader()` and calls `c.reader.Collect(ctx, &rm)` on every `Snapshot`, then immediately discards `rm` without reading a single metric.
4. **Hidden shell `exit_code` in `bash` and `node_exec`**: Both tools format `exit_code=%d` as plain text inside `tools.Result.Content` while leaving `IsError: false`, so telemetry records failed shell commands as `status="ok"` (aligned with PR #704 setting `IsError: res.ExitCode != 0`, matching `internal/ui/tools/host_exec.go:78`).
5. **Cross-process blind spots**: Neither `EngineService`, `NodeService`, `NestService`, `mcpbridge`, nor `VoiceService.Brain` propagate W3C `traceparent`. `ui_task` sub-steps lack structured span tracing, `duq-voice` emits no timing/decision telemetry (`speaker_verified`, `smart_turn`, `stt_ms`, `tts_ttfa_ms`, `barge_in`), and `duq engine`, `duq nest`, and `duq-node` do not wire trace-correlated `slog` handlers.
6. **Invalid JSON on truncation**: `encodeBounded` slices serialized JSON by UTF-8 byte offset and appends `… (cut: the result was <n> bytes)`, returning unparseable output when a snapshot exceeds `ResultLimit`.

Owner decision: **Option 2 — OpenTelemetry SDK + 2 TTL-pruned tables in existing Postgres (`telemetry_spans`, `telemetry_usage`) + standard opt-in OTLP HTTP export behind `MaskingSpanProcessor`.**

Option 2 fits `A-6`, `A-19`, and `A-24` without introducing ClickHouse, Jaeger, message brokers, or extra containers: Postgres 18 (`P-2`) already exists in the stack, `events` remains immutable and dedicated to conversation truth, derived operational telemetry lives in bounded TTL-pruned tables, and operators who run an external collector can opt in via `OTEL_EXPORTER_OTLP_ENDPOINT`.

## What Changes

- Extend `internal/dialog.Usage` and `proto/duq/engine/v2/engine.proto` `Usage` (additive fields) with `CacheCreationInputTokens`, `ReasoningOutputTokens`, and `UsageState` (`""` | `"unavailable"`), enforcing `InputTokens >= CacheReadInputTokens + CacheCreationInputTokens` across `native`, `claude`, `antigravity`, and `remote`.
- Add migration `internal/migrations/0027_telemetry.sql` creating `telemetry_spans` and `telemetry_usage` with query indexes and TTL pruning controlled by `DUQ_TELEMETRY_RETENTION_DAYS` (default `14`).
- Add `MaskingSpanProcessor` (secret redaction + raw base64/media blob stripping) ahead of two exporters: a non-blocking batch Postgres exporter in `internal/telemetry/postgres` (with `dropped_spans` / `dropped_usage` counters) and an opt-in `otlptracehttp` exporter enabled only when `OTEL_EXPORTER_OTLP_ENDPOINT` is non-empty.
- Remove the dead `sdkmetric.ManualReader` from `Snapshot` and from the default path; instantiate OTel `MeterProvider` / metric instruments only when opt-in OTLP is enabled, while drops, `duq.node.error`, and `duq.failure_alerts` remain captured in `telemetry_spans` and `Snapshot` fields.
- Keep existing span names (`duq.engine.step`, `duq.tool.call`, `duq.node.error`, `duq.trigger.fire`, `duq.speech.*`, `duq.client.rpc`), add root span `duq.turn`, and stamp `gen_ai.operation.name` (`invoke_agent`, `chat`, `execute_tool`) for standard semantics with full backwards compatibility for existing tests, `ClientService`, and Mini App `#/telemetry`.
- Propagate W3C `traceparent` across `duq`, `duq engine`, `duq nest`, and `duq-node` via `otelgrpc`, across `mcpbridge` via `_meta.traceparent` (with active-step fallback), use `telemetry.WrapSlogHandler` inside `cmd/duq` (`duq`, `duq engine`, `duq nest`) and a minimal 15-line local trace `slog.Handler` inside `cmd/duq-node`.
- Keep `duq-voice` free of Python OpenTelemetry SDK dependencies by adding `traceparent` and structured `TelemetryEvent` records (`speaker_verified`, `smart_turn`, `stt_ms`, `tts_ttfa_ms`, `barge_in`) to `VoiceService.Brain` (reusing existing `turn_id = 1`) for persistence in `telemetry_spans`.
- Align `bash` and `node_exec` with PR #704 (`IsError: res.ExitCode != 0`, matching `internal/ui/tools/host_exec.go:78`, and `rand.Text()` request IDs, without changing `tools.Result` or `tools.Result.Equal`); non-zero exit codes appear automatically in `telemetry_spans`, `mode="failures"`, and `Tools[i].Errors` while preserving `DefaultToolFailureThreshold = 3`.
- Evolve the read-only `telemetry` tool into three modes (`summary`, `failures`, `trace`) returning guaranteed valid JSON within `ResultLimit` via progressive compaction, and back `ClientService.GetTelemetry` with persistent `telemetry_spans` and `telemetry_usage` data (adding `p95_duration_ms` to `ToolTelemetry`).
- Enforce strict architectural boundaries in `.golangci.yaml` and `docs/architecture.md` `A-3`: `internal/agent` never imports `internal/telemetry` or `go.opentelemetry.io/otel*` (wired via `agent.Parts` hooks from `cmd/duq`); `internal/telemetry` never imports `pgx`; `internal/telemetry/postgres` is restricted to `cmd/duq` and tests; `DUQ_TELEMETRY_RETENTION_DAYS` and `OTEL_EXPORTER_OTLP_ENDPOINT` are listed in `deploy/.env.example` (`A-10`) and read only in `cmd/duq/main.go`.

## Delivery Waves

- **Wave 1 — Foundation**: Extended `dialog.Usage` / `enginev2.Usage` across all adapters, migration `0027_telemetry.sql`, `internal/telemetry/postgres` non-blocking batch writer/reader with TTL cleanup, `MaskingSpanProcessor`, removal of dead `ManualReader` from the default path, and `.golangci.yaml` `depguard` rules (aligned with PR #704 `bash`/`node_exec` `IsError`).
- **Wave 2 — End-to-end correlation and queries**: `duq.turn` -> `duq.engine.step` -> `duq.tool.call` + `ui_task` sub-steps with `gen_ai.operation.name`, `agent.Parts` hook wiring in `cmd/duq`, `otelgrpc` handlers, `mcpbridge` `_meta.traceparent`, `WrapSlogHandler` in `cmd/duq` and local 15-line trace `slog.Handler` in `cmd/duq-node`, lightweight `duq-voice` `TelemetryEvent`s on `VoiceService.Brain`, unified `telemetry` tool (`summary`/`failures`/`trace` with progressive JSON compaction), and persistent `ClientService.GetTelemetry`.
- **Wave 3 — Verification and rollout**: Opt-in `otlptracehttp` exporter (and OTel `MeterProvider`) wired in `cmd/duq/outside.go` from explicit `cmd/duq/main.go` config, unit and Postgres integration tests, `docs/architecture.md` `A-3` sync, CI 3-minute budget check, deploy, and live production verification.

## Capabilities

### Modified Capabilities
- `telemetry`: Persistent Postgres-backed OpenTelemetry spans and token usage, `MaskingSpanProcessor`, opt-in OTLP export without a dead default `ManualReader`, cross-process W3C `traceparent` correlation (including `duq-voice`, `duq-node`, `duq-nest`, `duq engine`, `mcpbridge`, and `ui_task`), PR #704-aligned `bash`/`node_exec` error visibility, three-mode `telemetry` tool with valid JSON compaction, and strict isolation boundaries.

## Impact

- Zero new Docker services, volumes, or message brokers (`A-6`, `A-19`, `A-24`).
- Additive proto3 changes only in `proto/duq/engine/v2/engine.proto`, `proto/duq/voice/v1/voice.proto`, and `proto/duq/client/v1/client.proto` (`buf breaking` compatible).
- One new SQL migration (`internal/migrations/0027_telemetry.sql`) and two new variables in `deploy/.env.example` (`DUQ_TELEMETRY_RETENTION_DAYS=14`, `OTEL_EXPORTER_OTLP_ENDPOINT=`).
- Adds `otelgrpc` and `otlptracehttp` Go dependencies to `go.mod`; all tests run within the 3-minute CI limit without calling external models or collectors.
