## ADDED Requirements

### Requirement: A server the project did not check is marked

A server SHALL be checked when the shipped list has a server at its address, and only then. The line of a server
that is not checked SHALL end, in a search, with ` (not checked by Duq)`, after ` (needs a key)` when it has it. The
card of `connectors_connect` SHALL end with the line `not checked by Duq` when the server it shows is not checked,
whatever the call named. Nothing of the mark SHALL be kept.

#### Scenario: The owner sees in a search which servers are not checked
- **GIVEN** the production installation
- **WHEN** the owner sends `/connect notion`
- **THEN** every line of a server of the registry ends with `(not checked by Duq)`, and no line of a shipped server
  does

#### Scenario: The owner sees on the card that a server is not checked
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect a server by an address that is not of the shipped list, and then a shipped
  server
- **THEN** the first card ends with the line `not checked by Duq`, and the second has no such line

#### Scenario: Pipeline: The card of a shipped server carries no mark
- **GIVEN** the shipped server `deepwiki`, titled `DeepWiki`, at `https://deepwiki.test/mcp`
- **WHEN** the model calls `connectors_connect` with `deepwiki`, and with `https://deepwiki.test/mcp`
- **THEN** each card is the one line `Connect DeepWiki — https://deepwiki.test/mcp (streamable-http)`

#### Scenario: Pipeline: The card of a kept server that is not shipped carries the mark
- **GIVEN** a kept connector `srv` at `https://srv.test/mcp`, which the shipped list does not have
- **WHEN** the model calls `connectors_connect` with `srv`
- **THEN** the card is `Connect Title of srv — https://srv.test/mcp (streamable-http)` and `not checked by Duq`

## MODIFIED Requirements

### Requirement: The model searches the catalogue

The model SHALL be given `connectors_search`. Its text SHALL hold a line `<name> — <title>: <description>` for every
shipped server that is not kept, then, for a query that is not empty, one for every active server of the MCP
Registry at `DUQ_MCP_REGISTRY_URL` with a `streamable-http` or `sse` remote, ending with ` (needs a key)` when a
header is asked of the owner. A registry that fails SHALL be the line `The registry did not answer: <cause>`.

#### Scenario: Duq finds a server in the registry
- **WHEN** the owner asks Duq what MCP servers there are for a subject of the registry
- **THEN** the model's reply in the journal holds a call of `connectors_search`, and the answer names servers of the
  registry

#### Scenario: Pipeline: The search tells the shipped servers first and the registry's after
- **GIVEN** the shipped servers `context7` and `deepwiki`, `deepwiki` connected, and a registry that returns one
  entry with only packages and one, `io.example/docs`, with a `streamable-http` remote and a required header with no value
- **WHEN** `connectors_search` is called with the query `docs`
- **THEN** its text has the line of `context7`, which ends with its description, then the line of `io.example/docs`,
  which ends with `(needs a key) (not checked by Duq)`, and no other

#### Scenario: Pipeline: A search that finds nothing says so
- **GIVEN** every shipped server connected and a registry that returns nothing for `zzz`
- **WHEN** `connectors_search` is called with the query `zzz`
- **THEN** its text is `Nothing found for "zzz".`

#### Scenario: Pipeline: A search tells a registry that did not answer
- **GIVEN** the shipped server `context7`, not connected, and a registry that answers 503
- **WHEN** `connectors_search` is called with the query `docs`
- **THEN** its text is the line of `context7`, then
  `The registry did not answer: the registry answered 503 Service Unavailable`, and the call returns no error

#### Scenario: Pipeline: A registry entry without a title is told by its name
- **GIVEN** a registry entry `io.example/docs` with a remote and no title
- **WHEN** `connectors_search` is called with the query `docs`
- **THEN** its line is `io.example/docs — io.example/docs: <description> (not checked by Duq)`
