## Context

Duq already uses `go.opentelemetry.io/otel` (`A-19`) inside `internal/telemetry`, storing recent spans and sub-step latency samples in memory and reading durable turn outcomes from `journal.Records` (`events`). `events` stays the immutable conversation source of truth (`A-6`). This design specifies Option 2: standard OTel SDK with two TTL-pruned Postgres tables (`telemetry_spans`, `telemetry_usage`) plus opt-in OTLP HTTP export behind a single `MaskingSpanProcessor`.

## Decisions

### 1. Extended usage model (`dialog.Usage` and `enginev2.Usage`)

Extend `internal/dialog.Usage`:

```go
type Usage struct {
    InputTokens              int64  `json:"input_tokens"`
    OutputTokens             int64  `json:"output_tokens"`
    CacheReadInputTokens     int64  `json:"cache_read_input_tokens"`
    CacheCreationInputTokens int64  `json:"cache_creation_input_tokens,omitempty"`
    ReasoningOutputTokens    int64  `json:"reasoning_output_tokens,omitempty"`
    UsageState               string `json:"usage_state,omitempty"` // "" (reported) | "unavailable"
}
```

Extend `proto/duq/engine/v2/engine.proto` `message Usage` additively (preserving `buf breaking`):

```protobuf
message Usage {
  int64 input_tokens = 1;
  int64 output_tokens = 2;
  int64 cache_read_input_tokens = 3;
  int64 cache_creation_input_tokens = 4;
  int64 reasoning_output_tokens = 5;
  string usage_state = 6;
}
```

Invariant enforced by every adapter and normalizer:

- `InputTokens >= CacheReadInputTokens + CacheCreationInputTokens` (total input includes both cache reads and cache writes; if a provider reports non-overlapping counts, the adapter sums them before returning; negative counts are clamped to zero; if `InputTokens` is still below the cache sum after conversion, it is raised to `CacheReadInputTokens + CacheCreationInputTokens`).
- `UsageState` is `""` when the provider reported token counts, and `"unavailable"` when a call completed or was recorded without reported usage counts. Unmeasured calls are counted separately (`usage_unavailable_count`) instead of silently disguised as zero-token calls.

Per-adapter mapping:

- **`internal/engine/claude`**: Retain `InputTokens = last.InputTokens + last.CacheCreationInputTokens + last.CacheReadInputTokens`, expose `CacheCreationInputTokens = last.CacheCreationInputTokens`, `CacheReadInputTokens = last.CacheReadInputTokens`, `OutputTokens = last.OutputTokens`.
- **`internal/engine/antigravity`**: Extract `cachedWriteTokens` -> `CacheCreationInputTokens` and `thoughtTokens` -> `ReasoningOutputTokens` in `usage(u *acp.Usage)` alongside `cachedReadTokens`; include `CacheCreationInputTokens` inside `InputTokens` sum and subtract all five fields from `before := c.before()` inside `call.answer` (`internal/engine/antigravity/runtime.go:616-620`, called from `prompt()`). Fixture verification confirms `thoughtTokens` is NOT added on top of `totalTokens`: `testdata/tool.jsonl:33` has `4665 + 94284 + 191 = 99140 == totalTokens` with `thoughtTokens = 62`, and `testdata/card.jsonl:32` has `4658 + 95363 + 208 = 100229 == totalTokens` with `thoughtTokens = 123`. Therefore `ReasoningOutputTokens` is exposed separately without adding `thoughtTokens` to `OutputTokens`.
- **`internal/engine/native`**: Extract `prompt_tokens_details.cached_tokens` -> `CacheReadInputTokens`, optional `prompt_tokens_details.cache_creation_tokens` -> `CacheCreationInputTokens` (maintaining the `InputTokens` invariant), and `completion_tokens_details.reasoning_tokens` -> `ReasoningOutputTokens`.
- **`internal/engine/remote`**: Forward all 6 fields losslessly in `toReply` and `fromReply` (`internal/engine/remote/wire.go`).
- **Missing usage**: Keep `engine.ErrNoUsage` where existing engine contracts fail on absent usage; for sub-paths or recorded rows that proceed without usage metadata (`ui_task`, `Brain`, compaction, or fallback records), set `UsageState = "unavailable"` explicitly.

### 2. Postgres schema and TTL retention (`0027_telemetry.sql`)

Add `internal/migrations/0027_telemetry.sql` using `-- +goose Up` / `-- +goose Down`. The immutable `events` table is not modified.

