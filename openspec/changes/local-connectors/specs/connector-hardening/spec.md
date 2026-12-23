## MODIFIED Requirements

### Requirement: A card shows what will happen, in Duq's words

The card of `connectors_connect` SHALL show the resolved title, the address and transport or the package, and the
headers or variables asked for; its approval SHALL connect exactly that. The card of `connectors_set_tools` SHALL
name the tools. The card of a server's tool SHALL show the connector, its host or package, the tool, and the first
line of its description, past 200 characters cut between words and followed by `…`. A registry server SHALL NOT take
a shipped server's name.

#### Scenario: The owner sees where a connection goes
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect a server of the catalogue
- **THEN** the card shows the server's title and its address before the owner approves

#### Scenario: Pipeline: The card of a connection is the resolved server
- **GIVEN** a registry entry `io.example/notes` titled `Notes` at `https://notes.example/mcp`, which asks for the
  header `Authorization`
- **WHEN** the model calls `connectors_connect` with `io.example/notes`
- **THEN** the card is `Connect Notes — https://notes.example/mcp (streamable-http)`, `Asks for: Authorization` and
  `not checked by Duq`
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

### Requirement: The card of connectors_remove says what is removed

The card of `connectors_remove` SHALL be the one line `Remove <title> — <address>` of the kept connector the call
names, the address of a package server being `runs beside Duq: <type> <identifier> <version>`, and SHALL hold nothing
of the description of `connectors_remove`, which is written for the model. The card for a name that is not kept SHALL
refuse the call with `No MCP server is connected as <name>.`.

#### Scenario: The owner sees what is removed, and no text written for the model
- **GIVEN** `deepwiki` connected on production
- **WHEN** the owner tells Duq to remove the DeepWiki server
- **THEN** the card in Telegram shows `connectors_remove`, the line `Remove DeepWiki — https://mcp.deepwiki.com/mcp`
  and the arguments, and holds neither `Remove a connected server with its tools and its key` nor
  `A key is never taken from the conversation`

#### Scenario: Pipeline: The card of a removal names the server and its address
- **GIVEN** a connector `srv` titled `Title of srv` at `https://srv.test/mcp`
- **WHEN** the model calls `connectors_remove` for `srv`, and for `absent`
- **THEN** the first card is `Remove Title of srv — https://srv.test/mcp` with the arguments as sent, and the second
  call is refused with `No MCP server is connected as absent.`
