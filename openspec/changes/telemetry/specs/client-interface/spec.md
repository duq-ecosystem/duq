## ADDED Requirements

### Requirement: ClientService serves telemetry snapshots through the shared telemetry action

`ClientService` SHALL expose `GetTelemetry(GetTelemetryRequest) returns (GetTelemetryResponse)` authenticated by the launch/node auth interceptor, delegating to `client.TelemetryReader` (`Telemetry(ctx, window)`), mapping `ErrInvalidTelemetryWindow` to `invalid_argument`, and returning `unimplemented` when no reader is configured (`A-26`).

#### Scenario: Pipeline: ClientService GetTelemetry delegates to TelemetryReader and rejects invalid windows
- **GIVEN** `client.Handler` wired with `WithTelemetry` returning a `TelemetrySnapshot` for `"24h"` and `ErrInvalidTelemetryWindow` for `"bad"`
- **WHEN** `GetTelemetry` is called with `"24h"` and `"bad"`
- **THEN** `"24h"` returns the mapped `GetTelemetryResponse` with turns, tokens, engines, tools, failures, and spans, and `"bad"` returns `invalid_argument`

#### Scenario: Owner client fetches live telemetry snapshot from production
- **GIVEN** the production installation with authenticated client credentials
- **WHEN** `ClientService.GetTelemetry` is called with `{"window": "24h"}`
- **THEN** it returns HTTP 200 with live `uptime_seconds`, durable turn/token counts, and recent OpenTelemetry spans
