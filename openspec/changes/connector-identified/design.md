## Context

**What is kept of a connector, and where.** A connector is a row of `connectors`, with its tools in
`connector_tools`, behind the ports `connectors.Store` and `connectors.ToolStore`, both implemented by
`internal/connectors/postgres`. The keys the owner gave it and the grant of its sign-in are two rows of the table
`secrets`, `connector/<name>` and `oauth/<name>`, behind the port `secrets.Store`. The name is all that joins the
three.

**How the manager acts.** Every action reads the connector by its name (`known`, `Store.Get`), most then ask the
server, which takes up to `DUQ_CONNECTORS_TIMEOUT`, and then write by the name: `ReplaceTools(name)`,
`SetState(name)`, `SetSignIn(name)`, `secrets.Put(secrets.Connector(name))`, `secrets.Put(secrets.OAuth(name))`.
`Store.Add` changes nothing and says nothing when the name is kept (`signin-kept`, D-2). A removal deletes the two
secrets, then the row (`drop`), in two calls.

**What goes wrong.** Between the read and the write the owner, or the model beside a command, removes the connector
and connects another under the name. The write lands on the other: its key (F7), its grant, its tools (F196), the
link of its sign-in. The reads have the same fault: `vault.server` reads the secrets by the name, so a call begun
for one connector is sent with the key of the other. `unlessRemoved` answers the case "the name is gone" in eight
places and cannot see the case "the name is another's".

**What stays as it is.** `commands-apart` made `SetSignIn` conditional and removed `SignIns.one`; the waits of the
sign-ins are held by the name in the process (`SignIns`); renewals of a grant take one place, `vault.renewal`, one
at a time. None of the three is changed here.

## Structure

No package, table, process, goroutine, variable or library is added. Three columns are added to `connectors`, and
one port, `connectors.SecretStore`, to `internal/connectors`.

| Name | What changes | Decision |
|---|---|---|
| `connectors.Connector` | Gains `ID`, the identity the store gave; zero for a connector that is not kept; never read from JSON | D-1 |
| `connectors.Listed` | New value: a connector with its tools, as `Store.List` returns them | D-6 |
| `connectors.Secrets` | New value: the keys by the header's name, and the grant | D-2 |
| `connectors.Store` | `Add` returns the connector kept under the name; `List` returns every connector with its tools; `Remove` and `SetSignIn` take the connector | D-1, D-6 |
| `connectors.ToolStore` | `ReplaceTools`, `Tools` and `SetState` take the connector | D-1 |
| `connectors.SecretStore` | New port: `Secrets`, `SetKeys`, `SetGrant`, each of the connector it is given | D-2 |
| `connectors.Grants` | `Renew` with no grant kept returns `ErrNotFound` | D-7 |
| `connectors/postgres.Store` | Implements the three ports; `New` is given the sealing; every write names `id`; `List` is one statement | D-1, D-2, D-3, D-6 |
| `connectorstest.Store`, `connectorstest.Grants`, `connectorstest.Contract` | The same in memory, an identity from a counter; the suite gets the cases of the identity and of the secrets | D-1, D-2, D-7 |
| `internal/migrations/0006_connectors_identified.sql` | The three columns, the move of the sealed values, the deletion of the two kinds from `secrets` | D-4 |
| `manager.Dependencies` | `Keys secrets.Store` goes; `Secrets connectors.SecretStore` comes | D-2 |
| `manager.vault` (`vault.go`) | Reads and writes through `SecretStore` by the connector; `forget`, `errSignedOut`, `readSecret` and `writeSecret` go; `renewal` stays for renewals | D-2, D-7 |
| `manager` actions (`manager.go`) | One function runs an action on the connector of a name and answers for one that is gone; `unlessRemoved`, `Manager.tools`, `drop`'s two steps and the parameter `kept` go; `keep` answers for a name at another address | D-1, D-5 |
| `manager` sign-in (`signin.go`) | The link, the grant and the tools are written to the connector the link was kept on | D-8 |
| `manager` provider (`provider.go`) | `kept` and `call` read `Store.List`; `call` answers for a connector that is gone | D-5, D-6 |
| `manager.catalogue` (`catalogue.go`) | The comments of `resolve` and `free` say what they do | D-9 |
| `cmd/duq` (`outside.go`, `core.go`) | The store of connectors is built with the sealing of the store of secrets, and given to the manager as its three ports | D-3 |
| `.golangci.yaml` | The strict list of `connectors/postgres` gains `internal/secrets`; the one of the manager loses `internal/secrets` and `internal/secrets/secretstest` | D-3 |

