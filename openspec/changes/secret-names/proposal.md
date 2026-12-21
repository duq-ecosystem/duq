## Why

The store of secrets names each secret `<kind>/<name>`. The scheme is written in five places: the composition root,
the adapter of the nodes' link, the adapter of an engine's credentials, and twice in the connectors' vault. What the
store keeps of a node's key, its hash, is decided by the gRPC adapter of the link and called from the composition
root. One fact has one place.

## What Changes

- `internal/secrets` declares the names: one function per kind returns the name of a secret. No other package writes
  a kind.
- `internal/nodes`, which already holds the form of a node's key, holds what is kept of it: the function of its hash.
  The link's adapter and the command `duq node` call it.
- Nothing the owner observes changes; no stored name changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `secrets`: the name of a secret is built in one place.

## Impact

Code: `internal/secrets`, `internal/nodes`, `internal/nodes/link`, `internal/credentials/store`,
`internal/connectors/manager/vault.go`, `cmd/duq/channel.go`, `cmd/duq/node.go`, `.golangci.yaml` (a forbidden
pattern), `AGENTS.md`. Stored: nothing new. Dependencies: none.
