## Why

Four places of the connectors the quality pass and the audit of 22.12 named waited for `sign-in-return`:

- `resolution.kept`: `Manager.Connect` went past `connect` to `finish` by a flag, while the tool
  `connectors_connect` reached the same kept connector through `connect` and `ErrExists`. One outcome by two routes.
- `newVault`: a constructor with one caller.
- `Manager.told`: two cases that end the same way, one after what the sign-in undoes.
- `connectors.Grants` had three doubles (one in `connectorstest`, two in the tests of `internal/connectors/mcp`),
  against `test-pyramid`: the repository holds no other double of a port than the one of `<port>test`.

## What Changes

- `Connect` always goes through `connect`, which goes on with the kept connector of the name at the same address.
- `New` builds the vault.
- `told` undoes a failed sign-in that gave no link before it chooses whom it tells, and the undoing's error is told
  as any error of the core.
- `connectorstest.Grants` is the one double of the port, exported: `Kept`, and `Failed` for a store that fails.

## Capabilities

No requirement changes: the change declares no delta (`skip_specs`).

## Impact

Code: `internal/connectors/manager/{manager,vault,signin}.go`, `internal/connectors/connectorstest/contract.go`,
`internal/connectors/mcp/signin_test.go`. Stored: nothing. Dependencies: none.

Deliberately absent: the connector's row is still written before the server is asked (finding 6 of the audit). The
row is what a second request for the same name finds while the first is under way, and a connector that waited for a
key is deleted with its key when its server fails, so the undoing stays whichever moment the row is written at.
