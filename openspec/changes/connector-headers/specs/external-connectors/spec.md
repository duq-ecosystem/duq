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
- **GIVEN** a connector `context7`
- **WHEN** `connectors_connect` is called with `context7`
- **THEN** its text is `Context7 is already connected.`, and the server is asked nothing

#### Scenario: Pipeline: A server that asks for a sign-in is refused
- **GIVEN** a server that answers 401 and declares no key
- **WHEN** it is connected
- **THEN** the text is `<title> asks for a sign-in Duq cannot do yet.`, and no connector is kept

#### Scenario: Pipeline: A server that fails is told with its cause
- **GIVEN** a server whose tools cannot be read, with the error `boom`
- **WHEN** it is connected
- **THEN** the text is `<title> did not connect: calling "tools/list": boom`, and no connector is kept

#### Scenario: Pipeline: A call with wrong arguments does nothing and names them
- **WHEN** `connectors_connect` is called with `{"name":"context7"}`, and with `{"server":""}`
- **THEN** each text begins with `connectors_connect takes server;`, the first names the unknown `name`, and neither
  the registry nor a server is asked

#### Scenario: Pipeline: The managing tools carry their marks
- **WHEN** the tools are listed with no connector
- **THEN** the list is `connectors_search`, `connectors_list`, `connectors_connect`, `connectors_set_tools`,
  `connectors_refresh`, `connectors_remove`, with consequences on `connectors_connect`, `connectors_set_tools` and
  `connectors_remove` only

### Requirement: A server's key goes past the model into the store of secrets

For a server that declares a required header whose value is empty or holds a placeholder, marked secret or not,
connecting SHALL stop with `<title> needs a key: <the header's description>. The owner sends: /key <name> <key>`.
`/key` SHALL be a command of the core: it keeps the header's value under `connector/<name>` — the key, or the
declared value with its placeholder replaced by the key — and finishes the connection. The key SHALL NOT reach the
journal, the model or the table `connectors`.

#### Scenario: A server with a key is connected
- **WHEN** the owner asks Duq to connect a server of the registry that declares a required header with a placeholder, approves
  the card, and sends the `/key <name> <key>` Duq asked for
- **THEN** the core answers that the server is connected and names its tools
- **AND** the journal holds no event with the key

#### Scenario: Pipeline: The key fills the declared value
- **GIVEN** a waiting connector `srv` whose required header `Authorization` declares the value
  `Bearer {token}`
- **WHEN** the owner sends `/key srv abc`
- **THEN** the secret `connector/srv` holds `Authorization` equal to `Bearer abc`, the tools are read with it, and
  the owner is sent the text of the connection
- **AND** the journal holds no input of the message

#### Scenario: Pipeline: A key nobody asked for is refused
- **WHEN** the owner sends `/key nothing abc`
- **THEN** the owner is sent `Nothing asks for a key.`, and no secret is kept

#### Scenario: Pipeline: A required header not marked secret is asked for too
- **GIVEN** a server whose required header `Authorization`, not marked secret, declares the value `Bearer {api_key}`
- **WHEN** it is connected
- **THEN** the text ends with `The owner sends: /key <name> <key>`, and the server is asked nothing

### Requirement: The model is given a server's tools as they were kept

Every engine SHALL be given, through the approval gate, every tool of the connected servers that is not `off`, in a
constant order, named `<connector>_<tool>`, with the description and the schema kept at the connection. A tool in
the state `asks` SHALL run only after the owner's confirmation; a `free` one SHALL run at once. A call SHALL reach
the server under the tool's own name. The connection and every call SHALL carry the values the owner gave and every
required header declared with a constant value.

#### Scenario: A free tool answers a question
- **GIVEN** `context7` connected on production and its tools `free`
- **WHEN** the owner asks Duq for the documentation of a library
- **THEN** the model's reply in the journal holds a call of a tool named `context7_…` and its result, and the owner
  is shown no card

#### Scenario: A tool that asks waits for the owner
- **GIVEN** a tool of `context7` in the state `asks`
- **WHEN** the model calls it
- **THEN** the owner receives the approval card of that call, and the tool runs only after `Approve`

#### Scenario: Pipeline: The list holds what is kept, without the tools that are off
- **GIVEN** the connectors `b` with the tools `x` (`free`) and `y` (`off`), and `a` with the tool `z.1` (`asks`)
- **WHEN** the tools are listed
- **THEN** after the six managing tools the list is `a_z_1` with consequences and `b_x` without, in that order,
  with their kept descriptions

#### Scenario: Pipeline: A call goes to the server under the tool's own name
- **GIVEN** the connector `a` with the tool `z.1` and the kept value `k` of its header `X-Key`
- **WHEN** `a_z_1` is called with the arguments `{"q":1}`
- **THEN** the server of `a` is called with the tool `z.1`, those arguments and the header `X-Key: k`

#### Scenario: Pipeline: A constant required header is sent as declared
- **GIVEN** a server whose required header `X-Version` declares the value `2` and that declares no other header
- **WHEN** it is connected, and one of its tools is called
- **THEN** the owner is asked for no key, and the server receives `X-Version: 2` when its tools are read and when
  the tool is called
