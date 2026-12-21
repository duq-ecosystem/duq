## Why

After `core-structure` three places still break the project's own rules; each is a defect of structure, and nothing
the owner observes changes.

1. The pattern of a node's name, `nodes.NamePattern`, is compiled into a regular expression in four packages
   (`internal/nodes/link`, `internal/api`, `cmd/duq`, `cmd/duq-node`): one check with four copies.
2. Tests outside the Telegram adapter name it: the name `channel/telegram` stands in
   `internal/secrets/postgres/seal_test.go`, `test/integration/secrets_test.go`,
   `internal/credentials/store/store_test.go`, `cmd/duq/credential_test.go` and `cmd/duq/main_test.go`
   (`AGENTS.md`, Never: a test that names a specific adapter).
3. Two files hold several roles each: `internal/connectors/manager.go` (the owner's actions, and how a server is
   reached with its kept secrets and grant) and `internal/engine/native/native.go` (the adapter, the wire format of
   the provider, the reading of its stream, the sign-in). The other engine adapters keep each role in a file of
   its own.

## What Changes

- `internal/nodes` gains `ValidName(name string) bool`, the one check of a node's name; the four compiled copies go.
- The tests named above use a name that is no adapter's (`channel/example` in the tests of the secrets) or take the
  channel's name from `internal/channel/registry` (the tests of `cmd/duq`).
- `manager.go` and `native.go` are split by role into files of the same package, without a change of a line of
  code.

Stored: nothing new; no table, variable, dependency, timer or text changes.

Deliberately absent:

- No new type or package for the connectors' access to a server: it would add code without removing a dependency.
- The texts told to the owner stay where they are; `client-interface` owns them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: gains the requirement that a node's name is checked in one place.

## Impact

`internal/nodes`, `internal/nodes/link`, `internal/api`, `cmd/duq`, `cmd/duq-node`, `internal/connectors`,
`internal/engine/native`, the five test files named above, `AGENTS.md`.
