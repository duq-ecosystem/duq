## Context

A search (`Manager.Search`) tells the shipped servers that are not kept, then the lines of the registry
(`catalogue.search`). The card of a connection (`Manager.connectCard`) is built from the connector the call resolved
to (`Manager.connector`): a kept connector, a shipped server, an address, or an entry of the registry. The shipped
list is `catalogue.featured`, given to the manager in `Dependencies` by `cmd/duq`.

## Decisions

- **D-1 The mark is one constant.** `unchecked`, `not checked by Duq`, in `text.go`: the search and the card read it.
- **D-2 A server is checked by its address.** `catalogue.checked(address)` reports whether the shipped list has a
  server at the address. It is the one rule, read by the search and by the card. The name is not compared: a name
  is what Duq gave the connector, the address is what the project checked.
- **D-3 The line of a search ends with its marks.** `serverLine` takes the marks of the line and writes each in
  brackets after the description, in the order given: `needs a key`, then the mark of D-1. A line of the shipped
  list is given none. A line of the registry is given the mark of D-1 unless D-2 holds for the address of the
  remote Duq connects.
- **D-4 The card of a connection ends with the mark.** `connectCard` adds the line of D-1 after the line
  `Asks for: …`, or after the first line when nothing is asked, unless D-2 holds for the address of the resolved
  connector.

## Structure

| Package | What changes | Decision |
|---|---|---|
| `internal/connectors/manager` | `text.go`: `unchecked`, `serverLine` with marks; `catalogue.go`: `checked`, the marks of a registry line; `provider.go`: the last line of `connectCard` | D-1 to D-4 |

No package, port, table, secret, variable or library is added, and no import rule changes.

## Tests

Unit tests of `internal/connectors/manager`, over the stores, the servers and the registry in memory:

- `Pipeline: The search tells the shipped servers first and the registry's after` and
  `Pipeline: A registry entry without a title is told by its name` read the mark on the registry's lines and none on
  the shipped ones.
- `Pipeline: The card of a connection is the resolved server` reads the mark after `Asks for:`; the test of an
  address reads it after the first line.
- `Pipeline: The card of a shipped server carries no mark`, by its name and by its address.
- `Pipeline: The card of a kept server that is not shipped carries the mark`.

## Alternatives

- **A column `checked` of `connectors`.** Refused: the fact is the shipped list's, and a copy of it in the row would
  be a second place of one fact, wrong after the next version ships the server.
- **Checked by the connector's name.** Refused: the name says nothing of where the connection goes.