`internal/connectors` imports what it imported. `internal/connectors/postgres` imports `internal/secrets` for the
two names `secrets.Connector` and `secrets.OAuth` and declares, for what `New` is given, the interface of two
methods it calls, `Seal` and `Open`; `*internal/secrets/postgres.Sealer` satisfies it, and only `cmd/duq` imports
that package, as today.

Read for this design: identity columns of PostgreSQL, <https://www.postgresql.org/docs/current/ddl-identity-columns.html>
and `ALTER TABLE ... ADD COLUMN`, <https://www.postgresql.org/docs/current/sql-altertable.html> (a column added
with `GENERATED ALWAYS AS IDENTITY` is filled for the rows the table holds, and a value of its sequence is not
given twice); `SELECT ... FOR UPDATE`, <https://www.postgresql.org/docs/current/explicit-locking.html#LOCKING-ROWS>;
the transaction of a goose SQL migration, <https://pressly.github.io/goose/documentation/annotations/> (a migration
runs in one transaction unless it says `NO TRANSACTION`).

## Decisions

- **D-1 The store gives a connector its identity, and every write that follows a read names it.** `Add` keeps the
  connector and returns it with its `ID`. A name that is kept is not replaced: `Add` changes nothing and returns the
  connector that is kept, with its own `ID` and address. `Get` and `List` return the `ID`. `Remove`, `SetSignIn`,
  `ReplaceTools`, `Tools`, `SetState`, `Secrets`, `SetKeys` and `SetGrant` take the connector and act on the row of
  its `ID`. For a connector that is not kept each returns `ErrNotFound` and changes nothing, whatever is kept under
  its name. `Remove` alone is no error then: the connector is gone, which is what was asked, so two removals of one
  connector both answer as a removal with no case in the manager.

  In Postgres each of `Remove`, `SetSignIn`, `SetKeys` and `SetGrant` is one statement with `WHERE id = $1`.
  `ReplaceTools` and `SetState` are the transactions they are today, whose first statement takes the row by its
  `id` (`UPDATE ... WHERE id = $1`, `SELECT ... WHERE id = $1 FOR UPDATE`); the statements over `connector_tools`
  name the connector by its name inside that transaction, where the row is locked and its name cannot be given to
  another. `Tools` reads by the `id` in one statement.

  A connector with `ID` zero is one that is not kept, so the manager no longer carries a `kept` flag beside the
  connector through the connection and the sign-in. Of such a connector no secret is read: it has none.

  *Rejected:* the name with the address as the identity. A connector removed and connected again at the same
  address is another connector: the owner removed the first with its key. *Rejected:* a version column compared at
  the write. It says "the row changed", which is true of every write, not "the row is another".

