## Why

The owner decided that the core does not fall from a failure of handling one message, one turn or one call, and that
a failure that reaches the model is shown to the model with its reason; a failure of Duq's own store is a failure of
the core, never told as a server that did not connect or did not answer, and never a reason to delete a connector.
A reading of the connectors against that decision found the places where the code does otherwise:

- A connection of a kept connector that fails deletes the connector and its secrets and leaves its sign-in under
  way; the sign-in then keeps a grant for a connector that is not kept, and the next connector of that name is
  reached with it. A renewal under way at a removal keeps its grant after the removal the same way.
- The core does not wait for the sign-ins under way when it stops, though `Every goroutine has a waiter` of
  `architecture` requires it: the wait was lost when the sign-ins were rebuilt.
- A failure of the store of secrets inside a call of a server or inside a sign-in is told as
  `<title> did not answer`, `did not connect` or `did not sign in`, and on the path of a connection deletes the
  connector.
- A connector's headers, its key among them, are sent to whatever address an SSE server names in its `endpoint`
  event.
- A sign-in that ended well is told as `did not start in time` when its start ran out meanwhile, and a request
  whose sign-in was stopped before its link is answered with an empty text.
- A deferred tool called by its own name, not through `tool_call`, runs without the check of its arguments.
- The manager calls the registry itself, against `The connectors' manager holds the owner's actions only`.

The same reading found code that is not needed, or that does the same in more lines than it takes.

## What Changes

- Dropping a connector — by its removal or by a connection that failed — first ends its sign-in under way and waits
  for that end, then deletes its secrets in the one place a renewal takes.
- The sign-ins gain `Close`, which ends every sign-in under way and returns after the last ended; the core calls it
  before it closes its database.
- An error of the store of secrets is marked where the vault reads and writes a secret, and an error a call of a
  server returns is split by that mark: the marked one is the core's error, the other the server's failure. A
  failure of the store after a sign-in's link is told to the owner as Duq's failure; the connector stays.
- A session sends the connector's headers only to the scheme and host of the connector's address and makes no
  request to another origin.
- A sign-in is told as late only when it failed; a request whose sign-in was stopped is answered with that reason.
- A deferred tool called by its own name is checked against its schema as `tool_call` checks it.
- The catalogue searches the registry; the manager no longer calls it.
- Removed: the checks of the shipped list at the start (`unshippable`); `cmd/duq/featured.json` and its reader, for
  a Go literal; the type `registry.Limit`; the count of the named tools in `SetState`; `needsKey`; the unreachable
  `unknown transport`; the map of the places of renewal, for one place; `compare` and `keepStates`, for one pass;
  the cause `errLate` and its two contexts, for one timer; the comparison that skips the write of an unchanged
  grant; the column `connectors.created_at`.
- Tests: `internal/secrets/secrets_test.go` (a constant against its copy), `countedPut` and
  `cmd/duq/featured_test.go` are deleted; the contract case of a state set during a replacement becomes two cases
  that do not depend on timing; the servers and the registry in memory keep one contract suite each with the real
  clients.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: a failure of Duq's own store is the core's; the ports `ToolStore`, `Servers` and
  `Registry`; what the manager offers; what is stored; the search limit.
- `connector-sign-in`: the end of a sign-in told as what happened; a store that fails in a sign-in; the port
  `Grants`.
- `connector-hardening`: a connector's headers go to its own origin only; a dropped connector leaves no sign-in and
  no grant behind.
- `tool-discovery`: a found tool called by its own name is checked.
- `secrets`: the requirement of the names of the secrets is replaced by one without the scenario that compares
  the names with their copies.

## Requirements of open changes this change builds on

`structure-connectors` is merged and not archived; its delta is the latest text of these requirements, and the
MODIFIED requirements here are written from it. This change is archived after `structure-connectors`.

