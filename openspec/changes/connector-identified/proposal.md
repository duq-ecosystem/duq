## Why

Six findings of the audit of 2026-12-22 (F7, F196, F83, F147, F80, F30) have one origin, and it is in the manager
of the connectors, not in where a key is kept.

**The root.** An action of the manager reads a connector once, holds that value across a call of the server, which
takes up to `DUQ_CONNECTORS_TIMEOUT`, and then writes with nothing of the value but its `Name` (the lines are those
of `master` before this change):

- `finish` (`internal/connectors/manager/manager.go:219`) holds `c` across `m.definitions` (`:231`) and gives it to
  `connected` (`:247`), which writes `ReplaceTools(ctx, c.Name, …)` (`:256`) after `keep` (`:193`), whose
  `Store.Add` says nothing when the name is taken;
- `Key` (`:307`) reads `c` (`:308`) and writes `secrets.Connector(name)` (`:321`);
- `Refresh` (`:375`) reads `c` (`:376`), asks the server (`:380`), writes `ReplaceTools(ctx, connector, …)` (`:389`);
- `exchange` (`signin.go:166`) holds `c` across `client.SignIn` (`:178`) and writes `SetSignIn(…, c.Name, link)`
  (`:184`); `signIn` writes by `c.Name` again (`:129`, `:136`);
- `grants` (`vault.go:80`) keeps and renews the grant of a `name`, and `vault.server` reads the keys and the grant
  of `c.Name` for a call begun for `c`.

The value the manager holds cannot say which connector it is: `connectors.Connector` has no field that a connector
removed and connected again under the name would not share. So the ports cannot be told either: every write of
`connectors.Store` and `connectors.ToolStore` takes `name string` (`internal/connectors/connectors.go:73-90`), and
the name of a connector's secret is built from the connector's name (`internal/secrets/secrets.go:29`, `:32`). The
store is never asked "is this still the connector I read", because nothing could ask it. `unlessRemoved`, in eight
places, and `Manager.tools` answer afterwards for the one case a name can show: "nobody has this name now".

What follows from it: the key of one server is sent to another of the same name (F7), the tools of one server are
kept under another (F196), no test removes a connector under `Key` (F83, third case), the catalogue promises a free
name it cannot promise (F147), the list is one read and two more per connector (F30). F80 is the same kind of gap
in a port: `Grants.Renew` does not say what it returns with nothing kept.

The audit's repairs are not taken: undoing the write of the key (F7), a lock per name (F195), the kept row
returned by `Add` for one path only (F196), a double that returns an error the port does not name (F80).

Where a key is kept is not changed: the table `secrets`, behind the port `secrets`, as `A-10` and `A-24` say.

## What Changes

- **A connector has an identity.** The store gives a connector an identity when it keeps it, and never gives it to
  another. `Connector.ID` carries it, set by the store alone; a connector without one is not kept.
- **The manager writes for the connector it read.** Every write of the ports that follows a read takes the
  connector: `Remove`, `SetSignIn`, `ReplaceTools`, `Tools`, `SetState`. The store answers `ErrNotFound` for a
  connector that is gone, whatever is kept under its name. `Add` returns the connector kept under the name: the one
  it added, or the one that stood.
- **A connector's secrets are named by its identity.** `secrets.Connector` and `secrets.OAuth` take the identity:
  the rows are `connector/<identity>` and `oauth/<identity>` of the table `secrets`. An identity is never given
  again, so no connector can read or write the secret of another, whatever its name.
- **The list is one read.** `Store.List` returns every connector with its tools, in one statement.
- **The port names a renewal with nothing kept**: `connectors.ErrSignedOut`.
- **BREAKING** for the ports: `connectors.Store` (`Add`, `List`, `Remove`, `SetSignIn`), `connectors.ToolStore`
  (all three methods), `connectors.Grants` (`Renew`).
- Removed: `unlessRemoved` and its eight calls; `Manager.tools`; the manager's private `errSignedOut`; the flag
  `kept` carried through the connection and the sign-in.

## What is left when a removal and a write meet

A removal ends the sign-in under way, deletes the two secrets of the connector's identity, then the row: calls over
two ports, which no transaction spans. This is stated, not hidden.

- **A failure between the calls** leaves the connector kept without its secrets: it waits for its key again, and
  the next removal finishes. That is as today, and nothing is left without its connector.