- **D-2 A connector's secrets are two sealed columns of its row.** `SecretStore.Secrets` returns the keys and the
  grant of the connector it is given; `SetKeys` and `SetGrant` each keep one of them in place of what was kept and
  leave the other. A removal deletes the row, and so the two with it: the secrets are written to, and deleted with,
  exactly one connector, by one statement, and no order of two calls is left to get wrong.

  The manager reads a connector's secrets once before each call of its server, and gives the server what it read.
  `Key` reads them, adds the value of the header that waits, and writes them by `SetKeys`: a removal or a
  replacement between the read and the write is `ErrNotFound`, and the key is kept nowhere. A key is given by a
  command alone and commands run one at a time (`commands-apart`), so two writes of one connector's keys never
  meet, and the write replaces the whole object.

  *Rejected:* the rows of `secrets` kept, written by the adapter of the connectors in one transaction with the
  check of the row (the first reading of the brief). The row `connector/<name>` would still be joined to its
  connector by the name: the unit would hold only as long as every writer opened that transaction, and
  `secrets.Store.Put(secrets.Connector(name))` would stay possible beside it. Two adapters would write one table.
  The reads have the fault too (a call sent with the key of the connector that took the name), so they would move
  to the adapter of the connectors as well, and nothing of a connector would be left behind the port `secrets` but
  the table. As columns, a secret without its connector cannot be stored at all.
  *Rejected:* a foreign key from `secrets` to `connectors`. It needs a column in `secrets` for every kind of owner,
  and it would reference the name.

- **D-3 The sealing is the one of the store of secrets, under the names the values were sealed under.**
  `connectors/postgres.New` is given the sealing `cmd/duq` builds once from `DUQ_STORE_KEY` for both stores. The
  keys are sealed under `secrets.Connector(name)` and the grant under `secrets.OAuth(name)`, as their rows were, so
  that the values the migration moves open as they are. No cipher, key or variable is added, and `A value SHALL
  open only under the name it was kept under` of `secrets` holds for the columns as for the table.

  *Rejected:* sealing under the identity. The moved values would have to be opened and sealed again by a program
  that holds the key, a migration in Go; and nothing copies a sealed value from one row to another.

- **D-4 The migration moves the sealed bytes in SQL, in one transaction.** `0006_connectors_identified.sql`:
  adds `id bigint GENERATED ALWAYS AS IDENTITY UNIQUE`, `sealed_keys bytea` and `sealed_grant bytea` to
  `connectors`; sets, for every connector, `sealed_keys` to the column `sealed` of the row `connector/<name>` of
  `secrets` and `sealed_grant` to that of `oauth/<name>`, null when there is none; deletes from `secrets` every row
  whose name begins with `connector/` or `oauth/`. A row of those kinds whose connector is not kept is what F7 left
  behind, and goes. goose runs the file in one transaction: a failure leaves the database as it was, and the core
  does not start.

- **D-5 The manager answers for a connector that is gone in two places.** One function reads the connector of a
  name, runs the action on it, and answers `No MCP server is connected as <name>.` when the action returns the
  store's `ErrNotFound`: the connector was removed while the action ran. `Key`, `SetTools`, `Refresh`, `Remove`,
  the connection of a kept connector and the cards of `connectors_set_tools` and `connectors_remove` run through
  it; what each answers for a name that is not kept when it begins is as today (`Nothing asks for a key.` for
  `Key`). The second place is `call`, whose answer is the result of a tool: an error result with the same text.
  The error is looked for in the chain, so a renewal inside a call of the server that found its connector gone
  answers the same. `unlessRemoved` and its eight calls go.

  The text is one for "removed" and for "removed, and another connected under the name": the store is asked about
  an identity and answers that it is not kept. Telling the two apart would take a second read by the name after the
  write, a check of the kind this change removes.

  A connection of a server that was not kept learns of a taken name from `Add`: when the connector it returns is at
  another address, `keep` answers `<name> is connected at another address: <address>.` and nothing more is
  written; when it is at the same address, the connection goes on with that connector, as two connections of one
  address did before. This is the one comparison, in `keep`, for the three paths that add: the wait for a key, the
  tools, the link of a sign-in.

- **D-6 The list is one read.** `Store.List` returns every connector by name with its tools by position, in one
  statement (`connectors LEFT JOIN connector_tools`, ordered by the name and the position). `Manager.kept`, which
  gives the model the tools and finds the tool of a call, and `Manager.List` read it; `Manager.tools` goes. The
  three lists a call makes in the three layers (the gate, the discovery, the manager) stay; each is one statement
  in place of one and two per connector.

  `Manager.List` says `waits for a key` of a connector that is not connected and declares a header asked of the
  owner; for that it reads the secrets of such a connector, by its identity. One removed between the list and that
  read is left out of the answer. The list does not open the keys of every connector: the tools are given to the
  model on every step, and a connected connector waits for nothing.

