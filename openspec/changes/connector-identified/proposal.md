## Why

A connector is named, not identified. The manager reads a connector by its name, asks its server, and then writes by
the name alone, through two ports, `connectors.Store` and `secrets.Store`, that no transaction spans. A connector
removed and connected again under the same name while the server is asked receives what was meant for the other.
Six findings of the audit of 2026-12-22 have this one origin; each was read again on `master` after `commands-apart`
was merged, and each holds:

- **F7.** `Manager.Key` reads the connector, then writes the secret `connector/<name>` by the name. When the connector
  is removed between the two, the key stays, and `vault.headers` gives it to the next connector of that name: the key
  of one server is sent to another. The grant of a sign-in, `oauth/<name>`, is written by the name in the same way.
  The comment of `vault.forget`, "no secret is ever kept without its connector", is false.
- **F196.** `connect` reads the store, asks the server, and `Store.Add` then leaves a row of that name silently as
  it is; `ReplaceTools` writes the tools of one server onto the row of another. The same holds for a kept connector
  that was removed and connected at another address meanwhile, and for a sign-in.
- **F83**, its third case: no test removes the connector between the read and the write of `Key`.
- **F147.** The comment of `catalogue.resolve` promises a name that is not taken; `free` checks one of its two
  candidates, ahead of the write.
- **F80.** The port `connectors.Grants` does not say what `Renew` returns when no grant is kept: the double panics,
  the manager returns a private `errSignedOut`, and the call of a tool matches that private error.
- **F30.** The port has no whole read: "every connector with its tools" is assembled from one read and two more per
  connector, which are not one moment, and `Manager.tools` exists to swallow the connector removed between them.

`unlessRemoved`, called in eight places, and `Manager.tools` are the marks of this origin in the code: each answers
after the fact for a write that could not say which connector it meant.

The audit's own repairs are not taken, because each is laid over the origin: undoing the write of the key after it
was made (F7), a lock per name around the read and the write (F195), returning the kept row from `Add` for the one
path that adds (F196), making the double return an error the port does not name (F80).

## What Changes

- **A connector has an identity.** The store gives a connector an identity when it keeps it and never gives it to
  another, one kept later under the same name included. `Connector.ID` carries it, set by the store alone.
- **A write names the connector it was read as.** Every write that follows a read, of the tools, their states, the
  keys, the grant and the link of a sign-in, takes the connector, and the store answers `ErrNotFound` when that
  connector is not kept, whatever is kept under its name. `Add` returns the connector that is kept under the name:
  the one it added, or the one that stood.
- **A connector's secrets are part of its row.** The keys the owner gave and the grant of a sign-in become two
  sealed columns of `connectors`. They are written by a statement that names the row's identity and deleted by the
  deletion of the row: one unit, in one statement. The rows `connector/<name>` and `oauth/<name>` of the table
  `secrets` are moved into their connectors by the migration; a row whose connector is not kept, which F7 left
  behind, is deleted by it.
- **The list is one read.** `Store.List` returns every connector with its tools, as they are at one moment.
- **The port says what a renewal with nothing kept returns**: `ErrNotFound`.
- **BREAKING** for the ports: `connectors.Store` (`Add`, `List`, `Remove`, `SetSignIn`), `connectors.ToolStore`
  (all three methods take the connector), `connectors.Grants` (`Renew`), and the new `connectors.SecretStore`. The
  manager is no longer given `secrets.Store`.
- Removed: `unlessRemoved` and its eight calls; `Manager.tools`; `vault.forget` and the removal's wait for the place
  of a renewal; `errSignedOut`; the parameter `kept` carried through the connection and the sign-in (a connector
  with an identity is kept); `readSecret` and `writeSecret`; the manager's import of `internal/secrets`.

## What the owner observes differently

This is the price of the change, stated whole.

- A key given, a refresh, a setting of tools, a connection or a call that ends after its connector was removed and
  **another was connected under the same name** answers `No MCP server is connected as <name>.` and changes nothing.
  Before, it wrote onto the other connector. The text is the one of a removal meanwhile, though a connector of that
  name is kept: it is about the connector the action was begun for.
