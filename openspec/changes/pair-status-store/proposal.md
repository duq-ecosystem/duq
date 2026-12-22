## Why

Every command of `duq` that reads the store opens it by one method, `program.withStore`: the database is opened,
asked whether it answers, and its migrations are applied, as the core does at its start. One command does not:
`duq pair --status` opens the database by a path of its own that applies no migration (`paired`,
`cmd/duq/pair.go`). `pipeline-trust` left it so, with the words "asks the database the core has prepared".

Nothing guarantees that the core has prepared it. The installer runs `duq pair --status` in the step `Database`,
before the core has started, and the status works there only because `duq credential --status`, which applies the
migrations, happens to run before it. On a database without its tables the status ends with 2 and the line
`duq: … relation "users" does not exist` in place of 3, "no owner".

## What Changes

- `duq pair --status` opens the store as every other command does: the migrations applied.
- The second way to open the database goes: `openDatabase` and `openStore` are one function.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `owner-identity`: the status of a pairing answers on a database nothing has prepared.

## Requirements of open changes this change builds on

`pipeline-trust`, unarchived on `master`, last modified `Pairing status tells whether an owner exists`; it is
modified here from its text in `openspec/changes/pipeline-trust/specs/owner-identity/spec.md`. `pipeline-trust` is
archived first.

## Impact

Code: `cmd/duq/pair.go` (`paired` calls `withStore`), `cmd/duq/database.go` (`openDatabase` is folded into
`openStore`). Tests: one new test of `cmd/duq`.

Stored: nothing new. No table, no migration.

Dependencies: none added, none removed.

Deliberately absent:

- No change of the order in which the installer asks the statuses: with one way to open the store the order no
  longer matters.
- No change of `configuredEngine` of `cmd/duq/login.go`, which already opens the store by `openStore`.
