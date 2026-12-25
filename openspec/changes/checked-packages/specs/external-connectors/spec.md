# external-connectors Specification Delta

## MODIFIED Requirements

### Requirement: A server the project did not check is marked

A server SHALL be checked when the shipped list has a server at its address, or, for a server published as a
package, that package in the same version, and only then. The line of a server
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

#### Scenario: Pipeline: A checked package carries no mark, and another version of it does
- **GIVEN** the shipped list with the package `@example/notes` `1.2.0` of npm, and a registry with that package and with
  the package `@example/other`
- **WHEN** the model searches, and calls `connectors_connect` with the shipped package, and with the registry's one
  after it became `1.3.0`
- **THEN** the lines of `@example/notes` `1.2.0` and its card have no mark, and the line of `@example/other` and the
  card of `1.3.0` end with `not checked by Duq`

#### Scenario: The owner is offered a checked package
- **GIVEN** the production installation, and a package approved in the hub's catalog
- **WHEN** the owner sends `/connect`
- **THEN** the package has a line with its version and without `not checked by Duq`