```sql
-- +goose Up
CREATE TABLE telemetry_spans (
    trace_id       text        NOT NULL,
    span_id        text        NOT NULL,
    parent_span_id text        NOT NULL DEFAULT '',
    service        text        NOT NULL,
    name           text        NOT NULL,
    kind           text        NOT NULL DEFAULT '',
    turn           bigint,
    started_at     timestamptz NOT NULL,
    duration_ms    bigint      NOT NULL,
    status         text        NOT NULL,
    error          text        NOT NULL DEFAULT '',
    attributes     jsonb       NOT NULL DEFAULT '{}'::jsonb,
    events         jsonb       NOT NULL DEFAULT '[]'::jsonb,
    PRIMARY KEY (trace_id, span_id)
);

CREATE INDEX telemetry_spans_started_at_idx        ON telemetry_spans (started_at DESC);
CREATE INDEX telemetry_spans_turn_idx              ON telemetry_spans (turn);
CREATE INDEX telemetry_spans_status_started_at_idx ON telemetry_spans (status, started_at DESC);

CREATE TABLE telemetry_usage (
    id                    bigserial   PRIMARY KEY,
    at                    timestamptz NOT NULL,
    trace_id              text        NOT NULL DEFAULT '',
    span_id               text        NOT NULL DEFAULT '',
    turn                  bigint,
    task                  text        NOT NULL,
    engine                text        NOT NULL,
    model                 text        NOT NULL DEFAULT '',
    level                 text        NOT NULL,
    input_tokens          bigint      NOT NULL DEFAULT 0,
    output_tokens         bigint      NOT NULL DEFAULT 0,
    cache_read_tokens     bigint      NOT NULL DEFAULT 0,
    cache_creation_tokens bigint      NOT NULL DEFAULT 0,
    reasoning_tokens      bigint      NOT NULL DEFAULT 0,
    usage_state           text        NOT NULL DEFAULT '',
    duration_ms           bigint      NOT NULL DEFAULT 0,
    status                text        NOT NULL DEFAULT 'ok',
    error                 text        NOT NULL DEFAULT ''
);

CREATE INDEX telemetry_usage_at_idx      ON telemetry_usage (at DESC);
CREATE INDEX telemetry_usage_task_at_idx ON telemetry_usage (task, at DESC);

-- +goose Down
DROP TABLE IF EXISTS telemetry_usage;
DROP TABLE IF EXISTS telemetry_spans;
```

No separate `(trace_id)` index is created because `trace_id` is already the leading prefix of `PRIMARY KEY (trace_id, span_id)`.

`task` values classify every model invocation independently (for example: `"turn"`, `"compaction"`, `"ui_task"`, `"talk"`, `"approval_notice"`, `"eval"`).

Retention:

- Add `DUQ_TELEMETRY_RETENTION_DAYS=14` and `OTEL_EXPORTER_OTLP_ENDPOINT=` to `deploy/.env.example` (`A-10`). Both are read **only** in `cmd/duq/main.go`.
- Pruning runs as bounded TTL housekeeping (`DELETE` of rows older than `now - retention` in batches) on startup and opportunistically on batch flush with a minimum cooldown (e.g., at most once per hour), never blocking request paths and never polling for events (`A-18`).

### 3. `MaskingSpanProcessor`, dual export, and removal of dead `ManualReader`

Place a single `MaskingSpanProcessor` ahead of every downstream exporter (and the in-process ring cache):

- **Secret redaction**: Mask values for sensitive attribute keys (`authorization`, `cookie`, `set-cookie`, `token`, `api_key`, `secret`, `password`, `credential`, `private_key`, and known `DUQ_*_KEY` names) and scrub bearer tokens / `sk-*` / secret-like values inside free-form attribute strings, error messages, and span event attributes.
- **No raw base64 blobs**: Strip `data:image/...;base64,...` URIs, known media keys (`image_url`, `image_base64`, `audio_base64`, `blob`, `screenshot`), and oversized base64-like payloads above a strict byte threshold (replacing them with `"[redacted base64 <n> bytes]"`). Bound individual attribute values so `ui_task` steps and tool arguments never bloat Postgres or OTLP exports.

Downstream exporters registered behind `MaskingSpanProcessor`:

