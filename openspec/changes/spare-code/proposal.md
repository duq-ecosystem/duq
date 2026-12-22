## Why

A review of the two largest packages of working code, `internal/connectors/manager` and `cmd/duq`, and of every
`nilerr` suppression found no swallowed error and no dead code, and a short list of what is superfluous: parts with
one caller that only forward, and two suppressions the code does not need. One of the two hides a catch that is too
wide: the check of a Telegram token tells every failure to build the bot as a refused token, a failure of Duq's own
configuration included.

## What Changes

- The check of a Telegram token refuses a token that is empty or has not the form of a token, and returns any other
  failure to build the bot as an error.
- `toolschema.Check` returns the reason through one function, without a suppression.
- `cmd/duq`: `readCoreEngine` returns what builds the engine with the store of secrets; `coreEngine`, its `open` and
  `newRemoteEngine` are gone.
- `internal/connectors/manager`: the catalogue holds the store of connectors and reads a kept name itself, in place
  of a callback of its one caller; `vault.setKeys` and `connected`, each with one caller, are gone.
- The explanation of the suppression at the resolution of a server says what the line does.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: when a suppression of the linter is kept.

## Impact

Code: `internal/channel/telegram/adapter.go`, `internal/toolschema/toolschema.go`, `cmd/duq/engine.go`,
`cmd/duq/core.go`, `internal/connectors/manager/{catalogue,manager,vault}.go`.
Stored: nothing. Dependencies: none.
Deliberately absent, each waiting for the pull request that rewrites its file: `signInFor.failed` (`signin.go`, pull
request 189), `pairer` (`pair.go`, pull request 178), `ConnectorsConfig.manager` and `config.discovery` (`core.go`,
pull requests 189, 186 and 178), the explanation at `internal/api/api.go` (pull requests 178 and 186). Absent for
good: a mutex in place of the vault's channel of renewal, which the tests of `testing/synctest` wait on; the field
`resolution.kept`, whose removal costs two reads of the store. Not decided, the project owner's: the one type `Note`
for `internal/agent` and `internal/version`, which needs `internal/agent` to import `internal/version` (`A-3`).
