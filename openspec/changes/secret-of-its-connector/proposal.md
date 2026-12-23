## Why

A connector and its secrets are one thing to the owner: a server is connected with its key and its sign-in, and
removed with them. The database was never told so. The table `secrets` has no reference to `connectors`, so the
manager kept the two together by hand: a removal deleted the secrets `connector/<identity>` and `oauth/<identity>`,
then the row of `connectors`, in three statements (`vault.remove`), and a write of a secret asked the store for its
connector first, then wrote (`put`). A lock in the memory of the core (`vault.renewal`) held the removals and the
writes apart.

- A core that stops between the statements of a removal leaves a connector without its key and its sign-in: it is
  listed as waiting for a key the owner already gave, or asks for a sign-in the owner already made. The spec in
  force states that order and calls the state one "the next removal finishes"; nothing finishes it for an owner who
  did not mean to remove twice.
- The lock is state of one process. It is the guard `AGENTS.md` forbids over a defect, and it makes a removal wait
  for a renewal's request to an authorization server.

The root is the schema: a fact of the database, that a secret of a connector exists only with its connector, was
left to the application.

## What Changes

- The table `secrets` states whose a connector's secret is: the column `connector` references `connectors.id` with
  `ON DELETE CASCADE`. Removing a connector is one `DELETE` of its row; its decisions and its secrets go with it,
  or nothing goes. Writing a secret of a connector is one `INSERT` the database refuses when the connector is not
  kept.
- The keys stay where they are: sealed in the table `secrets`, behind the port `secrets` (`A-10`, `A-24`). The port
  says what the database now does: `Put` returns `secrets.ErrNoConnector` for the secret of a connector that is
  not kept, and `connectors.Store.Remove` deletes the connector with its secrets.
- The manager asks the store of connectors to remove, once, and the store of secrets to write, once. `vault.remove`,
  the read before a write in `put`, and the lock around both go. The one thing still taken one at a time is a
  renewal, as `connector-sign-in` requires of `Grants.Renew`.
- A removal no longer waits for a renewal under way. A renewal that ends after its connector was removed keeps
  nothing and ends with `connectors.ErrSignedOut`.
- The stores in memory are true to it: the store of connectors of `connectorstest` holds the secrets of its
  database and offers them as a `secrets.Store`, and the contract suite of the connectors' store states the pair
  for it and for Postgres.

Checked with it and left as it is:

- A key given by `/key`, then the connection. The key is one write; the connection that follows is another fact,
  which `/connectors` shows (`waits for a key`, `not connected`) and the next connection goes on with.
- A finished sign-in: the grant is kept by the client of the servers, then the tools are read with it, then the
  connector is marked connected, which ends its link in the same statement (`SetConnected`). A core that stops
  after the grant leaves a kept grant and a link; the start ends the link, and the next connection reads the tools
  with the kept grant (`signin-kept` names one transaction over the grant and the connector as absent). The mark
  needs the server's answer, which no statement of the database holds.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: what a removal is, how a secret is kept only for a kept connector, the port
  `connectors.Store`, and the store whose failure the undoing of a failed connection returns.
- `secrets`: the port's `Put`, what a name says of its connector, and the table.
- `connector-hardening`: how a connector is dropped, and what a renewal under way at a removal does.

## Requirements of open changes this change builds on

| Capability | Requirement | Latest text in |
|---|---|---|
| `external-connectors` | `A failure of the core is an error and a failure of a server is text` | `tools-live-in-memory` (ADDED) |
| `external-connectors` | `A secret is kept only for a connector that is kept` | `connector-identified` (ADDED) |
| `external-connectors` | `A failure of Duq's own store is the core's failure` | `signin-kept` (MODIFIED) |
| `external-connectors` | `The port connectors.Store` | `tools-live-in-memory` (MODIFIED) |
| `secrets` | `The port secrets`, `The name of a secret is made in one place` | `ports-true` (MODIFIED) |
| `secrets` | `What secrets stores` | `connector-identified` (MODIFIED) |
| `connector-hardening` | `A connector is dropped cleanly` | `connector-error-kinds` (ADDED) |

## What is stored

- `secrets.connector`, `text`, null for a secret of no connector, added by the migration
  `0008_secrets_of_connectors.sql`: the identity of the connector a secret is of, a reference to `connectors.id`
  with `ON DELETE CASCADE`. It exists because the secrets of a connector are deleted with it and refused without
  it, and only the database can do both in the statement that changes the connector. The store of secrets writes
  it from the name of the secret, which already holds the identity; nothing reads it but the reference.
- The table `secrets` is otherwise as it was: `name`, `sealed`. The tables `connectors` and `connector_tools` are
  as `0007_connectors_anew.sql` left them.
- The migration keeps the secrets of every kept connector, under their names and sealings, and deletes a secret of
  the kinds `connector` and `oauth` whose connector is not kept: the reference allows none.

## What is deliberately absent

- A transaction the application opens over two stores, a unit of work, a transaction carried by the context. No
  port learns of a transaction (`design.md`).
- The keys in the row of the connector, or behind the port `connectors`: the owner's decision keeps them in
  `secrets`, behind the port `secrets`.
- A reconciliation at the start, a second removal that finishes the first, a retry.
- A lock of the process around a removal or a write of a secret.
- A table of the secrets of connectors apart from `secrets`.
- One transaction over a grant and the mark that its connector is connected (above).

## Impact

Code: `internal/secrets` (`ErrNoConnector`, `Name.Of`), `internal/secrets/postgres` (`Put`),
`internal/secrets/secretstest`, `internal/connectors` (the words of `Store.Remove`), `internal/connectors/postgres`
(a comment), `internal/connectors/connectorstest` (the secrets of the store in memory, the contract suite),
`internal/connectors/manager` (`vault.go`, `manager.go`, `signin.go`, `command.go`), `internal/migrations`
(`0008_secrets_of_connectors.sql`), `test/integration`.
Configuration: none. Dependencies: none. Documents: `AGENTS.md` (the rows of `internal/secrets`,
`internal/secrets/secretstest` and `internal/connectors/connectorstest`), `.golangci.yaml` (what `connectorstest`
imports).