1. **Non-blocking batch Postgres exporter (`internal/telemetry/postgres`)**: Bounded in-memory queues for spans and usage records; background writer flushes batches via the `*pgxpool.Pool` passed from `cmd/duq/outside.go` (`INSERT ... ON CONFLICT (trace_id, span_id) DO NOTHING` for idempotent span writes). When a queue is full, enqueue returns immediately without blocking the caller and increments atomic `dropped_spans` / `dropped_usage` counters surfaced directly in `Snapshot`. `Shutdown(ctx)` drains queued items within `ctx`.
2. **Opt-in OTLP HTTP exporter (`otlptracehttp`)**: Built in `cmd/duq/outside.go` with explicit `otlptracehttp.WithEndpointURL(endpoint)` from the value read in `cmd/duq/main.go` (**only** when `OTEL_EXPORTER_OTLP_ENDPOINT` is non-empty), and passed as an `sdktrace.SpanExporter` into `telemetry.Config`. When empty, zero OTLP exporters, connections, or goroutines are created.

Default metrics decision (remove dead `ManualReader`):

- Remove `sdkmetric.ManualReader` (`c.reader`) and the discarded `c.reader.Collect(ctx, &rm)` call from `internal/telemetry/telemetry.go` and `internal/telemetry/snapshot.go`.
- In the default path (no OTLP endpoint), do NOT allocate a `ManualReader` or dead `MeterProvider`: `dropped_spans`, `dropped_usage`, `duq.node.error`, and `duq.failure_alerts` (`duq.failure_alert.multiplier`) are captured directly in `telemetry_spans` and `Snapshot` fields.
- An OTel `MeterProvider` and metric instruments (`duq.telemetry.dropped`, `duq.node.errors`, `duq.failure_alerts`, step/tool counters and histograms) are instantiated **only** when opt-in OTLP is configured (and passed into `telemetry.Config`).

### 4. Span naming and end-to-end W3C `traceparent` correlation

Configure global W3C `TraceContext` propagation (`propagation.TraceContext{}`) and keep existing span names for 100% compatibility with existing tests, `ClientService`, and Mini App `#/telemetry`, adding standard `gen_ai.operation.name` attributes:

- **Root turn span (`duq.turn`)**: Started per turn via narrow hooks on `agent.Parts` (`internal/agent/agent.go:48`) wired from `cmd/duq`. Sets `gen_ai.operation.name="invoke_agent"`, `duq.turn`, `duq.turn.kind`, `duq.channel`.
- **Model step span (`duq.engine.step`)**: Child of `duq.turn` (or of `ui_task` / `talk` when run independently). Sets `gen_ai.operation.name="chat"`, `gen_ai.system`, `gen_ai.request.model`, `duq.model.level`, `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`, `duq.usage.cache_read_input_tokens`, `duq.usage.cache_creation_input_tokens`, `duq.usage.reasoning_output_tokens`, `duq.usage.state`, and writes one `telemetry_usage` row per call with its `task` attribution.
- **Tool span (`duq.tool.call`)**: Child of `duq.engine.step` (or active parent). Sets `gen_ai.operation.name="execute_tool"`, `gen_ai.tool.name`, `duq.tool.group`, and for `ui_task` records child step spans/events (`browser_*`, `screen_*`, `host_exec` action type, target, duration, status) strictly without raw base64 screenshots.
- **Other boundary spans**: Keep `duq.speech.*`, `duq.trigger.fire`, `duq.client.rpc`, and `duq.node.error` as existing names, parented under any active trace.
- **gRPC propagation (`otelgrpc`)**: Attach `otelgrpc.NewClientHandler()` / `otelgrpc.NewServerHandler()` (`StatsHandler`) on `duq` core ↔ `duq-node` (`NodeService`), `duq-nest` (`NestService`), and `duq engine` (`EngineService`).
- **`mcpbridge` propagation**: Inject/extract W3C `traceparent` via MCP `_meta.traceparent` on `CallToolRequest` inside `internal/engine/mcpbridge`. Because vendor CLIs (`claude`, `antigravity`) may strip `_meta`, `mcpbridge` falls back to the active step's `spanCtx` stored on the bridge `step` so `duq.tool.call` always stays parented under `duq.engine.step`.
- **Correlated logs**: `cmd/duq` (serving `duq`, `duq engine`, and `duq nest`) continues using `telemetry.WrapSlogHandler`. `cmd/duq-node` adds a small (~15-line) local trace-context `slog.Handler` reading `trace.SpanContextFromContext(ctx)` and attaching `trace_id`/`span_id`, keeping `only-telemetry` restricted to `internal/telemetry/**` and `cmd/duq`.

