# Design: Built-in OpenTelemetry Telemetry

## Context

`A-19` specifies OpenTelemetry as the telemetry port without inventing a custom telemetry abstraction, while `A-24` keeps Duq self-contained as one core process (`P-1`) and Postgres (`P-2`). `A-3` forbids adding third-party libraries to `internal/agent` (beyond `errgroup`) and forbids store or adapter imports in `internal/client`. `A-26` requires `ClientService` and model tools to share the same domain action.

## Goals / Non-Goals

- **Goals:**
  - Use `go.opentelemetry.io/otel` (`trace`, `metric`, `sdk/trace`, `sdk/metric`) directly inside `internal/telemetry` with isolated per-collector `TracerProvider` and `MeterProvider` instances (zero global mutable state, safe for `t.Parallel()`).
  - Correlate `slog` JSON logs with `trace_id` and `span_id` whenever `ctx` holds an active span.
  - Combine durable journal aggregates (`events` via `journal.Records`) with live in-process OpenTelemetry spans and sub-step latencies in one shared `Collector.Snapshot`.
- **Non-Goals:**
  - No external OTLP exporters, Grafana/Tempo/VictoriaMetrics/Langfuse dependencies, or new `.env` variables.
  - No database migrations; durable history is derived from the existing `events` table (`A-6`).

## Decisions

1. **Isolated OTel Providers + Bounded Ring Buffer (`internal/telemetry`)**:
   `Collector` owns a dedicated `sdktrace.TracerProvider` wired with a thread-safe circular `spanRing` (`SpanCapacity = 200` by default) implementing `sdktrace.SpanProcessor`, and a dedicated `sdkmetric.MeterProvider` wired with `sdkmetric.ManualReader`. `WrapEngine`, `WrapSource`, `WrapSpeech`, `RecordTriggerFire`, and `WrapHTTP` create standard OTel spans and record OTel counters/histograms.
2. **Journal Decoding Remains in `internal/agent`**:
   `internal/agent.InspectTurnTelemetry(t journal.Turn) TurnTelemetry` decodes `input.received`, `turn.started`, `model.replied`, `context.compacted`, `approval.requested`, `tool.executed`, `turn.finished`, `send.failed`, `answer.undelivered`, `approval.decided`, `fault.noted`, and `engine.awaited` inside `internal/agent` without adding any external dependency. `cmd/duq` adapts `agent.InspectTurnTelemetry` into `telemetry.TurnRecord`.
3. **Boundary Decorators in `cmd/duq`**:
   `cmd/duq` wraps `engine.Engine`, `tools.Source`, `speech.Speech`, trigger wake callbacks, `ClientService` HTTP handler, and `slog.Handler` using `Collector` methods. Stopped contexts (`ctx.Err() != nil`) are marked as canceled rather than operational errors.
4. **Dual-Horizon Snapshot & Shared Action (`A-26`)**:
   `Collector.Snapshot` pages `journal.Records.Turns` backwards until the requested window boundary (`1h`, `24h`, `7d`), merges durable turn/token/tool/failure stats with live OTel engine/tool latency stats and recent spans, and serves both the read-only `telemetry` tool and `ClientService.GetTelemetry`.
