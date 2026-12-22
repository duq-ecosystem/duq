## Context

A connector is a row of `connectors` with its tools in `connector_tools`, behind `connectors.Store` and
`connectors.ToolStore`; its keys and the grant of its sign-in are two rows of `secrets`, behind `secrets.Store`.
Every action of the manager reads the connector by its name, most then ask the server, and then write. The value
read, `connectors.Connector`, holds nothing a later connector of the same name would not hold, and every write of
the ports takes the name. So the manager cannot say, and the stores cannot decide, which connector a write is for
(`proposal.md`, the root, with its addresses).

`commands-apart` made `SetSignIn` conditional and removed `SignIns.one`. The waits of the sign-ins are held by the
name in the process, and renewals of a grant take one place, `vault.renewal`, which a removal's deletion of the
secrets takes too. None of the three is changed here.

## Structure

No package, port, table, process, goroutine, variable or library is added. One column is added to `connectors`.

| Name | What changes | Decision |
|---|---|---|
| `connectors.Connector` | Gains `ID`, the identity the store gave; empty for a connector that is not kept; never read from JSON | D-1 |
| `connectors.Listed` | New value: a connector with its tools, as `Store.List` returns them | D-5 |
| `connectors.Store` | `Add` returns the connector kept under the name; `List` returns every connector with its tools; `Remove` and `SetSignIn` take the connector | D-1, D-5 |
| `connectors.ToolStore` | `ReplaceTools`, `Tools` and `SetState` take the connector | D-1 |
| `connectors.Grants`, `connectors.ErrSignedOut` | `Renew` with no grant kept returns the named error | D-6 |
| `secrets.Connector`, `secrets.OAuth` | Take the connector's identity | D-2 |
| `connectors/postgres.Store` | Every write names `id`; `Add` returns the row that stands; `List` is one statement | D-1, D-5 |
| `connectorstest.Store`, `connectorstest.Grants`, `connectorstest.Contract` | The same in memory, an identity from a counter; the suite gets the cases of the identity | D-1, D-6 |
| `internal/migrations/0006_connectors_identified.sql` | The column `id` | D-3 |
| `manager.vault` (`vault.go`) | Names a connector's secrets by its identity; reads none of a connector that is not kept; `errSignedOut` goes | D-2, D-6 |
| `manager` actions (`manager.go`) | One function runs an action on the connector of a name and answers for one that is gone; `unlessRemoved`, `Manager.tools` and the flag `kept` go; `keep` answers for a name at another address | D-1, D-4 |
| `manager` sign-in (`signin.go`) | The link, the grant and the tools are written for the connector the link was kept on | D-7 |
| `manager` provider (`provider.go`) | `kept` and `call` read `Store.List`; `call` answers for a connector that is gone | D-4, D-5 |
| `manager.catalogue` (`catalogue.go`) | The comments of `resolve` and `free` say what they do | D-8 |

No import changes; the rules of `.golangci.yaml` are as they were.

Read for this design: `gen_random_uuid()`, <https://www.postgresql.org/docs/current/functions-uuid.html> (a
version 4 UUID, in the core since PostgreSQL 13); `INSERT ... ON CONFLICT DO UPDATE ... RETURNING`,
<https://www.postgresql.org/docs/current/sql-insert.html> (`RETURNING` gives the row inserted or updated, and gives
none for `DO NOTHING`); `SELECT ... FOR UPDATE`,
<https://www.postgresql.org/docs/current/explicit-locking.html#LOCKING-ROWS>.

## Decisions

- **D-1 The store gives a connector its identity, and the manager writes for the connector it read.** `Add` keeps
  the connector and returns it with its `ID`. A name that is kept is not replaced: `Add` changes nothing and
  returns the connector that is kept. `Get` and `List` return the `ID`. `Remove`, `SetSignIn`, `ReplaceTools`,
  `Tools` and `SetState` take the connector and act on the row of its `ID`; for one that is not kept each returns
  `ErrNotFound` and changes nothing, whatever is kept under its name.

  In Postgres `Remove` and `SetSignIn` are one statement with `WHERE id = $1`. `ReplaceTools` and `SetState` are
  the transactions they are, whose first statement takes the row by its `id`; their statements over
  `connector_tools` name the connector by its name inside that transaction, where the row is locked. `Add` is one
  statement: `INSERT ... ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name RETURNING` the row, which is the row
  that stood, unchanged, when the name was kept.

  A connector with an empty `ID` is one that is not kept, so the manager carries no flag `kept` beside the
  connector.

  *Rejected:* the name with the address as the identity: a connector removed and connected again at the same
  address is another, the owner removed the first with its key.