### 5. Shell `exit_code` telemetry (`bash` and `node_exec`, aligned with PR #704)

- Align with open PR #704 (Wave 1B): `bash` (`internal/nest/tools`) and `node_exec` (`internal/nodes/manager`) set `IsError: res.ExitCode != 0` directly — matching the reference pattern in `internal/ui/tools/host_exec.go:78` — and use `rand.Text()` for `node_exec`/`node_list_dir`/`nodes_upgrade` request IDs.
- Do **not** add `ExitCode *int` to `tools.Result` and do **not** modify `tools.Result.Equal`.
- Because `IsError: true` is returned on non-zero exits, `duq.tool.call` automatically records `status="error"`, `Tools[i].Errors` increments, and failed commands appear directly in `mode="failures"` (preserving `DefaultToolFailureThreshold = 3`). In Wave 2, `internal/telemetry` may optionally parse the leading `exit_code=<n>` line from `res.Content` to attach `duq.tool.exit_code` on the span for `bash`/`node_exec`.

### 6. Lightweight `duq-voice` instrumentation (no Python OTel SDK)

Do not add `opentelemetry-sdk` or OTLP exporters to `voice/`. `proto/duq/voice/v1/voice.proto` already has `turn_id = 1` on both `BrainEvent` and `BrainCommand`; extend them additively:

```protobuf
message TelemetryEvent {
  string name = 1;                  // speaker_verified | smart_turn | stt_ms | tts_ttfa_ms | barge_in
  int64 duration_ms = 2;
  bool ok = 3;
  map<string, string> attributes = 4;
  int64 unix_ms = 5;
}

// BrainEvent additions (existing fields 1..8 unchanged, including turn_id = 1):
//   string traceparent = 9;
//   repeated TelemetryEvent telemetry_events = 10;
// BrainCommand additions (existing fields 1..6 unchanged, including turn_id = 1):
//   string traceparent = 7;
```

`internal/voice/brain` extracts `traceparent` (or creates a root trace if absent), threads it into the talker `duq.engine.step` span and any delegated `ask_agent` / `ui_task`, and records each `TelemetryEvent` as child spans/events persisted in `telemetry_spans` (sharing the same `trace_id` and `turn_id`).

### 7. Unified `telemetry` tool and persistent `ClientService.GetTelemetry`

The read-only `telemetry` tool accepts:

- `mode`: `"summary"` (default), `"failures"`, or `"trace"`. Any other value returns `IsError: true` without failing the step.
- `window`: `"1h"`, `"24h"` (default), or `"7d"` (for `summary` and `failures`). Any other value returns `IsError: true`.
- `trace_id` / `turn`: selector for `mode="trace"`. Unknown `trace_id` or `turn` returns `IsError: false` with valid JSON carrying empty `spans` and `usage` arrays (`"found": false`).
- `limit` / `span_limit`: positive integers (`>= 1`, max `200`, default `30`). When both are provided, `limit` governs the mode's primary list (`failures` or `trace` spans) and `span_limit` governs `spans` inside `summary`; when only `span_limit` is provided, it applies as the item cap; invalid values (`< 1`) return `IsError: true`.
- `errors_only`: optional filter for spans inside `summary`.

Responses:

- **`summary`**: Aggregated metrics from `telemetry_usage` and `telemetry_spans` (falling back to journal + in-process ring only when no store is configured) merged with durable journal turn outcomes/compactions: `window`, `generated_at`, `uptime_seconds`, `turns`, `tokens` (`input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_creation_tokens`, `reasoning_tokens`, `usage_unavailable_count`), `tasks`, `engines`, `tools` (with persistent `avg_duration_ms`, `p95_duration_ms`, `max_duration_ms`), `dropped_spans`, `dropped_usage`, `failures`, and recent `spans`.
- **`failures`**: Recent error spans from `telemetry_spans` (`status = 'error'`, including non-zero `bash`/`node_exec` exits) plus categorized turn failures within `window`.
- **`trace`**: Full ordered span tree and matching `telemetry_usage` rows for the requested `trace_id` or `turn`, preserving `parent_span_id`, redacted attributes, and attached voice / `ui_task` events.

Guaranteed valid JSON within `ResultLimit`:

- Replace raw byte slicing (`content[:bound] + "… (cut: ...)"`) with progressive JSON compaction:
  1. Truncate verbose attribute/error strings inside spans and failures.
  2. Shrink `spans`, `failures`, `tools`, and `tasks` slices progressively from the tail while recording `omitted_counts`.
  3. Set `"truncated": true` and marshal again until `len(jsonBytes) <= c.resultLimit`.
  4. Degenerate floor: if even the minimal compacted summary exceeds `ResultLimit`, return `{"truncated":true}` so the output remains syntactically valid JSON.

