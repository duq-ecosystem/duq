## Context

`cmd/duq/database.go` has two functions that open the core's database: `openDatabase`, which opens it and checks
that it answers, and `openStore`, which calls `openDatabase` and applies the migrations. `withStore` wraps
`openStore`. The core, `duq credential`, `duq node`, `duq login` and `duq pair` open the store by `openStore`.
`paired`, the status of `duq pair`, is the one caller of `openDatabase` besides `openStore`.

The origin is D-11 of `pipeline-trust`, which made `withStore` the one way and kept `paired` as an exception that
"asks the database the core has prepared and applies no migration". The installer asks the status before the core
starts (`internal/install`, `readStatuses`: `credential --status`, then `pair --status`), so the database is
prepared by the command that ran before, not by the core.

## Structure

No package, port, table, variable or library is added. Two files of working code change, both in `cmd/duq`:

| Name | What changes | Decision |
|---|---|---|
| `program.paired`, `pair.go` | Asks the identity inside `withStore` | D-1 |
| `program.openDatabase`, `database.go` | Goes; its body is the beginning of `openStore`, its one caller left | D-1 |

## Decisions

- **D-1 One way to open the store.** `paired` calls `withStore` and reads the owner from the store it is given.
  `openStore` opens the database, checks that it answers and applies the migrations; no function opens the database
  without them. The migrations are goose's and apply nothing to a database that has them, so the status of a
  prepared database reads as before.

  *Rejected:* stating the order of the two statuses in the installer's spec: it would keep the second path and make
  a rule out of an accident. *Rejected:* a check in `paired` that the table exists: a guard over the missing
  migration.

## Risks

- `duq pair --status` now writes to a database older than the program: it applies the migrations the database
  lacks. Every other command of the program already does, the status of the credential among them, which the
  installer runs first.
