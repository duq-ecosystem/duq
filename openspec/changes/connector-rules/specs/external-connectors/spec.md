## MODIFIED Requirements

### Requirement: Duq connects a server the owner asks for in words

The model SHALL be given tools of the core that search the catalogue — the list shipped with Duq first, then the MCP
Registry at `DUQ_MCP_REGISTRY_URL`, active servers with a remote address only — and that connect a server by a name
of the catalogue or by an `https://` address. Connecting SHALL be a tool with consequences: it runs after the
owner's `Approve`. It SHALL read the server's tools over MCP and keep the server and its tools' definitions.

#### Scenario: Duq connects a server from the catalogue on the owner's word
- **GIVEN** the production installation without `context7`
- **WHEN** the owner writes to Duq in Telegram, in their own words, to connect Context7
- **THEN** the owner receives the approval card of `connectors_connect` with the server `context7`
- **AND** after `Approve` Duq answers that Context7 is connected and names its tools

#### Scenario: Duq finds a server in the registry
- **WHEN** the owner asks Duq what MCP servers there are for a subject of the registry
- **THEN** the model's reply in the journal holds a call of `connectors_search`, and the answer names servers of the
  registry

#### Scenario: Duq connects a server by its address
- **WHEN** the owner asks Duq to connect `https://mcp.deepwiki.com/mcp` and approves the card
- **THEN** Duq answers that the server is connected, and `/connectors` names `deepwiki`

#### Scenario: Pipeline: The search tells the shipped servers first and the registry's after
- **GIVEN** the shipped servers `context7` and `deepwiki`, `deepwiki` connected, and a registry that returns one
  entry with only packages and one, `io.example/docs`, with a `streamable-http` remote and a required header with no value
- **WHEN** `connectors_search` is called with the query `docs`
- **THEN** its text has the line of `context7`, then the line of `io.example/docs` with `(needs a key)`, and no other

#### Scenario: Pipeline: A shipped server's address connects the shipped server
- **GIVEN** the shipped server `deepwiki` at `https://mcp.deepwiki.com/mcp`
- **WHEN** `connectors_connect` is called with `https://mcp.deepwiki.com/mcp`
- **THEN** the store holds the connector `deepwiki` with the title `DeepWiki`

#### Scenario: Pipeline: A search that finds nothing says so
- **GIVEN** every shipped server connected and a registry that returns nothing for `zzz`
- **WHEN** `connectors_search` is called with the query `zzz`
- **THEN** its text is `Nothing found for "zzz".`

#### Scenario: Pipeline: Connecting keeps the server and its tools
- **GIVEN** a server with the tools `a.b`, `a_b` and one whose model name is longer than 64 characters
- **WHEN** it is connected
- **THEN** the store holds the connector, connected, with the tool `a.b` in the state `asks`
- **AND** the text says it is connected, names `a.b`, names the other two after `Left out:`, and ends with
  `Every tool asks the owner before it runs.`

#### Scenario: Pipeline: A connected server is not connected again
- **GIVEN** a connector `context7`, connected
- **WHEN** `connectors_connect` is called with `context7`
- **THEN** its text is `Context7 is already connected.`, and the server is asked nothing

#### Scenario: Pipeline: A kept server that is not connected is gone on with
- **GIVEN** a connector `srv` kept and not connected, waiting for no key, whose server now lists its tools
- **WHEN** `connectors_connect` is called with `srv`
- **THEN** the text says it is connected and names its tools

#### Scenario: Pipeline: A server that asks for a sign-in is refused
- **GIVEN** a server of the transport `sse` that answers 401 and declares no key
- **WHEN** it is connected
- **THEN** the text is `<title> asks for a sign-in over a transport Duq cannot sign in over.`, and no connector is
  kept

#### Scenario: Pipeline: A server that fails is told with its cause
- **GIVEN** a server whose tools cannot be read, with the error `boom`
- **WHEN** it is connected
- **THEN** the text is `<title> did not connect: calling "tools/list": boom`, and no connector is kept

#### Scenario: Pipeline: A call with wrong arguments does nothing and names them
- **WHEN** `connectors_connect` is called with `{"name":"context7"}`, and with `{"server":""}`
- **THEN** each text begins with `connectors_connect: `, the first names the unknown `name`, the second says that
  `server` is missing, and neither the registry nor a server is asked

#### Scenario: Pipeline: The managing tools carry their marks
- **WHEN** the tools are listed with no connector
- **THEN** the list is `connectors_search`, `connectors_list`, `connectors_connect`, `connectors_set_tools`,
  `connectors_refresh`, `connectors_remove`, with consequences on `connectors_connect`, `connectors_set_tools` and
  `connectors_remove` only