`ClientService.GetTelemetry` calls the same persistent `Collector.Snapshot` action (`A-26`), returning restart-safe `avg_duration_ms`, `p95_duration_ms`, `max_duration_ms`, extended token counts, and drop counters. `proto/duq/client/v1/client.proto` adds fields additively:

- `TokenTelemetry` & `EngineTelemetry`: `cache_creation_tokens`, `reasoning_tokens`, `usage_unavailable_count`.
- `ToolTelemetry`: `p95_duration_ms`.
- `GetTelemetryResponse`: `dropped_spans`, `dropped_usage`, and optional repeated `tasks` breakdown.

### 8. Architectural boundaries (`A-2`, `A-3`, `A-4`, `A-10`, `.golangci.yaml`)

- **`internal/agent`**: Zero imports of `internal/telemetry` or `go.opentelemetry.io/otel*`. Expose narrow telemetry hooks on `agent.Parts` (`internal/agent/agent.go:48`) implemented and wired in `cmd/duq` to emit `duq.turn`, compaction spans, and `telemetry_usage` rows.
- **`internal/telemetry`**: Zero imports of `github.com/jackc/pgx/v5`, `database/sql`, or network dialers. Define small interfaces (`<= 5` methods each per `A-4`) for span/usage persistence.
- **`internal/telemetry/postgres`**: New adapter package implementing the telemetry persistence interfaces over `*pgxpool.Pool` passed from `cmd/duq/outside.go` and owning TTL housekeeping.
- **`.golangci.yaml` and `docs/architecture.md` (`A-3`) updates**:
  - Update `only-telemetry` to `files: ["!**/internal/telemetry/**", "!**/cmd/duq/*", "!**/test/**"]` (allowing `internal/telemetry/postgres` to import `internal/telemetry`).
  - Exclude `"!**/internal/telemetry/postgres/*.go"` from the catch-all rule (`~line 1482`), add `telemetry-postgres` and `only-telemetry-postgres` rules (restricted to `cmd/duq` and `test/**`), and allow `internal/telemetry/postgres$` in `cmd/duq`.
  - Allow `otelgrpc` / `otel*` imports in `depguard` (and document in `docs/architecture.md` `A-3`) for `internal/engine/remote`, `internal/nest/daemon`, `internal/nest/link`, `internal/nodes/link`, `internal/engine/mcpbridge`, `internal/voice/brain`, and `cmd/duq-node`.
- **`cmd/duq/main.go` and `cmd/duq/outside.go` (`A-10` / `forbidigo`)**:
  - `DUQ_TELEMETRY_RETENTION_DAYS` and `OTEL_EXPORTER_OTLP_ENDPOINT` are read exclusively in `cmd/duq/main.go`.
  - `cmd/duq/outside.go` is the sole place building `*pgxpool.Pool` for `internal/telemetry/postgres` and constructing the optional `otlptracehttp` exporter with explicit `WithEndpointURL(...)` (and optional OTel `MeterProvider`).

## Alternatives Considered

- **ClickHouse / external observability stack**: Rejected — violates operational simplicity (`A-6`, `A-24`), adds heavy containers, RAM overhead, and backup/retention surface on a single-host personal assistant.
- **Storing spans inside `events`**: Rejected — `events` is the append-only conversation truth (`A-6`) and must not be mutated, TTL-pruned, or bloated by high-volume tool/voice/RPC spans.
- **Renaming existing spans (`duq.engine.step` -> `chat`)**: Rejected — breaks existing tests, `ClientService` consumers, and Mini App `#/telemetry` unnecessarily; adding `gen_ai.operation.name` gives standard OTel GenAI semantics without churn.
- **Adding `ExitCode *int` to `tools.Result`**: Rejected — PR #704 already fixes `bash`/`node_exec` via `IsError: res.ExitCode != 0` matching `internal/ui/tools/host_exec.go:78` without touching `tools.Result` or `tools.Result.Equal`.
- **Python OpenTelemetry SDK inside `duq-voice`**: Rejected — adds heavy runtime dependencies and exporter overhead in the real-time audio process (`P-7`); compact `TelemetryEvent` records on `VoiceService.Brain` keep `P-7` lightweight with zero Postgres/OTLP network access.
