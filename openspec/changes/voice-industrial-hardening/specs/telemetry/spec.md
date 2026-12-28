## ADDED Requirements

### Requirement: Node client error telemetry spans and correlated log records

`Collector.RecordNodeError` SHALL record an OpenTelemetry error span `duq.node.error` with `duq.node.name` and `duq.error.message` attributes and increment `duq.node.errors` so paired desktop and mobile node errors reported over `AudioUp.client_error` appear in `Snapshot` (`Spans`, `errors_only=true`) and correlated `slog` logs.

#### Scenario: Pipeline: Client error reported by a paired node appears in telemetry error spans
- **GIVEN** a `telemetry.Collector` wired to `Brain` receiving `BrainEvent{node: "phone", client_error: "AudioRecord failed to initialize"}`
- **WHEN** `Collector.Snapshot` is queried with `errors_only=true`
- **THEN** `Spans` contains an error span named `duq.node.error` carrying `duq.node.name="phone"` and status message `"AudioRecord failed to initialize"`
