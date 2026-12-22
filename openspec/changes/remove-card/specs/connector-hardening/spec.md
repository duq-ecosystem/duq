## ADDED Requirements

### Requirement: The card of connectors_remove says what is removed

The card of `connectors_remove` SHALL be the one line `Remove <title> — <address>` of the kept connector the call
names, and SHALL hold nothing of the description of `connectors_remove`, which is written for the model. The card
for a name that is not kept SHALL refuse the call with `No MCP server is connected as <name>.`.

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
