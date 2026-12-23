## ADDED Requirements

### Requirement: A tool Duq cannot offer is named with why

Duq SHALL NOT offer a tool whose name for the model, `<connector>_<tool>` with every character outside
`a-zA-Z0-9_-` turned into `_`, is longer than 64 characters or equals an earlier one's, whose name holds a NUL
character, or whose input schema Duq cannot resolve. One function SHALL choose, wherever the list is read. The
text of a connection and `connectors_list` SHALL name every such tool with why. The other tools SHALL be offered.

#### Scenario: The owner is told which tools of a server Duq does not offer
- **GIVEN** the production installation and a server one of whose tools has a name for the model longer than 64
  characters
- **WHEN** the owner connects it, and sends `/connectors`
- **THEN** the answer of the connection has the line `Not offered: ` with the tool's name and
  `(its name for the model is longer than 64 characters)`, and the list has under the connector the line
  `  <tool>: not offered, its name for the model is longer than 64 characters`

#### Scenario: Pipeline: The tools Duq offers of a list are chosen once
- **GIVEN** a server that lists `a.b`, `a_b`, a tool `nul` followed by a NUL character and a tool `broken` whose
  input schema is `{"type":"object","properties":[]}`
- **WHEN** it is connected, the provider lists its tools, and `connectors_list` and `connectors_set_tools` with no
  tools are called
- **THEN** the provider and the count of the tools set hold `a.b` alone
- **AND** the text of the connection is `<title> is connected as <name> with 1 tool: a.b.`, then the line
  `Not offered: a_b (its name for the model is the one of an earlier tool), <nul> (its name holds a NUL character),
  broken (its input schema is not one Duq reads).`, then `Every tool asks the owner before it runs.`
- **AND** the list has under the connector `  a.b: asks`, then
  `  a_b: not offered, its name for the model is the one of an earlier tool`,
  `  <nul>: not offered, its name holds a NUL character` and
  `  broken: not offered, its input schema is not one Duq reads`

## MODIFIED Requirements

### Requirement: Duq connects a server by its name or its address

`connectors_connect` SHALL run after the owner's `Approve`. It SHALL take, in this order, a kept connector's name,
a name or an address of the shipped list, another `https://` address, or a name of the registry; read the server's
tools over MCP; and keep the server, connected, and nothing of its tools. Connecting a connected server SHALL read
its list as every reader does and answer `<title> is already connected.`, or `<title> did not answer: <cause>`.

#### Scenario: Duq connects a server from the catalogue on the owner's word
- **GIVEN** the production installation without `context7`
- **WHEN** the owner writes to Duq in Telegram, in their own words, to connect Context7
- **THEN** the owner receives the approval card of `connectors_connect` with the server `context7`
- **AND** after `Approve` Duq answers that Context7 is connected and names its tools

#### Scenario: Duq connects a server by its address
- **WHEN** the owner asks Duq to connect `https://mcp.deepwiki.com/mcp` and approves the card
- **THEN** Duq answers that the server is connected, and `/connectors` names `deepwiki`

#### Scenario: Pipeline: A shipped server's address connects the shipped server
- **GIVEN** the shipped server `deepwiki` at `https://mcp.deepwiki.com/mcp`
- **WHEN** `connectors_connect` is called with `https://mcp.deepwiki.com/mcp`
- **THEN** the store holds the connector `deepwiki` with the title `DeepWiki`, and the registry is asked nothing

#### Scenario: Pipeline: Connecting keeps the server and nothing of its tools
- **GIVEN** a server with the tools `a.b`, `a_b` and one, `<long>`, whose model name is longer than 64 characters
- **WHEN** it is connected
- **THEN** the store holds the connector, connected, with no decision
- **AND** the text is `<title> is connected as <name> with 1 tool: a.b.`, the line `Not offered: a_b (its name for
  the model is the one of an earlier tool), <long> (its name for the model is longer than 64 characters).` and the
  line `Every tool asks the owner before it runs.`, and the provider lists of it `<name>_a_b` alone, with
  consequences

#### Scenario: Pipeline: A connected server is not connected again
- **GIVEN** a connector `context7`, connected, whose list is held
- **WHEN** `connectors_connect` is called with `context7`
- **THEN** its text is `Context7 is already connected.`, and the server is asked nothing

#### Scenario: Pipeline: Connecting a connected server that fails says so
- **GIVEN** a connector `a` titled `A`, connected, whose list is not held and whose server fails with `boom`
- **WHEN** `a` is connected
- **THEN** the text begins with `A did not answer: `

## REMOVED Requirements

### Requirement: A tool Duq cannot offer is dropped and not named

**Reason**: A tool that vanished without a word left the owner with a server that has fewer tools than it lists and
no way to learn why. Duq tells what it does not do.
**Migration**: `A tool Duq cannot offer is named with why`.
