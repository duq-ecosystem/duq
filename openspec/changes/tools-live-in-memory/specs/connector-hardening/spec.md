## ADDED Requirements

### Requirement: A server's answer is bounded by time and bytes

Duq SHALL read a server's list of tools whole, within `DUQ_CONNECTORS_TIMEOUT` and `DUQ_CONNECTORS_BODY_LIMIT` bytes
of one response, and fail the listing whole past either: it SHALL NOT bound the number of the tools or the bytes of
a description or a schema, and SHALL NOT cut a list. It SHALL cut a call's result at the last whole character
within `DUQ_CONNECTORS_RESULT_LIMIT` bytes and say so, and fail a call whose response is past the bound.

#### Scenario: Pipeline: A server of many tools with long descriptions is offered whole
- **GIVEN** a server that lists 300 tools, the last with a description and a schema of 20000 bytes each
- **WHEN** it is connected, and the provider lists its tools
- **THEN** the text of the connection counts 300 tools, and the provider lists all 300, the last with its whole
  description and schema

#### Scenario: Pipeline: A listing past the bound of a response fails whole
- **GIVEN** the limit 1000 and a server whose list is one response longer than that
- **WHEN** it is connected
- **THEN** the text is `<title> did not connect: the answer is longer than the 1000 bytes Duq reads`, and no
  connector and no tool of it is kept or offered

#### Scenario: Pipeline: A long result is cut
- **GIVEN** the limit 10 and a tool whose result is 25 bytes of ASCII
- **WHEN** it is called
- **THEN** the result is its first 10 bytes and `… (cut: the result was 25 bytes)`

#### Scenario: Pipeline: A long result of structured content is cut
- **GIVEN** the limit 10 and a tool whose result holds no content and the structured content `{"a": "0123456789"}`
- **WHEN** it is called
- **THEN** the result is `{"a":"0123… (cut: the result was 18 bytes)`

#### Scenario: Pipeline: A response past the bound fails the call
- **GIVEN** the limit 1000 and a server whose response is longer
- **WHEN** a tool is called
- **THEN** the result is the error
  `<title> did not answer: the answer is longer than the 1000 bytes Duq reads`

## MODIFIED Requirements

### Requirement: A card shows what will happen, in Duq's words

The card of `connectors_connect` SHALL show the resolved title, address and transport and the headers asked for,
and its approval SHALL connect exactly that. The card of `connectors_set_tools` SHALL name the tools. The card of a
server's tool SHALL show the connector, its host and the tool, and of the server's description only the first
line, past 200 characters cut between words and followed by `…`. A registry server SHALL NOT be kept under the
name of a shipped server.

#### Scenario: The owner sees where a connection goes
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect a server of the catalogue
- **THEN** the card shows the server's title and its address before the owner approves

#### Scenario: Pipeline: The card of a connection is the resolved server
- **GIVEN** a registry entry `io.example/notes` titled `Notes` at `https://notes.example/mcp`, which asks for the
  header `Authorization`
- **WHEN** the model calls `connectors_connect` with `io.example/notes`
- **THEN** the card is `Connect Notes — https://notes.example/mcp (streamable-http)` and `Asks for: Authorization`
- **AND** when the registry answers another address after the card, the approved call connects
  `https://notes.example/mcp`

#### Scenario: Pipeline: A registry server does not take a shipped name
- **GIVEN** the shipped server `github` and a registry entry `io.github.someone/github`
- **WHEN** the entry is connected
- **THEN** it is kept as `github-io-github-someone`

#### Scenario: Pipeline: All tools are named on the card
- **GIVEN** a connector `srv` whose server lists the tools `a` and `b`
- **WHEN** the model calls `connectors_set_tools` for `srv` and `free` with no tools, the server then lists `c` too
  and says that its list changed, and the owner approves
- **THEN** the approved call sets `a` and `b`, and `c` is `asks`

#### Scenario: Pipeline: A server's description does not fill the card
- **GIVEN** a tool `x` of `srv` at `notes.example` whose description is three lines, the first a word of 300
  characters
- **WHEN** the model calls it
- **THEN** the card is `Notes (notes.example): x` and the first 200 characters of the first line followed by `…`,
  then the arguments

#### Scenario: Pipeline: A server's description is cut between words
- **GIVEN** a tool whose description's first line is `identify ` forty times
- **WHEN** the model calls it
- **THEN** the card shows `identify` twenty-two times, separated by spaces, followed by `…`

### Requirement: connector-hardening is built of these packages

The capability SHALL have no package of its own; each of its rules is written once: the form of an address, the
choice of the tools offered and the cards in `internal/connectors/manager`; the time of a call and the bounds of a
result and of a response in `internal/connectors/mcp`; the time of a request to the registry in
`internal/connectors/registry`; the refusal of an address that is not public in the dialer `cmd/duq` gives both
clients. It SHALL declare no port.

#### Scenario: Pipeline: A call is bounded by the timeout
- **GIVEN** a client of the servers with the timeout of 30 seconds, and a server that does not answer
- **WHEN** a tool is called, and 30 seconds pass on the test's clock
- **THEN** the call returns the error of its deadline

### Requirement: The configuration of connector-hardening

The core SHALL read, each an integer refused when it is not above zero: `DUQ_CONNECTORS_TIMEOUT`, the seconds of
one call or one listing of a server, of one request to the registry and of a sign-in before its link;
`DUQ_CONNECTORS_TEXT_LIMIT`, the bytes of the text of the end of a sign-in; `DUQ_CONNECTORS_RESULT_LIMIT`, the
bytes of a result; `DUQ_CONNECTORS_BODY_LIMIT`, the bytes of a response. None has a default in code. The core
SHALL NOT read `DUQ_CONNECTORS_TOOLS_LIMIT`.

#### Scenario: Pipeline: A bound that is absent or not above zero stops the core
- **WHEN** the core is started without each of the four variables in turn, and with each equal to `0`
- **THEN** each start fails, and its error names the variable

## REMOVED Requirements

### Requirement: What a server sends is bounded

**Reason**: Its bounds of the number of the tools and of the bytes of a description and a schema bounded a copy
that is no longer kept, and cut a list instead of failing it.
**Migration**: `A server's answer is bounded by time and bytes`.

### Requirement: A server's answer never stops the core

**Reason**: Nothing of a definition is stored, so no definition can be one the store cannot keep, and no tool is
named as left out.
**Migration**: `A tool Duq cannot offer is dropped and not named` of `external-connectors`.

### Requirement: A tool's state follows the tool

**Reason**: It spoke of a refresh, of which there is none, and of an unchanged tool, which nothing tells from a
changed one.
**Migration**: `A decision is of the tool's name alone` of `external-connectors`.
