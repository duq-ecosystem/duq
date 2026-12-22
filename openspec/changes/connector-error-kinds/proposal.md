## Why

What a connected MCP server did and what Duq itself failed at travel from the client of the servers to the manager as
one kind, an `error`, and the manager tells them apart afterwards by marks. Three repairs were laid over that one
place, and its origin stayed:

- An error of the store of secrets is marked where it is read and written (`errStore`), an error of the hub by
  `ErrReturn`, and `apart` sorts by the marks. An error nobody marked is, by default, the server's failure: it is told
  as `did not connect` or `did not sign in`, and it removes a kept connector with its key.
- The client names a server that asks for a sign-in by a flag it sets at any response with the status 401 and reads
  after the session: any error after any 401 is `ErrUnauthorized`.
- A refusal of another address is one more flag, read in the same place after the fact.

Beside it, three errors are replaced by a value that hides them:

- A tool whose input schema Duq cannot read is kept at the connection, searched with empty fields and refused only
  when it is called.
- A notice the journal does not take is written to the log, and the core goes on: the outcome of that sign-in is
  told to nobody.
- A removal deletes the secrets and the row by two calls of two ports; which order they have and why is written
  nowhere, and the order was changed once already.

`AGENTS.md`: fix the place where the defect originates; raise on an unexpected condition; no fallback path and no
silent default.

## What Changes

- The port `connectors.Servers` returns three things apart: the result, what the server did instead of what it was
  asked (`connectors.Failure`: its kind and its cause), and an error, which is Duq's own failure and nothing else.
  The kinds are `Refused` (the server answered 401, or asks a session that does not sign in for a sign-in),
  `Answered` (an answer Duq cannot go on with) and `Unreachable` (no answer reached Duq).
- The client of the servers decides which of the three it is where it sees it: its transport notes what the outside
  did in a session, and a step of Duq's own that fails inside a session — the fetch of a sign-in, the keeping or the
  renewal of a grant — is Duq's. A session that failed without any exchange is Duq's failure. There is no default
  kind, and nothing is sorted after the fact.
- **BREAKING** (what the owner observes): a kept connector that is not connected is removed with its secrets only
  when its server refused it — answered 401 — and gave no sign-in link. Before, any failure of its connection removed
  it: a server that could not be reached once deleted the key the owner had given. Now such a connection answers
  `<title> did not connect: <cause>` and keeps the connector, its key and the sign-in under way.
- The removal of a connector is one ordered rule, stated with its reason: the wait of its sign-in is ended, its
  secrets are deleted, then its row with its tools.
- **BREAKING** (what the model observes): a tool whose input schema Duq cannot read is left out where its definition
  is read, at the connection and at a refresh, and named after `Left out:`. The discovery returns an error for a
  listed tool with such a schema, at a search and at a call, and replaces it by nothing.
- **BREAKING** (what the owner observes): a notice the journal does not take ends the core with the journal's error,
  as every other append the journal refuses does. Before, the error went to the log and the core went on.
- Removed: `errStore` and its two wraps, `apart`, `connectors.ErrUnauthorized`, the three flags of the client's
  transport and `told`, the fetch `refuse`, the removal of a kept connector after a failure that is not a refusal,
  the error result of a tool with an unreadable schema, the empty fields of a search, the log line of a notice.

## Decisions for the lead

None is open. The brief of the tech lead is this change's approval and fixes the three decisions that change what is
observed: only a refusal removes or signs out a connector; a tool whose schema cannot be read is refused where it is
read; an error is never replaced by an empty value.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: the port `connectors.Servers`, what a failure is told as, when a kept connector is removed,
  the order of a removal.
- `connector-sign-in`: the sign-in of the port `connectors.Servers`, how a refusal of the authorization server is
  returned, what a notice the journal does not take does.
- `connector-hardening`: which tool definitions are left out, when a connector is dropped, the errors of a bounded
  answer.
- `tool-discovery`: a tool whose schema Duq cannot read.

## What the owner sees differently in the list