- A connection of a new server whose name another address took while its server was asked answers
  `<name> is connected at another address: <address>.` Before, it answered `is connected` and its tools were kept
  under the other server.
- A call of a tool whose connector was removed while the call renewed its grant answers
  `No MCP server is connected as <name>.` Before: `<title> did not answer: its sign-in was removed`.
- A removal no longer waits for a renewal of a grant that is under way. The renewal ends later and keeps nothing.
- A removal that the store fails leaves the connector whole, with its keys and its grant. Before, it could leave the
  connector kept without its secrets, for the next removal to finish.
- `/connectors` and the tools given to the model are each read at one moment. A connected connector removed in that
  moment is named in that one answer; before, it was left out of it.
- A sign-in that ends after its connector was removed, in the moment between the removal's end of the waits and its
  deletion, tells nothing. Before, it gave the notice `Duq failed while signing in to "<title>": no such connector`.
- The deployment moves the secrets once. A rollback to the version before finds no key and no grant of a connector
  in the table `secrets`: every connector with a key waits for it again, and every signed-in one asks for a sign-in.
  Roll forward.

Nothing else changes for the owner: the texts of a connection, a key, a list, a refresh and a removal are as they
were.

## Decisions for the lead

None is open. The tech lead decided the fix: the write carries the connector as it was read, the store answers for
another row, and a connector's secrets are one unit with its row. Where the brief left a choice, `design.md` states
what was chosen and why: the secrets as columns of the row, not as rows of `secrets` written in the row's
transaction (D-2); the name a value is sealed under (D-3); the one text for a connector removed and for one
replaced (D-5); what `Remove` answers for a connector that is gone (D-1).

One rule of the architecture is worded anew: `A-10` and `A-24` say that every key is in the table `secrets`, behind
the port `secrets`. A connector's keys are now in its row, behind the port `connectors`, sealed by the same sealing
under the same key. No write through `secrets.Store` can name a connector's identity, so no design keeps both the
rule as worded and the unit.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: the identity of a connector, the ports `connectors.Store`, `connectors.ToolStore` and
  `connectors.SecretStore`, what is stored, what an action whose connector is gone answers, the whole read.
- `connector-sign-in`: where a sign-in is kept, the port `connectors.Grants`, which connector a sign-in writes to.
- `connector-hardening`: how a connector is dropped.
- `secrets`: what the table `secrets` keeps, and where a sealed value may lie.
- `architecture`: the types of the connectors' manager.

## Requirements of open changes this change builds on

`signin-kept`, `sign-in-return`, `audit-faults`, `connector-error-kinds` and `commands-apart` (merged, not archived)
are archived before this change. The code this change is written on is `master` with all of them implemented.

| Capability | Requirement | Latest text in |
|---|---|---|
| `external-connectors` | `The port connectors.Store` | `commands-apart` (MODIFIED) |
| `external-connectors` | `The port connectors.ToolStore` | `signin-kept` (MODIFIED) |
| `external-connectors` | `What external-connectors stores` | `signin-kept` (MODIFIED) |
| `external-connectors` | `A failure of Duq's own store is the core's failure` | `signin-kept` (MODIFIED) |
| `external-connectors` | `A failure is told as what it is` | `connector-error-kinds` (MODIFIED) |
| `external-connectors` | `A new connector is kept once there is something to keep` | `connector-error-kinds` (MODIFIED) |
| `external-connectors` | `The key is kept past the model` | `connector-error-kinds` (MODIFIED) |
| `external-connectors` | `A connector removed while it is used is told as not connected` | `audit-faults` |
| `connector-sign-in` | `A sign-in is kept as one secret` | `sign-in-return` (MODIFIED) |
| `connector-sign-in` | `What connector-sign-in stores` | `signin-kept` (MODIFIED) |
| `connector-sign-in` | `A store that fails in a sign-in is told as Duq's failure` | `signin-kept` (MODIFIED) |
| `connector-sign-in` | `The wait for a renewal ends with its request` | `audit-faults` (ADDED) |
| `connector-hardening` | `A connector is dropped cleanly` | `connector-error-kinds` (ADDED) |

