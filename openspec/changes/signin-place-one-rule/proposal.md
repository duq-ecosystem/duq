## Why

Where an engine's sign-in is kept is decided in one place, `credentials` of `cmd/duq/login.go`: nowhere, the file of
the engine's directory, or the store of secrets (`architecture`, "The composition roots hold wiring only"). The
function that builds the engine of `duq login`, `configuredEngine`, wrote the third case a second time, as
`!adapter.Credentials || adapter.Runtime`, to know whether to open the core's database, and then called `credentials`
in each branch. A fourth place of a sign-in, or a change of the third, would have to be made in both.

## What Changes

- "The sign-in is kept in the store of secrets" is one function, `keptInStore`. `credentials` reads it for its case
  of the store, and `configuredEngine` reads it to open the core's database. The condition written out in
  `configuredEngine` goes, and with it the second call of `credentials`.
- Nothing a command does changes: `duq login`, `duq login --status` and `duq login --accepted` open the core's
  database for an engine whose sign-in is kept in the store, and for no other.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `architecture`: the core's database is opened for a sign-in by the answer of the place that decides where a
  sign-in is kept.

## Requirements of open changes this change builds on

None: the requirement is added, no open change adds one of its name, and none changes `configuredEngine` or
`credentials`.

## Impact

Code: `cmd/duq/login.go` (`keptInStore`, `credentials`, `configuredEngine`).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No function that opens the store given to `credentials`: its two other callers hold a store already or none at
  all, and each would gain the handling of an error that cannot happen to it.
- No change of `serveEngine` and `readCoreEngine`, which call `credentials` as before.
- No change of what `duq login --status` answers for an engine that keeps no sign-in.