| Capability | Requirement | Latest text in |
|---|---|---|
| `external-connectors` | `external-connectors is built of these packages` | `structure-connectors` (ADDED) |
| `external-connectors` | `The port connectors.ToolStore` | `structure-connectors` (ADDED) |
| `external-connectors` | `The port connectors.Servers` | `structure-connectors` (ADDED) |
| `external-connectors` | `The port connectors.Registry` | `structure-connectors` (ADDED) |
| `external-connectors` | `What the manager offers the composition root`, removed and replaced | `structure-connectors` (ADDED) |
| `external-connectors` | `What external-connectors stores` | `structure-connectors` (ADDED) |
| `external-connectors` | `The configuration of external-connectors` | `structure-connectors` (ADDED) |
| `connector-sign-in` | `The port connectors.Grants` | `structure-connectors` (ADDED) |
| `tool-discovery` | `The port tools.Provider as the discovery wraps it` | `structure-connectors` (ADDED), with `New` and `Of` as `spare-wheels` D-2 left them |
| `connector-hardening` | `A sign-in ends cleanly` | `openspec/specs` |
| `secrets` | `The name of a secret is built in one place`, removed and replaced | `openspec/specs` |

`reading-1` adds one requirement to `architecture` and modifies none of these.

What `structure-connectors` pinned and this change takes away, each rewritten in the delta: the refusal of a
shipped server by `manager.New` and the file `cmd/duq/featured.json` (`What the manager offers the composition
root`, removed with its scenario `Pipeline: A shipped server Duq cannot connect stops the manager` and replaced by
`The manager is built of its ports and the shipped list`); the range 1 to
100 of `DUQ_CONNECTORS_SEARCH_LIMIT` (`The configuration of external-connectors`); `ErrNotFound` of `SetState` for
a tool that is not kept (`The port connectors.ToolStore`); the name `keepStates` in a scenario
(`external-connectors is built of these packages`); the column `created_at` in the DDL
(`What external-connectors stores`); the write skipped for a grant that did not change
(`The port connectors.Grants`).

## Impact

Code: `internal/connectors` and every package under it, `internal/discovery`, `internal/secrets` (one test file
deleted), `cmd/duq/featured.go`, `cmd/duq/featured.json` and `cmd/duq/featured_test.go` (deleted),
`internal/migrations` (one migration added). Outside these, only what the removals force: `cmd/duq/core.go` (the
type of the search limit, `manager.New` without an error, the call of `SignIns.Close`), `cmd/duq/main_test.go` (the
case of a search limit of 101), `test/integration/connectors_test.go` (`manager.New` without an error), `AGENTS.md`
(the rows of `cmd/duq`, `internal/connectors/manager` and `internal/connectors/connectorstest`).

Stored:

- The table `connectors` loses the column `created_at`: nothing reads it. A migration drops it; the other columns
  and `connector_tools` stay as they are.
- The secrets `connector/<name>` and `oauth/<name>` keep their names and their form. No secret is added.
- Nothing new is kept in memory across calls: a grant's token still lives only in the session that uses it.

Dependencies: none added, none removed.

Deliberately absent:

- No long-lived token source per connector. It would keep the token in memory beside the secret `oauth/<name>`,
  one fact in two places, with an eviction at a removal, at a new sign-in and at a refused renewal; the renewal
  keeps its shape, a source per session that reads the grant kept last in the one place of renewal (design D-9).
- No lock of a connector: a tool call that begins a sign-in between the two statements of a removal is not closed
  (design, Risks).
- No row type of Postgres apart from `connectors.Connector`, and no type of a secret's name: the first adds code
  for no change the owner or a test observes, and `structure-connectors` D-2 decided it; the second changes
  `internal/provision`, `internal/credentials/store` and `internal/nodes/link`, files of other changes in flight.
- No retry, no cache, no new timer, limit, variable, table or flag. The time before a link stays
  `DUQ_CONNECTORS_TIMEOUT`, measured by one timer in place of two contexts.
- No change to what a result's content that is not text becomes, and none to `deploy/.env.example`.
