## Why

A sign-in to an MCP server that is under way lives only in the memory of the core, and the connector's row is
written before the server has answered. Everything that went wrong at the end of a sign-in came from these two
facts, and was repaired in place twelve times:

- A core that is killed while the owner holds a link tells nothing. The row stays `waits for a sign-in`, the link in
  the conversation is dead, and nobody says so. A core that stops in order tells it only because a notice is given
  while it stops, past the end of its own context, by code that exists for nothing else.
- A connection writes the row first and asks the server second. A server that fails, or that cannot be signed in to,
  is then answered by deleting the row and its secrets again; a core that dies between the two leaves a connector
  nobody connected.
- Whether a sign-in ended by itself, by the removal of its connector or by the core's stop is worked out from the
  memory of the process: a table of the sign-ins that is compared and emptied in three places.

`AGENTS.md`: state that must survive a restart is kept in Postgres, in exactly one place.

## What Changes

- That a sign-in to a connector began — its link was given to the owner, and its outcome is owed — is kept in the row
  of the connector, in one column, by the store of connectors. It is written before the link is given, and ended in
  the one write of the outcome: with the connector's tools when the sign-in connected the server, alone otherwise.
- A sign-in the core's end cut short is ended by one rule, when the core next starts: every connector whose row says
  that a sign-in began is told to the owner as a link that is no longer good, and the row says that it ended. The
  rule does not know whether the core stopped or was killed. A core that stops gives no notice of its own.
- **BREAKING** (what the owner observes): after the core was killed while the owner held a sign-in link, Duq tells
  the owner, once it runs again, that the link is no longer good. Before, it told nothing.
- A new connector is kept only once there is something to keep of it: when it waits for a key, when the link of its
  sign-in is given, or when its tools were read. A connection of a new server that fails writes nothing and deletes
  nothing. A connector that was kept before — one that waited for a key or for a sign-in — is still removed with its
  secrets when its connection fails, as `external-connectors` and `connector-hardening` say.
- What follows a sign-in whose exchange with the server succeeded — the write of its outcome and its notice — runs
  past the core's stop and before a removal of the connector that waits for it.
- Removed: the notice given while the core stops, the comparison of the sign-ins in memory at their end, the two
  kinds of sign-in as values with their own ends and undoings, and the deletion after a failed connection of a
  server that was never kept.

## Decisions for the lead

None is open. The brief of the tech lead fixes the one decision that changes what the owner observes: a sign-in the
core's end cut short is told at the next start, whether the core stopped or was killed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `connector-sign-in`: where a sign-in that began is kept, how a sign-in the core's end cut short is ended and told,
  what a store that fails before a link leaves, and what runs past the core's stop.
- `external-connectors`: the ports `connectors.Store` and `connectors.ToolStore`, the table `connectors`, when a new
  connector is kept, and the failure of the store while a kept connector whose connection failed is removed.

## Requirements of open changes this change builds on

`sign-in-return` and `audit-faults` (merged, not archived) are archived before this change. The code this change is
written on is `master` with both implemented.

| Capability | Requirement | Latest text in |
|---|---|---|
| `connector-sign-in` | `The sign-ins under way are held by the manager alone` | `sign-in-return` (ADDED) |
| `connector-sign-in` | `The port connectors.Return` | `sign-in-return` (ADDED) |

Every other requirement is written from `openspec/specs/`. `local-connectors`, which is not implemented, modifies
`What external-connectors stores` too: it is written again on this change's text when it is taken up.
`A connector removed while it is used is told as not
connected` of `audit-faults` stays as it is: the owner's commands run beside the model's tools, so a connector may be
removed between an action's read and its write whatever a sign-in does, and the answer is the store's own
`ErrNotFound` of the one write, named in one place (`unlessRemoved`).

## What is stored

- `connectors.signing_in`, `boolean NOT NULL DEFAULT false`, added by the migration
  `0005_connectors_signing_in.sql`. It is true from the moment the link of a sign-in to the connector is given until
  the sign-in's outcome is written. It exists because a sign-in that began is owed an outcome the owner is told, and
  the core that owes it may end first: the next core reads the column and ends the sign-in. It is read at the start
  of the core, and nowhere else.
- Nothing else. No table, no secret, no variable. The link, its `state` and the PKCE verifier are not stored: the
  exchange they belong to is one open request of the process, which a new process cannot go on with.

## What is deliberately absent

- Going on with a sign-in after a restart. The authorization code is exchanged by the SDK's handler inside one call
  that holds the verifier; a new core has no such call. A sign-in a restart cut short is ended, and the owner asks
  for a new link.
- A notice at the core's stop. The stop writes and tells nothing of a sign-in under way; the start does.
- An outbox of notices. The outcome is written, then told; a core killed between the two tells nothing of that one
  sign-in. The journal and the table `connectors` are behind two ports, and no transaction spans them.
- One transaction over the grant and the connector. The grant is the secret `oauth/<name>`, behind the port
  `secrets`; it is kept by the client of the servers before the outcome is written. A core killed between the two
  leaves a kept grant and a sign-in that began: the start ends the sign-in, and the next connection reads the tools
  with the kept grant.
- A time of the sign-in's beginning, a count of attempts, a kind of sign-in. Whether a sign-in connects a server or
  signs in to a connected one again is read off the connector: it is connected or not.
- A lock over a connector, a retry, a reconciliation of rows at the start other than the one rule.
- A new store method that writes a new connector with its tools at once: a new connector whose server answered is
  kept by `Add` and then `ReplaceTools`, both after the answer. A core killed between them leaves the connector kept
  and not connected, which the next connection finishes.

## Impact

Code: `internal/connectors` (`Connector.SigningIn`, `Store.SetSigningIn`, `ready` of `Return.Await` returns an
error), `internal/connectors/manager` (`signin.go`, `manager.go`, `provider.go`), `internal/connectors/postgres`,
`internal/connectors/hub`, `internal/connectors/connectorstest` (the store and the return in memory, the contract
suite), `internal/migrations` (`0005_connectors_signing_in.sql`), `cmd/duq` (`core.go`: the rule runs at the start).
Configuration: none. Dependencies: none. Documents: `AGENTS.md` (the rows of `internal/connectors/manager` and of
`internal/connectors/postgres`).
