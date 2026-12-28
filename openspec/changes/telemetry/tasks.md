## Implementation

- [x] Add `GetTelemetry` RPC and telemetry messages to `proto/duq/client/v1/client.proto`, regenerate `internal/gen` and `web/src/gen`, and implement `TelemetryReader` / `WithTelemetry` in `internal/client`.
- [x] Add `InspectTurnTelemetry` and context-aware `slog` correlation in `internal/agent` without adding external imports.
- [x] Create `internal/telemetry` with isolated OTel `TracerProvider` (200-span ring buffer) + `MeterProvider` (`ManualReader`), `slog` handler wrapper, boundary decorators (`WrapEngine`, `WrapSource`, `WrapSpeech`, `RecordTriggerFire`, `WrapHTTP`), `Collector.Snapshot`, and `Collector.Tool`, plus `.golangci.yaml` depguard rules and `AGENTS.md` entry.
- [x] Wire `Collector`, `clientTelemetry`, `WrapSlogHandler`, boundary wrappers, and `telemetry` tool in `cmd/duq`.
- [x] Add `TelemetryScreen` (`#/telemetry`) and `HomeScreen` telemetry card in `web/src/` and rebuild `internal/webapp/dist`.
- [x] Pass `openspec validate --all --strict`, `buf lint/breaking`, `golangci-lint run`, `govulncheck`, `go test -race`, and `npm --prefix web test`.

## Production verification

- [ ] Verify `ClientService.GetTelemetry` returns live production turns, tokens, uptime, and OpenTelemetry spans.
- [ ] Verify Duq calls the `telemetry` tool in chat without an approval card and reports metrics matching `GetTelemetry`.
- [ ] Verify production `duq` container JSON logs carry correlated `trace_id` and `span_id` fields.
