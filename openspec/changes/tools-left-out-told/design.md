## Context

`offered` (`lists.go`) returned the tools Duq offers of a server's list and dropped the rest. Its result replaced
the tools of the held listing, so the dropped tools and the reason each was dropped were lost where they were
decided. Its readers are `listing` (the held list: the provider, `List`, `chosen`, `again`) and `connected` (the text
of a connection, from the definitions just read).

## Decisions

- **D-1 One function chooses and says why.** `choose(c, definitions)` replaces `offered` and returns a `choice`: the
  offered definitions in the server's order, and the tools left, each a `left` of the name the server gives and the
  reason. The four reasons are literals of `choose` and of nothing else; the bound of the name is written from
  `toolNameLength`. The order of the checks is the order `offered` had: the length, the earlier name, the NUL
  character, the schema. A tool that is left does not take its name for the model: a later tool of that name is
  offered, as before.
- **D-2 The held list holds the choice.** `lists` holds a `reading`: the `connectors.Listing` as the server gave it,
  and the `choice` made when it was read. `lists.current` and `Manager.listing` return the choice. The choice is made
  once a reading, as `Pipeline: The tools Duq offers of a list are chosen once` requires.
- **D-3 The text of a connection.** `connected` writes, after the sentence of the offered tools, the line
  `Not offered: <tool> (<why>), … .` when the choice left a tool, and then the line
  `Every tool asks the owner before it runs.`. A tool's name is a piece of `said.Theirs`, the reason and the
  punctuation are Duq's own: the notice of a sign-in frames and bounds the names as it does the others.
- **D-4 The list.** `List` writes under a connector the lines of the offered tools, then a line
  `  <tool>: not offered, <why>` for each tool left, in the server's order.
- **D-5 Nothing else reads the left tools.** The provider serves `choice.offered`; `chosen`, which
  `connectors_set_tools` and its card read, names `choice.offered`.

## Structure

| Package | What changes | Decision |
|---|---|---|
| `internal/connectors/manager` | `lists.go`: the types `choice`, `left` and `reading`, `choose` in place of `offered`, `lists` over readings; `manager.go`: `connected`, `List`, `chosen`; `provider.go`: `served` | D-1 to D-5 |

No package, port, table, secret, variable or library is added, and no import rule changes. The ports of
`internal/connectors` do not change: the choice is the manager's, not the server's.

## Tests

Unit tests of `internal/connectors/manager`, over the stores and the servers in memory:

- `Pipeline: The tools Duq offers of a list are chosen once`: a server with a tool of each of three reasons; the
  text of the connection, the provider, the list and the count of the tools set.
- `Pipeline: Connecting keeps the server and nothing of its tools`: the reason of a long name, in the text of the
  connection.

## Alternatives

- **Shorten a long name, or drop the bound.** Not taken here: it changes what the model is given and under which
  name the owner's decision is kept, which is the owner's to decide. This change only stops the silence.
- **A state `not offered` kept in `connector_tools`.** Refused: it is not a decision of the owner, and the server's
  list is not stored.
- **Refuse the whole server.** Refused: the other tools work, and the owner is told exactly which do not.
