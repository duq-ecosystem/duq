# Change: Built-in OpenTelemetry Telemetry (`telemetry`)

## Why

Duq and its owner need to see what Duq does, how fast each turn and tool call runs, how many tokens and cache reads are consumed, and where failures occur (`DUQ-23`), without deploying external observability infrastructure (`A-24`).

## What Changes

- Instrument core execution boundaries (engine steps, tool calls, speech operations, trigger fires, `ClientService` HTTP RPCs, and `slog` JSON log correlation with `trace_id` and `span_id`) using the standard OpenTelemetry Go API & SDK (`A-19`).
- Provide a dual-horizon `Collector.Snapshot` combining durable journal metrics from Postgres `events` (`1h`, `24h`, `7d`) with live in-process OpenTelemetry spans (bounded ring buffer of the latest 200 spans) and sub-step execution latencies (`A-6`).
- Expose the shared snapshot identically (`A-26`) through a read-only `telemetry` core tool for Duq and a new `ClientService.GetTelemetry` RPC (`proto/duq/client/v1/client.proto`).
- Add a Telemetry summary card on `HomeScreen` and a dedicated `#/telemetry` screen (`TelemetryScreen`) in the Mini App (`web/`).

## Capabilities

### New Capabilities
- `telemetry`: Built-in OpenTelemetry instrumentation, `slog` trace correlation, dual-horizon telemetry snapshot aggregation, and the read-only `telemetry` model tool.

### Modified Capabilities
- `client-interface`: Add `ClientService.GetTelemetry` backed by `client.TelemetryReader` (`Collector.Snapshot`).
- `mini-app`: Add `#/telemetry` (`TelemetryScreen`) and a `HomeScreen` telemetry summary card.

## Impact

- Affected packages: `proto/duq/client/v1`, `internal/gen/duq/client/v1`, `internal/agent`, `internal/telemetry` (new), `internal/client`, `cmd/duq`, `web/src`.
- Configuration & Secrets: Zero new `.env.example` variables, zero `secrets` entries, and zero database migrations.