- **A write that lands after the deletion of the secrets** — a key given, or a grant kept, for a connector whose
  removal is under way — leaves one sealed row in `secrets` under the identity of a connector that is gone. Nobody
  reads it: the manager reads a secret only by the identity of a connector the store has just returned, and the
  store never returns that identity again. It is sealed, it is sent to no server, and nothing lists it. It is not
  removed either: a sweep would be a reconciliation, and a transaction over both tables would take a connector's
  key out from behind the port `secrets`.

Before this change the same write left a row under the name, which the next connector of that name read and sent.

## What the owner observes differently

- A key, a refresh, a setting of tools, a connection, a sign-in or a call that ends after its connector was removed
  and another was connected under the name answers `No MCP server is connected as <name>.` and changes nothing of
  the other. Before, it wrote onto the other.
- A connection of a new server whose name another address took while its server was asked answers
  `<name> is connected at another address: <address>.` Before, it answered `is connected`.
- Nothing is read from the store of secrets for a server that is not kept: it has no identity and no secret. So a
  store of secrets that fails cannot fail the sign-in of a new server before its link.
- `/connectors` and the tools given to the model are one read: a connector removed in that moment is named in that
  one answer.
- A sign-in that ends after its connector was removed tells nothing. Before: `Duq failed while signing in to …`.
- Nothing else. The deployment asks for no key and no sign-in again.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: the identity of a connector, the ports `connectors.Store` and `connectors.ToolStore`,
  what is stored, what an action whose connector is gone answers, the whole read.
- `connector-sign-in`: which connector a sign-in writes to, the port `connectors.Grants`.
- `secrets`: the name of a connector's secret.

## Requirements of open changes this change builds on

`signin-kept`, `sign-in-return`, `audit-faults`, `connector-error-kinds` and `commands-apart` (merged, not archived)
are archived before this change.

| Capability | Requirement | Latest text in |
|---|---|---|
| `external-connectors` | `The port connectors.Store` | `commands-apart` |
| `external-connectors` | `The port connectors.ToolStore` | `signin-kept` |
| `external-connectors` | `What external-connectors stores` | `signin-kept` |
| `external-connectors` | `A connector removed while it is used is told as not connected` | `audit-faults` |
| `connector-sign-in` | `What connector-sign-in stores` | `signin-kept` |
| `connector-sign-in` | `A store that fails in a sign-in is told as Duq's failure` | `signin-kept` |

Every other requirement is written from `openspec/specs/`. A scenario this change does not modify that says "the
secret `connector/<name>`" or "`oauth/<name>`" means the secret of the connector `<name>`, kept under its identity.

## What is stored

- **`connectors.id`**, `text`, unique, not null, by default a random UUID as text. It exists because a name is
  given again after a removal, and a write must say which connector it was begun for. The connectors kept before
  this change get their name as their identity, so their secrets stay the rows they are, sealed under the names
  they were sealed under. A UUID is never a connector's name (a name has at most 24 characters), so no later
  connector gets such an identity.
- The rows of `secrets` are the rows they were; a connector kept from now on has `connector/<its UUID>` and
  `oauth/<its UUID>`. No row is moved, sealed again or deleted by the migration.
- Nothing else: no table, no other column, no variable.

## What is deliberately absent

- A lock, a place or a queue around a read and a write; a second read before a write; a retry.
- A removal of the row a late write left in `secrets` (above), and a transaction over `connectors` and `secrets`.
- A text of its own for "removed and connected again".
- An identity in the arguments an approval card froze: that moment is the owner's own, not a call of a server.
- What the audit asks of a key with white space (F83, the other two cases): the owner has not decided it.
- `SignIns` held by the identity: its waits stay held by the name, in the process (the audit's source 5).
- A change of the place a renewal takes, and of the removal's wait for it.

## Impact

Code: `internal/connectors` (the value and the ports), `internal/connectors/postgres`,
`internal/connectors/connectorstest`, `internal/connectors/manager`, `internal/secrets` (the two names),
`internal/migrations` (`0006_connectors_identified.sql`), `test/integration`.
Configuration, dependencies, processes, tables: none. One column of `connectors`.
Documents: `AGENTS.md` (the rows of `internal/connectors`, `internal/connectors/postgres`, `internal/secrets`).