Every other requirement is written from `openspec/specs/`. `local-connectors` and `client-interface`, which are not
implemented, modify `The port connectors.Store`, `What external-connectors stores`, `The key is kept past the model`
and `What secrets stores` too: each is written again on this change's text when it is taken up.

A scenario of a requirement this change does not modify may still say "the secret `connector/<name>`" or "the
secret `oauth/<name>`": they are the keys and the grant of the connector `<name>`, sealed under those names in its
row (`What external-connectors stores`).

## What is stored

- **`connectors.id`**, `bigint GENERATED ALWAYS AS IDENTITY`, unique. It exists because a name is given again after
  a removal, and a write that follows a call of a server must say which connector it was begun for. The name stays
  the primary key: a name is kept once.
- **`connectors.sealed_keys`**, `bytea`, null when the owner gave no key: the JSON object of the values the owner
  gave, by the header's name, sealed under `DUQ_STORE_KEY` and bound to the name `connector/<name>`. It exists
  because a key outlives a restart, and it is a column of the row because it must be written to, and deleted with,
  exactly the connector it was given for.
- **`connectors.sealed_grant`**, `bytea`, null when the connector is not signed in: the grant of the sign-in, the
  JSON object `What connector-sign-in stores` fixes, sealed the same way and bound to `oauth/<name>`. It exists for
  the same two reasons.
- The table `secrets` keeps no row of a connector any more. The migration `0006` moves the sealed bytes of
  `connector/<name>` and `oauth/<name>` into the row of the connector `<name>` and deletes every row of those two
  kinds. The bytes are moved as they are: they stay sealed under the names they were sealed under, so the migration
  is SQL alone and needs no key.
- `connector_tools` is as it was: it references the connector by its name, and every write of it holds the row of
  the identified connector locked.
- Nothing else. No table, no index beside the one of the unique `id`, no variable.

## What is deliberately absent

- A lock, a place or a queue per connector or per name around a read and a write. The store's statement decides.
- A removal of what a write left behind, and a second read "is it still the same" before a write.
- A retry of a write that found its connector gone.
- A text of its own for "removed and connected again": the manager is told `ErrNotFound`, not which of the two.
- An identity in the arguments an approval card froze. `connectors_remove` and `connectors_set_tools` approved
  after the connector was removed and another connected under the name act on the one that is kept then, as today:
  the card names a connector by its name, and that moment is the owner's own, not a call of a server.
- A new sealing of the moved values under the identity. A value stays bound to the name it was sealed under.
- A primary key or a foreign key by `id`. `connector_tools.connector` references the name.
- A read of the list that opens the sealed keys. The list reads the keys of a connector that is not connected and
  asks for one, by its identity; one removed between the two reads is left out.
- A test in the pipeline of the move of the secrets: `migrations.Up` applies every migration at once, and nothing is
  added to apply them up to one. The move is verified on the production installation, which holds such rows.
- What the audit asks of a key with white space (the other two cases of F83): the owner has not said what such a
  key is.
- The waits of `SignIns` held by the identity. They stay held by the connector's name, in the process: that origin
  is another one of the audit (its source 5).
- A change of the place a renewal takes. Renewals are still made one at a time, in the process.

## Impact

Code: `internal/connectors` (the values and the ports), `internal/connectors/postgres`,
`internal/connectors/connectorstest` (the store in memory, `Grants`, the contract suite),
`internal/connectors/manager` (`manager.go`, `vault.go`, `signin.go`, `provider.go`, `catalogue.go`), `cmd/duq`
(`outside.go`, `core.go`), `internal/migrations` (`0006_connectors_identified.sql`), `test/integration`.
Linter: the strict lists of `internal/connectors/postgres` (gains `internal/secrets`) and of
`internal/connectors/manager` (loses `internal/secrets` and `internal/secrets/secretstest`).
Configuration: none. Dependencies: none. Processes: none. Tables: none added; three columns of `connectors`.
Documents: `docs/architecture.md` (`A-10`, `A-24`), `AGENTS.md` (the rows of `internal/connectors`,
`internal/connectors/manager`, `internal/connectors/connectorstest`, `internal/connectors/postgres`,
`internal/secrets`).
