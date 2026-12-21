## Why

The owner asked to bring the project to SOLID. `internal/connectors`, which holds what the owner does with the
connected MCP servers, names its two clients by their concrete types: the manager takes `*mcp.Client` and
`*registry.Client`, and the values it works with (a server, a tool's definition, a catalogue entry and its header, a
sign-in, the two errors of a call) are declared in the packages of those clients. The policy depends on its adapters.

## What Changes

- `internal/connectors` declares two ports, `Servers` (what Duq asks of a connected MCP server) and `Registry` (where
  a server is found by its name), and the values they carry. It imports neither `internal/connectors/mcp` nor
  `internal/connectors/registry`.
- `internal/connectors/mcp` and `internal/connectors/registry` import `internal/connectors` and implement its ports;
  only `cmd/duq` imports them and gives them to the manager.
- A kept sign-in to a server is to `internal/connectors` one opaque JSON object: the client of the servers gives it
  and takes it back. What is stored under `oauth/<name>` is byte for byte the JSON it was.
- Nothing the owner observes changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the connectors name their servers and their registry by ports they declare.

## Impact

Code: `internal/connectors`, `internal/connectors/mcp`, `internal/connectors/registry`, `cmd/duq/core.go`,
`.golangci.yaml` (the import rules of the three packages), `AGENTS.md`. Stored: nothing new; the rows `oauth/<name>`
of the table `secrets` keep their form. Dependencies: none. Absent on purpose: an in-memory implementation of the two
ports (the tests keep the real clients on the test's `http.RoundTripper`, as today), any change of a text, a tool, a
command or a log line.