- **D-2 A connector's secrets are named by its identity, within the port `secrets`.** `secrets.Connector(id)` and
  `secrets.OAuth(id)` name the rows `connector/<id>` and `oauth/<id>`; the vault calls them with `c.ID` of the
  connector it was given. The store of connectors never returns an identity twice, so the secrets of a connector
  can be read and written only through a value of that very connector: a connector of the same name kept later has
  another identity, and so other rows. The sealing binds a value to its row's name, as before; the port, its
  adapter and the table are untouched. Of a connector that is not kept the vault reads nothing: it has no identity
  and no secret.

  `Key` reads the keys of `c.ID`, adds the value of the header that waits, and puts them back under `c.ID`. A
  removal or a replacement meanwhile cannot make that key another connector's.

  **The removal** is what it was, by the identity: it ends the waits of the sign-in, deletes `connector/<id>` and
  `oauth/<id>` in the place a renewal takes, then removes the row. A failure after the secrets leaves the
  connector kept without them, and the next removal finishes: the order that leaves no secret without its
  connector. A write that lands after the secrets were deleted, for a connector whose removal is under way, leaves
  a sealed row under an identity no connector has again. Nothing reads it (`proposal.md`). It is not removed: that
  takes a sweep of `secrets` against `connectors`, a reconciliation, or one transaction over both tables, which
  the owner refused.

  *Rejected:* the secrets as sealed columns of the connector's row, and the rows of `secrets` written by the
  adapter of the connectors in the row's transaction. Refused by the owner: a key is kept in the table `secrets`
  behind the port `secrets` (`A-10`, `A-24`). *Rejected:* removing the row first. A failure after it would leave
  both secrets for good; in the order kept, a failure leaves nothing.

- **D-3 The identity is text: the name for the connectors kept before, a random UUID after.**
  `0006_connectors_identified.sql` adds `id text`, sets it to the name for every row, and makes it `NOT NULL`,
  `UNIQUE` and `DEFAULT gen_random_uuid()::text`. The connectors that are kept keep their secrets as the rows they
  are: nothing is renamed, and nothing has to be opened and sealed again under another name, which SQL cannot do.
  A UUID has 36 characters and a connector's name at most 24, so an identity given from now on is never the
  identity of a connector kept before, and never the name of a row an earlier defect left in `secrets`.

  *Rejected:* `bigint GENERATED ALWAYS AS IDENTITY`. The kept secrets would be sealed under names no connector has;
  the owner would give every key and every sign-in again.

- **D-4 The manager answers for a connector that is gone in two places.** One function reads the connector of a
  name, runs the action on it, and answers `No MCP server is connected as <name>.` when the action returns the
  store's `ErrNotFound`. `Key`, `SetTools`, `Refresh`, `Remove`, every connection and the card of
  `connectors_set_tools` run through it; what each answers for a name that is not kept when it begins is as today.
  The second place is `call`, whose answer is the result of a tool. `unlessRemoved` goes. `Remove` answers as a
  removal for a connector removed meanwhile, as today.

  The text is one for "removed" and for "removed, and another connected under the name": the store is asked about
  an identity. Telling them apart takes a second read by the name, a check of the kind this change removes.

  A connection of a server that was not kept learns of a taken name from `Add`: when the connector it returns is
  at another address, `keep` answers `<name> is connected at another address: <address>.` and nothing is written;
  at the same address the connection goes on with that connector. One comparison, in `keep`, for the three paths
  that add: the wait for a key, the tools, the link of a sign-in.

- **D-5 The list is one read.** `Store.List` returns every connector by name with its tools by position, in one
  statement (`connectors LEFT JOIN connector_tools`). `Manager.kept` and `Manager.List` read it; `Manager.tools`
  goes. `Manager.List` reads the keys of each connector by its identity; a connector removed meanwhile has none
  and is listed as it was read.

- **D-6 A renewal with no grant kept is `connectors.ErrSignedOut`.** The port names the error; the manager's
  `grants` and the double `connectorstest.Grants` return it, and `call` matches it. The text told is the one of
  today, `<title> did not answer: its sign-in was removed`. The private `errSignedOut` goes, and the double no
  longer panics.

- **D-7 A sign-in writes for the connector its link was kept on.** In `ready` of `Return.Await` the wait keeps the
  connector when it was not kept (`keep`, D-4), writes its link by `SetSignIn` of that connector, and goes on with
  it: its `Grants` keep the grant under its identity, `connected` keeps its tools, and the end of the link is
  written to it. A name another address holds then ends the exchange as a sign-in another stands in place of: the
  request is answered with the text of D-4, and nothing more is written or told. A sign-in that finds its
  connector gone keeps nothing: before its link the request is answered by D-4, after it nothing is told, as for a
  sign-in its removal ended. A sign-in of a server that is not kept reads no link before it begins: there is no
  connector to hold one, and two begun at once meet at the store's write of the link, as two of a kept connector do.

- **D-8 The catalogue chooses a name; the store answers for it.** `free` chooses between two names by what is kept
  when it looks. Whether the name is taken is answered at the write (D-4). The comments say so.

## Risks

- [A sealed row is left in `secrets` by a write that met a removal] → nobody reads it (D-2). It stays until the
  database is dropped.
- [`No MCP server is connected as <name>.` while a connector of that name is kept] → only for an action begun for
  a connector removed and replaced while it ran.
- [A rollback to the version before] → it reads a connector's secrets by its name: the connectors kept before this
  change work, one connected after it waits for its key or its sign-in again. Roll forward.

## Migration Plan

`0006_connectors_identified.sql` (D-3), applied by the core at its start. No step of the owner.