- **D-7 A renewal with no grant kept is `ErrNotFound`.** `Grants.Renew` returns `connectors.ErrNotFound`, in the
  chain of its error, when the connector holds no grant or is not kept. The manager's `grants` are of one
  connector, by its identity: `Keep` is `SetGrant`, and `Renew` takes the place of a renewal, reads the grant,
  calls `renew`, and writes by `SetGrant`. `errSignedOut` goes, and `call` matches no error of its own. The double
  `connectorstest.Grants` returns the same error in place of its panic.

  A removal takes no place of a renewal and waits for none: it deletes the row. A renewal that ends afterwards
  writes by the identity, is told `ErrNotFound`, and keeps nothing; the call it served answers that the connector
  is not connected (D-5).

- **D-8 A sign-in writes to the connector its link was kept on.** In `ready` of `Return.Await` the wait keeps the
  connector when it was not kept (`keep`, D-5), then writes its link by `SetSignIn` of that connector, and goes on
  with it: its `Grants` keep the grant on it, `connected` keeps its tools on it, and the end of the link is written
  to it. A name another address holds when the link is to be kept ends the exchange as a sign-in another stands in
  place of does: the request is answered with the text of D-5, no link is kept or given, and nothing more is
  written or told.

  A sign-in that finds its connector gone, the store's `ErrNotFound`, keeps nothing. Before its link the error is
  the answer of the request that began it, which D-5 turns into the text. After its link it ends as a sign-in its
  removal ended: it tells nothing. `Remove` still ends the waits of the name before it deletes; the identity
  covers the wait that began between the two.

- **D-9 The catalogue chooses a name; the store answers for it.** `free` chooses between two names by what is kept
  when it looks, and its second name is not looked up. Whether the name is taken is answered at the write (D-5).
  The comments of `resolve` and `free` say so; no code of the catalogue changes.

## Alternatives

- **Serialise in the manager**: one place held over the read and the write of a key and over both deletions of a
  removal. Refused by the tech lead: it is a lock over the origin, held in the process, and it leaves the two ports
  joined by a name.
- **Keep the connector before its server is asked**, so that every later write has an identity from the start.
  Refused: a connection that fails would have to delete what it wrote, the compensation `signin-kept` removed (`A
  new connector is kept once there is something to keep`).
- **The identity in the frozen arguments of an approval card.** Not taken: it is another moment (the owner's own
  time between a card and its approval) and another requirement (`connector-hardening`), and the brief names the
  write after a call of a server.

## Risks

- [The migration cannot be undone by the version before] → that version reads the keys and the grants from the
  table `secrets`, which holds none any more: every connector with a key waits for it and every signed-in one asks
  for a sign-in. Roll forward.
- [The move is not run by the pipeline on rows that exist] → the pipeline applies `0006` to an empty database and
  runs the contract suite on its tables; the move itself is verified on the production installation, whose
  database holds a connector with a key and one with a sign-in. A failure of the migration there leaves the
  database as it was and the deployment red.
- [`No MCP server is connected as <name>.` is answered while a connector of that name is kept] → only to an action
  begun for a connector that was removed and replaced while it ran. The next action reads the one that is kept.
- [A sealed value that does not open fails the action that reads it] → as today for a row of `secrets`: the error
  names the secret and `DUQ_STORE_KEY`. A removal reads no secret and still removes the connector.
- [A renewal that ends after a removal has asked the authorization server for a token nobody keeps] → the token
  is dropped with the answer; the connector is gone.

## Migration Plan

One migration, `0006_connectors_identified.sql` (D-4), applied by the core at its start, as every migration. No
step of the owner. No rollback: roll forward.
