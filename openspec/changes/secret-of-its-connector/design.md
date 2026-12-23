## Context

The core has one Postgres. Two ports stand before two of its tables: `secrets.Store` (`internal/secrets/postgres`,
the table `secrets`) and `connectors.Store` with `connectors.Decisions` (`internal/connectors/postgres`, the tables
`connectors` and `connector_tools`). `cmd/duq/outside.go` builds both adapters on one `pgxpool.Pool`. The manager
of the connectors (`internal/connectors/manager`) is given both ports and held their rows together itself.

`connector_tools` already goes with its connector by a foreign key with `ON DELETE CASCADE`. `secrets` did not.

## Decisions

- **D-1 The pair is a foreign key.** `secrets.connector` references `connectors (id)` with `ON DELETE CASCADE`.
  Postgres then holds the pair in every statement, whoever wrote it: `DELETE FROM connectors` removes the
  connector, its decisions and its secrets or nothing, and an `INSERT` into `secrets` for a connector that is not
  kept fails. The check of the reference locks the row of the connector until the statement's transaction ends, so
  a removal and a write of one connector at once end as one of two orders: the write, then the removal that
  deletes it; or the removal, then the write refused. Foreign keys:
  https://www.postgresql.org/docs/18/ddl-constraints.html#DDL-CONSTRAINTS-FK.
- **D-2 The column is written from the name.** `secrets.Name.Of` returns the identity of the connector a name built
  by `secrets.Connector` or `secrets.OAuth` is a secret of. `internal/secrets/postgres` writes that identity to
  `secrets.connector` in the one `INSERT` of `Put`, and null for every other name. The rule of which names are a
  connector's is in the port, once; the schema holds a plain reference.
- **D-3 The port names the refusal.** `Put` returns `secrets.ErrNoConnector` when the database refuses the
  reference: the adapter of Postgres reads the SQLSTATE `23503` (`foreign_key_violation`) of `pgconn.PgError`
  (https://pkg.go.dev/github.com/jackc/pgx/v5/pgconn#PgError,
  https://www.postgresql.org/docs/18/errcodes-appendix.html). The port holds no SQL and no word of a transaction.
- **D-4 The manager makes one request per fact.** `Manager.Remove` and the undoing of a kept connector whose
  sign-in could not begin call `connectors.Store.Remove`. A key and a grant are written by `secrets.Store.Put`
  alone; `secrets.ErrNoConnector` is answered as `connectors.ErrNotFound`, which `unlessGone` tells, and, for a
  renewal, as `connectors.ErrSignedOut`, which a call already tells. `vault.remove`, `kept`, the read of the
  connector in `put` and the field `vault.connectors` go.
- **D-5 Renewals stay one at a time.** `vault.renewal`, a channel of one place, is taken by `grants.Renew` alone,
  as `The port connectors.Grants` requires: a refresh token is good once. It no longer orders a removal or a write.
- **D-6 The stores in memory are one, as the database is one.** `connectorstest.Store` holds the secrets of its
  database under its own lock and offers them by `Secrets()`, a `secrets.Store`: a secret of a connector it does
  not keep is refused, and `Remove` deletes the secrets of the connector it removes. `secretstest.Memory` is the
  store of a database that keeps no connector: it refuses every secret of a connector. `connectorstest.Contract`
  is given the stores of connectors with the store of secrets of the same database, and states the pair;
  `secretstest.Contract` states the refusal for a store without the connector. Both run in memory beside the code
  and on Postgres in `test/integration`.
- **D-7 The migration.** `0008_secrets_of_connectors.sql`: delete the secrets of the kinds `connector` and `oauth`
  whose identity no connector has; add the column with its reference; set it, for the secrets of those kinds, to
  the identity in their name. No sealing changes: a sealing is bound to the name of its row, which stays.

## Structure

- `internal/secrets`: `ErrNoConnector`; `Name.Of`; the words of `Store`. It imports the standard library.
- `internal/secrets/postgres`: `Put` writes `connector` and names the refusal. It imports what it imported
  (`github.com/jackc/pgx/v5/pgconn` is of `github.com/jackc/pgx/v5`).
- `internal/secrets/secretstest`: `Memory.Put` refuses a connector's secret; `Contract` gets the case.
- `internal/connectors`: the words of `Store.Remove`. `internal/connectors/postgres`: its comment; the statement is
  the same.
- `internal/connectors/connectorstest`: `Store.Secrets`; `Contract` takes the two stores of one database. It also
  imports `internal/secrets`, and its tests `internal/secrets/secretstest`.
- `internal/connectors/manager`: D-4, D-5.
- `internal/migrations`: D-7.
- `test/integration`: the two contract suites on Postgres, and the migration.

No package, dependency, variable or process is added.

## Alternatives

- **A transaction carried by the context, or a unit of work** — a port `Atomically(ctx, func(ctx) error)` whose
  adapter of Postgres opens a `pgx.Tx`, puts it into the context, and both stores look for it there. Refused. The
  ports would stay free of SQL only in name: every method of every adapter would read a value of the context that
  the port does not declare, and a store called outside the function would write alone, unseen. The stores in
  memory cannot roll back, so the suite of such a port would pass in memory for an implementation that does not do
  what the port says. And the application would still own the pair: each new place that writes a secret would have
  to remember the transaction, where the foreign key asks nothing of the code.
- **One store that owns both rows behind the port `connectors`** — the keys and the grant as methods of the store
  of connectors. Refused by the owner's decision: a key is kept in `secrets`, behind the port `secrets` (`A-10`,
  `A-24`), and the defect is in the code that keeps the pair, not in where a key lies.
- **A generated column** — `connector` computed by Postgres from `name`. Refused: the rule of which names are a
  connector's would be written in SQL and again in the port, which the stores in memory need.
- **A check before the write in one statement** (`INSERT … SELECT … FROM connectors … FOR UPDATE`). Refused: the
  reference already refuses the row, and a second rule beside it could disagree with it.

## Risks

- [A renewal's request to the authorization server succeeds and its connector is removed meanwhile] → the renewed
  grant is not kept; the connector is gone, and nothing would use it.
- [A database of an installation holds a secret of a connector that is gone] → the migration deletes it before it
  adds the reference, or the reference could not be added.

## Migration Plan

The migration runs at the start of the core, in one transaction of goose. The owner does nothing: every kept
connector keeps its key and its sign-in. A rollback to the version before leaves the column unread and unwritten:
a secret that version writes for a connector has no reference and is not deleted with it, as before this change.
