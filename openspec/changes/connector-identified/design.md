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
| `internal/migrations/identified.go`, `migrations.Up` | The migration 6, of Go: the column `id`, and the secrets of the kept connectors sealed again under their identities by the `Reseal` that `Up` is given | D-3 |
| `secretspg.Sealer.Reseal` | New: a value sealed under one name, sealed under another | D-3 |
| `cmd/duq` (`openPostgres`) | Gives `migrations.Up` the sealer's `Reseal` | D-3 |
| `manager.vault` (`vault.go`) | Names a connector's secrets by its identity; reads none of a connector that is not kept; writes one only in its one place, for a connector the store keeps then (`put`); removes the secrets and the connector there (`remove`, in place of `forget` and `Manager.drop`); `errSignedOut` goes | D-2, D-6 |
| `manager` actions (`manager.go`) | One function runs an action on the connector of a name and answers for one that is gone; `unlessRemoved`, `Manager.tools` and the flag `kept` go; `keep` answers for a name at another address | D-1, D-4 |
| `manager` sign-in (`signin.go`) | The link, the grant and the tools are written for the connector the link was kept on | D-7 |
| `manager` provider (`provider.go`) | `kept` and `call` read `Store.List`; `call` answers for a connector that is gone | D-4, D-5 |
| `manager.catalogue` (`catalogue.go`) | The comments of `resolve` and `free` say what they do | D-8 |

No import changes; the rules of `.golangci.yaml` are as they were.

Read for this design: `gen_random_uuid()`, <https://www.postgresql.org/docs/current/functions-uuid.html> (a
version 4 UUID, in the core since PostgreSQL 13); `INSERT ... ON CONFLICT DO UPDATE ... RETURNING`,
<https://www.postgresql.org/docs/current/sql-insert.html> (`RETURNING` gives the row inserted or updated, and gives
none for `DO NOTHING`); `SELECT ... FOR UPDATE`,
<https://www.postgresql.org/docs/current/explicit-locking.html#LOCKING-ROWS>; goose's Go migrations,
<https://pressly.github.io/goose/documentation/provider/> (`NewGoMigration`, `WithGoMigrations`, `GoFunc.RunTx`);
`ALTER TABLE ... ADD COLUMN` with a volatile default, <https://www.postgresql.org/docs/current/sql-altertable.html>
(the table is rewritten, and the default is evaluated for each row).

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

  **A secret is written only for a connector that is kept.** The vault's one place, which a renewal of a grant and
  the deletion of the secrets took, is the place of every write of a secret and of the whole removal. `put` takes
  it, asks the store for the connector of the name, and writes when that is the connector it was given; otherwise
  it writes nothing and returns `connectors.ErrNotFound`, which is answered as D-4 says. `Key` and `Grants.Keep`
  write by it. `Grants.Renew` holds the place already and writes only after it read a grant there, which a removed
  connector has not. `remove` takes the place, deletes `connector/<id>` and `oauth/<id>`, then removes the connector
  by the store. So a write falls before a removal, which deletes what it wrote, or after it, and writes nothing.

  A removal that fails after the secrets leaves the connector kept without them, and the next removal finishes: the
  order that leaves no secret without its connector.

  *Rejected:* the secrets as sealed columns of the connector's row, and the rows of `secrets` written by the
  adapter of the connectors in the row's transaction. Refused by the owner: a key is kept in the table `secrets`
  behind the port `secrets` (`A-10`, `A-24`). *Rejected:* asking the store before the write without the place: a
  removal falls whole between the answer and the write. *Rejected:* removing the row first: a failure after it
  leaves both secrets for good. *Rejected:* deleting the secret a late write left: an undoing, and a sweep.

- **D-3 The identity is a random UUID, as text, for every connector.** The migration 6 is of Go
  (`internal/migrations/identified.go`), registered by `goose.WithGoMigrations`, in one transaction. It adds
  `id text NOT NULL UNIQUE DEFAULT gen_random_uuid()::text`, which gives every kept connector an identity of its
  own. Then it renames the secrets of the kept connectors, `connector/<name>` and `oauth/<name>`, to the names of
  their identities. The sealing binds a value to its row's name (the name is the additional data of
  XChaCha20-Poly1305 in `Sealer.Seal`), so a renamed row would not open: `Sealer.Reseal` opens each under its old
  name and seals it under the new one. `migrations.Up` takes that function from the composition root, which built
  the sealer of `DUQ_STORE_KEY`; the package imports neither the sealer nor the port. A secret that does not open
  fails the migration, and the core does not start. A secret of those two kinds that no connector has, which
  a removal before this change could leave, is deleted there, once: after it none can be left (D-2).

  *Rejected:* the name as the identity of the connectors kept before, by SQL alone: two forms of one thing.
  *Rejected:* `bigint GENERATED ALWAYS AS IDENTITY`: no gain over the UUID, and a cast in every name of a secret.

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

- [A secret of a kept connector does not open under `DUQ_STORE_KEY`] → the migration fails in its transaction, the
  core does not start, and nothing is changed. The key is the one the core already needs to read that secret.
- [`No MCP server is connected as <name>.` while a connector of that name is kept] → only for an action begun for
  a connector removed and replaced while it ran.
- [A rollback to the version before] → it reads a connector's secrets by its name and finds none: every connector
  waits for its key or its sign-in again. Roll forward.
- [A write of a secret and a removal wait for each other] → for the time of one read of the store and one write.

## Migration Plan

The migration 6 (D-3), applied by the core at its start. No step of the owner.
