## Why

Three confirmed findings at the core's edges. The dialer that keeps the core off non-public addresses names five
classes by hand and lets through the shared address space, the benchmarking and reserved ranges and translated
loopback; a maintained list, `code.dny.dev/ssrf`, follows the IANA registries, and the owner allowed the dependency.
The service of a vendor's runtime closes its engine while a step may still run, since the gRPC server is stopped
without waiting for its handlers. And "the engine returned no text" is decided by each of three adapters, for the
empty string only, so an answer of white space reaches the channel as a message of nothing.

## What Changes

- The dialer of the connectors refuses every address the IANA special-purpose registries hold, by
  `code.dny.dev/ssrf`, on any port.
- The engine's service waits for its handlers before it closes the engine.
- An answer with no text but white space is the failure `the engine returned no text.`, decided once, by the
  application; the three adapters' checks are gone.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `connector-hardening`: the non-public addresses are those of the IANA registries.
- `engine-isolation`: the engine is closed after its steps; no text is decided once.

## Impact

Code: `cmd/duq/outside.go`, `cmd/duq/engine.go`, `internal/agent`, `internal/engine/native`,
`internal/engine/claude`, `internal/engine/antigravity`, `.golangci.yaml`, `go.mod`, `AGENTS.md`. Dependencies:
`code.dny.dev/ssrf`, new. Stored: nothing.
