## ADDED Requirements

### Requirement: The owner inspects operational telemetry and failures in the Mini App

`HomeScreen` SHALL surface a concise 24h telemetry summary card navigating to `#/telemetry`, and `TelemetryScreen` SHALL display process uptime, turns/latency, token usage and cache hit percentage, per-engine and per-tool metrics, categorized failures, and live OpenTelemetry spans with `1h` / `24h` / `7d` window switching and `All` / `Errors` span filtering.

#### Scenario: Pipeline: Mini App renders TelemetryScreen metrics, failures, spans, and switches windows
- **GIVEN** `ClientService.GetTelemetry` returning turns, tokens, engine/tool stats, a failure entry, and live spans
- **WHEN** the owner opens `#/telemetry`, switches the window to `1h`, and toggles the `Errors` span filter
- **THEN** `TelemetryScreen` displays the metrics, failures, and spans, calls `GetTelemetry` with `window: "1h"`, and filters spans to errors when `Errors` is selected
