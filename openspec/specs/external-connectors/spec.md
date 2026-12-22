# external-connectors Specification

## Purpose

The owner tells Duq in words to connect an MCP server, and Duq finds it in a catalogue, connects it after the owner's
confirmation and uses its tools. This spec states how a server is found and connected, where its key goes, how its
tools are given to the model and run, and what is kept.

## Requirements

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

### Requirement: The owner tells Duq how each tool runs

Every tool of a connected server SHALL start as `asks`: its call waits for the owner's confirmation. The model SHALL
be given a tool with consequences that sets tools of a server to `asks`, `free` (runs at once) or `off` (not given
to the model). The states SHALL survive a restart.

#### Scenario: Duq frees a server's tools on the owner's word
- **GIVEN** `context7` connected on production
- **WHEN** the owner tells Duq that the tools of Context7 may run without asking, and approves the card of
  `connectors_set_tools`
- **THEN** `/connectors` shows the tools of `context7` as `free`

#### Scenario: Pipeline: Tools are set by name, and all at once
- **GIVEN** a connector `a` with the tools `x`, `y` and `z` in the state `asks`
- **WHEN** `connectors_set_tools` is called for `a` with the tools `x` and the state `off`, then with no tools and
  the state `free`
- **THEN** `x` is `off` after the first call, and all three are `free` after the second

#### Scenario: Pipeline: An unknown connector, tool or state is named
- **WHEN** `connectors_set_tools` is called for a connector, a tool, and a state that do not exist, in turn
- **THEN** each text names what is unknown, and no state is changed

### Requirement: The model is given a server's tools as they were kept

Every engine SHALL reach through `tool_call`, behind the approval gate, every tool of the connected servers that
is not `off`, named `<connector>_<tool>`, with the description and the schema kept at the connection. A tool in the
state `asks` SHALL run only after the owner's confirmation; a `free` one SHALL run at once. A call SHALL reach the
server under the tool's own name, with the values the owner gave and every required header declared with a constant
value, as the connection does.

#### Scenario: A free tool answers a question
- **GIVEN** `context7` connected on production and its tools `free`
- **WHEN** the owner asks Duq for the documentation of a library
- **THEN** the model's reply in the journal holds a call of `tool_call` that names a tool `context7_…` and its
  result, and the owner is shown no card

#### Scenario: A tool that asks waits for the owner
- **GIVEN** a tool of `context7` in the state `asks`
- **WHEN** the model calls it
- **THEN** the owner receives the approval card of that call, and the tool runs only after `Approve`

#### Scenario: Pipeline: The list holds what is kept, without the tools that are off
- **GIVEN** the connectors `b` with the tools `x` (`free`) and `y` (`off`), and `a` with the tool `z.1` (`asks`)
- **WHEN** the provider of the connectors lists its tools
- **THEN** after the six managing tools the list is `a_z_1` with consequences and `b_x` without, in that order,
  with their kept descriptions, each deferred, of the groups `a` and `b`

#### Scenario: Pipeline: A call goes to the server under the tool's own name
- **GIVEN** the connector `a` with the tool `z.1` and the kept value `k` of its header `X-Key`
- **WHEN** `a_z_1` is called with the arguments `{"q":1}`
- **THEN** the server of `a` is called with the tool `z.1`, those arguments and the header `X-Key: k`

#### Scenario: Pipeline: A constant required header is sent as declared
- **GIVEN** a server whose required header `X-Version` declares the value `2` and that declares no other header
- **WHEN** it is connected, and one of its tools is called
- **THEN** the owner is asked for no key, and the server receives `X-Version: 2` when its tools are read and when
  the tool is called

### Requirement: Duq lists, refreshes and removes what is connected

The model SHALL be given tools that list the connected servers with their tools and states, read a server's tools
again, and remove a server. A refresh SHALL keep the state of an unchanged tool, set a new or changed one to `asks`
and name what is new, changed and gone. Removing SHALL be a tool with consequences and SHALL delete the server, its
tools and its secret.

#### Scenario: Duq removes a server on the owner's word
- **GIVEN** `context7` connected on production
- **WHEN** the owner tells Duq to disconnect Context7 and approves the card of `connectors_remove`
- **THEN** Duq answers that it is removed, and `/connectors` answers `No MCP server is connected.`

#### Scenario: Pipeline: A refresh keeps what did not change and asks for what did
- **GIVEN** a connector with the tools `a`, `b` and `c`, all `free`, whose server now has `a` unchanged, `b` with
  another description, and a new `d`
- **WHEN** `connectors_refresh` is called for it
- **THEN** `a` is `free`, `b` and `d` are `asks`, `c` is gone, and the text is `<title>: new d; changed b; gone c.`

