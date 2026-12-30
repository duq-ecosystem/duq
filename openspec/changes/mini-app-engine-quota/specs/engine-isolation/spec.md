## MODIFIED Requirements

### Requirement: The service EngineService of the package duq.engine.v2
`proto/duq/engine/v2/engine.proto` SHALL declare `EngineService` with `Run` (a stream of `RunRequest` — `RunStart`, `ToolResult`, or joining `Message` — to `RunResponse` — watched `Message`, `ToolCall`, `Reply`, or text-only `Failure`, delivering joining messages in order while accepting tool results) and `GetQuota` (`GetQuotaRequest` to `GetQuotaResponse` carrying `supported` and `QuotaGroup` buckets).

#### Scenario: Pipeline: A provider that lists no tool offers none to the served engine
- **GIVEN** an engine served over gRPC, and a request whose provider lists no tool
- **WHEN** a step is called through the client
- **THEN** the served engine's request has no provider

#### Scenario: Pipeline: A message and a tool's result cross the service together
- **GIVEN** an engine served over gRPC whose step calls a tool
- **WHEN** messages arrive while the tool runs, and the engine takes them after the tool's result
- **THEN** the engine is given the result and every message whole and in order, and the client's reply says how many the
  model read

## ADDED Requirements

### Requirement: Antigravity adapter queries subscription quota
`internal/engine/antigravity.Adapter` SHALL expose `Quota` executing `<runtime> usage --json` with the adapter's three-variable environment (`HOME`, `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1`, `AGY_CLI_AUTO_COMPACT_OVERRIDE=100%`), parsing quota groups and buckets (`id`, `name`, `description`, `window`, clamped `remaining_fraction`, `reset_time`), and `remote.Server` SHALL serve it over `EngineService.GetQuota`.

#### Scenario: Pipeline: Antigravity adapter parses subscription quota and forwards it over EngineService
- **GIVEN** a mock `agy` executable answering `usage --json` with `Gemini Models` (`5h` and `weekly` buckets) and `remote.NewLevelPoolsServer` configured with `remote.WithQuota`
- **WHEN** `antigravity.Quota` runs and `remote.Client.Quota` queries `EngineService.GetQuota` over `bufconn` (both with and without `WithQuota`)
- **THEN** `antigravity.Quota` runs `usage --json` with the exact three environment variables, parses the groups and clamped fractions, `Client.Quota` returns `supported: true` with the mapped groups when configured, and returns `supported: false` when unconfigured
