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
`internal/connectors/manager/vault.go`, `cmd/duq/channel.go`, `cmd/duq/node.go`, `AGENTS.md`. Stored: nothing new.
Dependencies: none.

Deliberately absent: a linter rule that refuses a kind written outside `internal/secrets`. No linter of
golangci-lint refuses a string literal by its text: `forbidigo` matches identifiers and selectors, `revive`'s
`string-format` checks only the arguments of named functions, and `gocritic`'s `ruleguard` needs a rules file of its
own. The names are built in one place, the functions of `internal/secrets`.