A connector that is kept and not connected was listed `waits for a sign-in` whenever it waited for no key. With
this change a connector stays kept after its server could not be reached, and that line would be false. The list now
says what is kept: `waits for a sign-in` only while the link of a sign-in is kept, and `not connected` otherwise. So
a connector whose link went bad — the sign-in's time passed, the core stopped — is listed `not connected` too: the
link is not kept, and asking for the connection again gives a new one. Three scenarios said `waits for a sign-in`
there and are modified: `Pipeline: A sign-in nobody finished is told`,
`Duq tells its owner that a kill ended a sign-in`, and the list's requirement. `local-connectors` and `mini-app`,
which are not implemented, name the two old endings: they are written on this text when they are taken up.

## Requirements of open changes this change builds on

`sign-in-return`, `audit-faults` and `signin-kept` (merged, not archived) are archived before this change. The code
this change is written on is `master` with the three implemented.

| Capability | Requirement | Latest text in |
|---|---|---|
| `external-connectors` | `A new connector is kept once there is something to keep` | `signin-kept` (ADDED) |
| `connector-sign-in` | `The libraries of connector-sign-in` | `sign-in-return` (MODIFIED) |
| `connector-sign-in` | `The end of a sign-in is told as what happened` | `signin-kept` (MODIFIED) |
| `connector-sign-in` | `A sign-in and its wait end in a bounded time` | `sign-in-return` (ADDED) |
| `connector-sign-in` | `A sign-in the core's end cut short is ended when the core starts` | `signin-kept` (ADDED) |

Every other requirement is written from `openspec/specs/`. `client-interface`, which is not implemented, modifies
`The key is kept past the model` too: it is written again on this change's text when it is taken up.
`A connector removed while it is used is told as not connected` of `audit-faults` stays as it is: a sign-in removed
while a call renews it is still the call's failure, named in one place of the manager by the `ErrNotFound` of the
store of secrets.

## What is stored

Nothing new: no table, no column, no secret, no variable. The tables `connectors` and `connector_tools` and the
secrets `connector/<name>` and `oauth/<name>` are as `signin-kept` leaves them.

## What is deliberately absent

- One transaction over the secrets and the row of a connector. The secrets are rows of the table `secrets`, sealed
  under `DUQ_STORE_KEY` behind the port `secrets` (`A-10`, `A-24`); the row and its tools are behind the port
  `connectors`. No transaction spans two ports. The order — secrets, then the row — holds the one rule that must
  never break: no secret is kept without its connector. What a failure between the two leaves is a connector without
  secrets, which the store already knows — it waits for its key or asks for a sign-in — and which the next removal
  removes.
- A retry of a session, of a notice or of a removal; a cache of what a server answered; a timer; a flag in a row.
- A kind for every status of HTTP or every error of JSON-RPC. The manager acts on one kind, `Refused`; the two others
  say whether an answer came.
- A migration of the tools kept before this change. A kept tool whose schema cannot be read makes a search of the
  tools fail with an error that names it, until its connector is refreshed, which leaves it out.
- An outbox of notices (`signin-kept`). The outcome of a sign-in is written, then told; a core that ends on a notice
  the journal does not take has kept the outcome, and `/connectors` shows it.
- A change of the port `connectors.Return`: it already returns the authorization server's refusal as a value of its
  own, `RefusalError`, and everything else as its error, which the manager no longer sorts.

## Impact

Code: `internal/connectors` (`Servers`, `Failure`, `Kind`; `ErrUnauthorized` goes), `internal/connectors/mcp`
(`client.go`, `oauth.go`), `internal/connectors/manager` (`vault.go`, `manager.go`, `provider.go`, `signin.go`),
`internal/connectors/connectorstest` (the servers in memory, the contract suite `ServersContract`),
`internal/discovery`, `cmd/duq` (`core.go`: a notice not taken ends the run).
Configuration: none. Dependencies: none. Documents: `AGENTS.md` (the row of `internal/connectors`).

The working code of `internal/connectors` and `internal/discovery` does not end smaller: the table `Size` of the
design says where each line went and why.
