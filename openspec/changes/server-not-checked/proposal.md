## Why

The owner decided on 20.12 that the list of servers shipped with Duq holds only the servers the project checked
itself, and that any other server, of the registry or by an address, is found and connected by Duq with the mark
`not checked by Duq`: in a search, on the card of its connection, and in the client. The decision was never built:
a server of the registry and an address the owner typed are told and shown exactly as a shipped server is, so the
owner approves a connection without knowing that nobody of the project looked at the server.

## What Changes

- The line of a server in a search ends with ` (not checked by Duq)`, after ` (needs a key)` when it has it, unless
  the shipped list has a server at its address.
- The card of `connectors_connect` ends with the line `not checked by Duq`, unless the shipped list has a server at
  the address the card shows. This holds for whatever the call named: a name of the registry, an address, or the
  name of a kept connector.
- A server is checked by its address alone: the shipped list is the list of the addresses the project checked.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `external-connectors`: the rule of the mark, a requirement of its own; the scenarios of the search read it.
- `connector-hardening`: the scenario of the card of a connection reads the mark; the requirement's text is as it
  was.

## Requirements of open changes this change builds on

- `A card shows what will happen, in Duq's words`, as `tools-live-in-memory` wrote it. This change is archived after
  it.
- `The model searches the catalogue` is taken from `openspec/specs`; no merged change modifies it. `local-connectors`,
  which is not approved, modifies both requirements for package servers and gives them the same mark; it is rebased
  on this change when it is taken up.

## Impact

Code: `internal/connectors/manager` (`text.go`: the mark and the marks of a line; `catalogue.go`: `checked` and the
lines of the registry; `provider.go`: `connectCard`).

Stored: nothing. No table, no column, no secret and no variable is added; the mark is derived each time from the
shipped list and the server's address. Dependencies: none.

Deliberately absent:

- No mark in a client: Duq has no client yet (`client-interface` is not approved). The mark of the client is that
  change's.
- No mark in `/connectors`, in the text of a connection, on the card of a server's tool or on the cards of
  `connectors_set_tools` and `connectors_remove`: the decision names the search and the card of the connection.
- No record that a kept connector was or was not checked: it is read from the shipped list of the running version,
  so a server the project checks in a later version loses the mark without anything being rewritten.
- No refusal and no second confirmation of a server that is not checked: the mark tells, the owner decides.
- No mark on the line `The registry did not answer: <cause>`, which is no server.