#### Scenario: Pipeline: Removing deletes the server, its tools and its secret
- **GIVEN** a connector `a` with a tool and the secret `connector/a`
- **WHEN** `connectors_remove` is called for `a`
- **THEN** the store holds no connector `a`, the secret is gone, and the text is `<title> is removed.`

### Requirement: The same actions are commands of the core for debugging

`/connect`, `/connectors` and `/key` of the owner SHALL be answered by the core itself with the text of the action,
at once and without a card, and SHALL NOT be appended to the journal: `/connect` searches or connects,
`/connectors` lists, refreshes, removes or sets states. A form the command does not know SHALL be answered with its
usage. A stranger's command SHALL get the stranger's reply.

#### Scenario: The commands show and change the connections
- **GIVEN** the production installation with `context7` connected
- **WHEN** the owner sends `/connectors`, then `/connectors context7 off`, then `/connectors`
- **THEN** the first answer lists the tools of `context7` with their states, and the last lists them all as `off`

#### Scenario: Pipeline: The commands map to the actions
- **WHEN** the owner sends `/connect`, `/connect some words`, `/connect https://example.org/mcp`,
  `/connectors refresh a`, `/connectors remove a` and `/connectors a x free`
- **THEN** the search with an empty query, the search of `some words`, the connection of the address, the refresh,
  the removal and the setting of `x` to `free` are called, and the owner is sent the text of each

#### Scenario: Pipeline: The connector commands leave the journal as it was
- **WHEN** the owner sends `/connect`, `/connectors` and `/key a b`
- **THEN** the journal holds no `input.received` of them

#### Scenario: Pipeline: An unknown form gets the usage
- **WHEN** the owner sends `/connectors a b c d`
- **THEN** the owner is sent the usage of `/connectors`, one line per form

#### Scenario: Pipeline: A stranger connects nothing
- **WHEN** a stranger sends `/connect https://example.org/mcp`
- **THEN** the stranger is sent the stranger's reply, and no action is called

### Requirement: Connections are kept in Postgres

The connected servers and the definitions and states of their tools SHALL be kept in the tables `connectors` and
`connector_tools`, and SHALL be the same after a restart of the core.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **WHEN** the contract suite of the connectors' store runs against the adapter of Postgres
- **THEN** every case passes

#### Scenario: A connection survives a restart
- **GIVEN** `context7` connected on production with its tools `free`
- **WHEN** the stack is started again
- **THEN** `/connectors` lists `context7` with its tools `free`

### Requirement: A second address of a host is another server

A server the owner gives by an https address SHALL be named so that its name is not the name of a kept connector at
another address or of a shipped server. A connection whose name a kept connector holds at another address SHALL be
refused with a text that names the kept connector.

#### Scenario: Pipeline: An address of a connected host gets its own name

- **WHEN** a connector is kept at an https address, and the owner connects another address of the same host
- **THEN** the second server is resolved under another name, and the kept connector is not answered as connected

#### Scenario: Pipeline: An approved connection does not become another connector

- **WHEN** a connection is approved for a connector whose name is now kept at another address
- **THEN** Duq answers that the name is connected at another address, and connects nothing

#### Scenario: The owner connects a second address of a connected host

- **WHEN** the owner asks Duq to connect another https address of a host one connector is connected at, and approves
- **THEN** Duq does not answer that the server is already connected

### Requirement: A failure is told as what it is

The manager SHALL return a failure of the core as an error and tell only a failure of the server as text. A call or a
listing that the server answered SHALL be its result whatever the close of its session returns. A removed connector
SHALL leave no secret behind. A sign-in ended by the removal of its connector SHALL tell the owner nothing. A cut
result SHALL be valid UTF-8.

#### Scenario: Pipeline: A refresh fails as the core when the core fails

- **WHEN** the store of secrets fails at a refresh
- **THEN** the refresh returns the error, and no text that the server did not answer

#### Scenario: Pipeline: A name is not free when the store fails

- **WHEN** the store of connectors fails while a name is checked
- **THEN** the connection returns the error

#### Scenario: Pipeline: A removal that fails keeps no secret without its connector

- **WHEN** the store of secrets fails at a removal
- **THEN** the connector is still kept

#### Scenario: Pipeline: A removed connector ends its sign-in silently

- **WHEN** a connector with a sign-in under way is removed
- **THEN** the owner is told only that it is removed, and the connector is dropped once

#### Scenario: Pipeline: A result is cut between characters

- **WHEN** the bound of a result falls inside a character of several bytes
- **THEN** the kept text ends before that character
