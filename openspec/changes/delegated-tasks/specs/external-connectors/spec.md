## MODIFIED Requirements

### Requirement: An address names its transport

An `https://` address that is neither a shipped server's nor a registry server's SHALL be proposed over `sse` when
its path ends in `/sse`, and over `streamable-http` otherwise; its card SHALL name that transport. Once connected,
a `streamable-http` address whose server presents a valid A2A Agent Card at `/.well-known/agent-card.json` SHALL be
kept with the transport `a2a`.

#### Scenario: Pipeline: An address is connected over the transport its path names
- **WHEN** `connectors_connect` is called with `https://srv.test/sse` and with `https://srv.test/mcp`
- **THEN** the cards end with `(sse)` and `(streamable-http)`, and each server's tools are read over that transport

### Requirement: The adapters of the connectors are imported by the composition root alone

`internal/connectors/manager`, `internal/connectors/a2a`, `internal/connectors/mcp` and `internal/connectors/registry`
SHALL be imported only by `cmd/duq` (and `manager` by `internal/client` tests); `internal/connectors/postgres` only by
`cmd/duq` and `test/integration`; `internal/connectors/connectorstest` only by test files. No package under
`internal/connectors` SHALL import another one of them but `internal/connectors`.

#### Scenario: Pipeline: No package but the composition root imports an adapter of the connectors
- **WHEN** `golangci-lint run` checks the repository
- **THEN** `depguard` reports nothing: the strict list of no package but `cmd/duq` allows the manager, the clients
  of the servers or the client of the registry, and `connectorstest` is allowed to test files only
