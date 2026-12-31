## Wave 1: Usage contract, Postgres schema, MaskingSpanProcessor, and dead-code cleanup

- [x] 1.1 Extend `internal/dialog.Usage` and `proto/duq/engine/v2/engine.proto` `Usage` with `CacheCreationInputTokens`, `ReasoningOutputTokens`, and `UsageState` (`""` | `"unavailable"`), regenerate `internal/gen`, and enforce `InputTokens >= CacheReadInputTokens + CacheCreationInputTokens` across `native`, `claude`, `antigravity` (`call.answer` lines 616-620; do not add `thoughtTokens` to `OutputTokens`), and `remote`.
- [x] 1.2 Add `internal/migrations/0027_telemetry.sql` creating `telemetry_spans` (indexes: `started_at DESC`, `turn`, `(status, started_at DESC)`; no redundant `(trace_id)` index) and `telemetry_usage` (indexes: `at DESC`, `(task, at DESC)`), and add `DUQ_TELEMETRY_RETENTION_DAYS=14` and `OTEL_EXPORTER_OTLP_ENDPOINT=` to `deploy/.env.example` (`A-10`).
- [x] 1.3 Define narrow persistence interfaces (`<= 5` methods per `A-4`) inside `internal/telemetry`, implement non-blocking batch writer, reader, `dropped_spans`/`dropped_usage` counters, and TTL pruning in `internal/telemetry/postgres` (taking `*pgxpool.Pool` from `cmd/duq/outside.go`), and update `.golangci.yaml` (`only-telemetry` -> `!**/internal/telemetry/**`, catch-all exclusion `!**/internal/telemetry/postgres/*.go`, `telemetry-postgres` / `only-telemetry-postgres`, and `cmd/duq` allowlist).
- [x] 1.4 Implement `MaskingSpanProcessor` (secret redaction + raw base64/media blob stripping) ahead of downstream exporters, and remove the dead `sdkmetric.ManualReader` from `Snapshot` and the default path (`MeterProvider` / metrics instantiated only when opt-in OTLP is enabled).
- [x] 1.5 Wire `internal/telemetry/postgres` into `cmd/duq` (reading `DUQ_TELEMETRY_RETENTION_DAYS` and `OTEL_EXPORTER_OTLP_ENDPOINT` only in `cmd/duq/main.go`), coordinate with PR #704 (`IsError: res.ExitCode != 0` and `rand.Text()` in `bash`/`node_exec`/`node_list_dir`/`nodes_upgrade` without changing `tools.Result` or `tools.Result.Equal`), and verify Wave 1 unit and migration tests.

## Wave 2: Cross-process traceparent, duq-voice events, and unified query API

- [x] 2.1 Add narrow telemetry hooks on `agent.Parts` (`internal/agent/agent.go:48`, zero `internal/telemetry` / `otel` imports) and wire `duq.turn` (`gen_ai.operation.name="invoke_agent"`) -> `duq.engine.step` (`"chat"`) -> `duq.tool.call` (`"execute_tool"`) spans and per-task `telemetry_usage` persistence (`turn`, `compaction`, `ui_task`, `talk`, `approval_notice`) in `cmd/duq`.
- [x] 2.2 Instrument `ui_task` sub-steps (`browser_*`, `screen_*`, `host_exec`) with structured spans/events excluding raw base64 screenshots, and optionally parse `exit_code=<n>` from `bash`/`node_exec` `Content` into `duq.tool.exit_code` span attribute.
- [x] 2.3 Add `otelgrpc` `StatsHandler` propagation across `duq` ↔ `duq-node`, `duq-nest`, and `duq engine`, propagate `_meta.traceparent` in `internal/engine/mcpbridge` (with active-step fallback), add a minimal 15-line local trace `slog.Handler` in `cmd/duq-node` (without widening `only-telemetry`), and update `.golangci.yaml` `depguard` + `docs/architecture.md` `A-3` for `internal/engine/remote`, `internal/nest/daemon`, `internal/nest/link`, `internal/nodes/link`, `internal/engine/mcpbridge`, `internal/voice/brain`, and `cmd/duq-node`.
- [x] 2.4 Extend `proto/duq/voice/v1/voice.proto` additively with `traceparent` (`BrainEvent = 9`, `BrainCommand = 7`) and `repeated TelemetryEvent telemetry_events = 10` (reusing existing `turn_id = 1`) emitted by `duq-voice` (without Python OTel SDK) and persisted into `telemetry_spans` by `internal/voice/brain`.
- [x] 2.5 Update `Collector.Tool()` (`summary`, `failures`, `trace` modes, `limit` vs `span_limit` precedence, unknown `trace_id`/`turn` handling, progressive JSON compaction with `{"truncated":true}` floor), update `proto/duq/client/v1/client.proto` additively (including `ToolTelemetry.p95_duration_ms`, extended token counts, `dropped_spans`, `dropped_usage`, and optional `tasks`), and back `ClientService.GetTelemetry` with persistent `telemetry_spans` and `telemetry_usage`.

## Wave 3: Opt-in OTLP export, integration tests, and CI verification

- [x] 3.1 Wire optional `otlptracehttp` exporter (with explicit `WithEndpointURL(...)`) and OTel `MeterProvider` in `cmd/duq/outside.go` activated only when `OTEL_EXPORTER_OTLP_ENDPOINT` is non-empty, behind `MaskingSpanProcessor`.
- [x] 3.2 Add/update tests holding every `Pipeline:` scenario in `openspec/changes/telemetry-unification/specs/telemetry/spec.md` (including Postgres integration tests in `test/integration`, `golangci-lint`, `buf lint`, `buf breaking`).
- [x] 3.3 Confirm full CI run stays strictly under the 3-minute budget before merge.

## Production verification

- [x] P.1 Deploy to production and verify `telemetry_spans` and `telemetry_usage` populate across chat turn, `bash`, `node_exec`, `ui_task`, compaction, and live `duq-voice` call with matching `trace_id` and non-zero `avg_duration_ms`/`p95_duration_ms` surviving a core restart.
- [x] P.2 Verify `telemetry` tool (`summary`, `failures`, `trace`) in chat returns valid JSON matching `ClientService.GetTelemetry` without an approval card, and verify non-zero `bash`/`node_exec` exit codes show `status="error"` and appear in `mode="failures"` and `Tools[i].Errors`.
- [x] P.3 Confirm no raw secrets or base64 screenshots appear in `telemetry_spans`, `dropped_spans`/`dropped_usage` stay `0` under normal load, and TTL pruning deletes synthetic expired rows cleanly.
- [ ] P.4 Archive `telemetry-unification` after owner approval.
