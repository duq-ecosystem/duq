## ADDED Requirements

### Requirement: The catalogue offers servers with one button

To `/connect` of the owner without a word the core SHALL answer `Connect an MCP server:` with one button for every
server of the list shipped with Duq that is not connected, and the lines `Search: /connect <words>` and
`By address: /connect https://…`. To `/connect <words>` it SHALL answer with the servers the MCP Registry at
`DUQ_MCP_REGISTRY_URL` finds that are active and have a remote address, one button each.

#### Scenario: The catalogue shows the shipped servers
- **GIVEN** the production installation with no server connected
- **WHEN** the owner sends `/connect` in Telegram
- **THEN** the owner receives `Connect an MCP server:` with a button for every server of the shipped list

#### Scenario: A search shows servers of the registry
- **WHEN** the owner sends `/connect context7`
- **THEN** the owner receives `Found for "context7":` with a line and a button for `Context7`

#### Scenario: Pipeline: A search that finds nothing says so
- **GIVEN** a registry that returns no server for `zzz`
- **WHEN** the owner sends `/connect zzz`
- **THEN** the owner is sent `Nothing found for "zzz".`

#### Scenario: Pipeline: An entry without a remote address is not offered
- **GIVEN** a registry that returns one entry with only packages and one with a `streamable-http` remote
- **WHEN** the owner sends `/connect docs`
- **THEN** only the entry with the remote has a line and a button

#### Scenario: Pipeline: A long registry name gets a command instead of a button
- **GIVEN** a registry entry whose name makes a choice identifier longer than 48 bytes
- **WHEN** it is found
- **THEN** it has no button, and its line ends with `/connect <its name>`

### Requirement: A press or an address connects a server

On a press on a server's button, on `/connect <registry name>` and on `/connect https://<address>` the core SHALL
read the server's tools over MCP, keep the server and the definitions of its tools, and send the tools' message. A
server that is connected SHALL NOT be connected again. A server that does not connect SHALL leave nothing kept, and
the owner SHALL be told the cause.

#### Scenario: A press connects a server without a sign-in
- **GIVEN** the production installation without `context7`
- **WHEN** the owner presses `Context7` under the answer to `/connect`
- **THEN** the owner receives `Context7: <n> tools. ● asks first, ○ runs freely, ✕ off. Press a tool to change it.`
  with one button per tool, each marked `●`

#### Scenario: An address connects a server
- **WHEN** the owner sends `/connect https://mcp.deepwiki.com/mcp`
- **THEN** the owner receives the tools' message of `mcp.deepwiki.com`

#### Scenario: Pipeline: A connected server is not connected again
- **GIVEN** a connector `context7`
- **WHEN** the owner presses `featured:context7`
- **THEN** the owner is sent `Context7 is already connected: /connectors`, and the server is asked nothing

#### Scenario: Pipeline: A server that asks for a sign-in is refused
- **GIVEN** a server that answers 401 and declares no key
- **WHEN** it is connected
- **THEN** the owner is sent `<title> asks for a sign-in Duq cannot do yet.`, and no connector is kept

#### Scenario: Pipeline: A server that fails is told with its cause
- **GIVEN** a server whose tools cannot be read, with the error `boom`
- **WHEN** it is connected
- **THEN** the owner is sent `<title> did not connect: boom`, and no connector is kept

#### Scenario: Pipeline: A tool whose name cannot be given to a model is left out
- **GIVEN** a server with the tools `a.b`, `a_b` and one whose model name is longer than 64 characters
- **WHEN** it is connected
- **THEN** the tool `a.b` is kept, and the message names the other two in a line `Left out: …`

### Requirement: A server's key is asked in the chat and kept in the store of secrets

For a server that declares a required secret header the core SHALL ask
`<title> needs a key: <the header's description>. Send /key <name> <key>` before it reads the tools. `/key` SHALL
keep the header's value in the store of secrets under `connector/<name>` — the key, or the header's declared value
with its placeholder replaced by the key — and continue the connection. The key SHALL NOT reach the journal, the
model or the table `connectors`.

#### Scenario: A server with a key is connected
- **WHEN** the owner connects a server of the registry that declares a required secret header and then sends its
  `/key <name> <key>`
- **THEN** the owner receives the question for the key, and after the key the tools' message

#### Scenario: Pipeline: The key fills the declared value
- **GIVEN** a connector whose required secret header `Authorization` declares the value `Bearer {token}`
- **WHEN** the owner sends `/key srv abc`
- **THEN** the secret `connector/srv` holds `Authorization` equal to `Bearer abc`, and the tools are read with it
- **AND** the journal holds no input of the message

#### Scenario: Pipeline: A key nobody asked for is refused
- **WHEN** the owner sends `/key nothing abc`
- **THEN** the owner is sent `Nothing asks for a key.`, and no secret is kept

### Requirement: The owner sets each tool to ask, run freely or stay off

Every tool of a connected server SHALL start as `asks`. A press of the owner on a tool's button SHALL move it from
`asks` to `free`, from `free` to `off` and from `off` to `asks`, and the message's buttons SHALL show the new mark.
The state SHALL survive a restart.

#### Scenario: A press frees a tool
- **GIVEN** the tools' message of `context7` on production
- **WHEN** the owner presses a tool marked `●`
- **THEN** the same message shows that tool marked `○`

#### Scenario: Pipeline: The states follow one another
- **GIVEN** a connector with a tool in the state `asks`
- **WHEN** the owner presses its button three times
- **THEN** its state is `free`, then `off`, then `asks`, and each press updates the message's buttons

### Requirement: The model is given the tools as the owner saw them

Every engine SHALL be given, through the approval gate, every tool of the connected servers that is not `off`, in a
constant order, named `<connector>_<tool>`, with the description and the schema kept at the connection. A tool in
the state `asks` SHALL run only after the owner's confirmation; a `free` one SHALL run at once. A call SHALL reach
the server under the tool's own name with the server's secret headers.

#### Scenario: A free tool answers a question
- **GIVEN** `context7` connected on production and its tools set to `free`
- **WHEN** the owner asks Duq for the documentation of a library
- **THEN** the journal holds a `tool.executed` of a tool named `context7_…`, and the answer uses its result

#### Scenario: A tool that asks waits for the owner
- **GIVEN** a tool of `context7` in the state `asks`
- **WHEN** the model calls it
- **THEN** the owner receives the approval card of that call, and the tool runs only after `Approve`

#### Scenario: Pipeline: The list holds what is kept, without the tools that are off
- **GIVEN** the connectors `b` with the tools `x` (`free`) and `y` (`off`), and `a` with the tool `z.1` (`asks`)
- **WHEN** the tools are listed
- **THEN** the list is `a_z_1` with consequences and `b_x` without, in that order, with their kept descriptions

#### Scenario: Pipeline: A call goes to the server under the tool's own name
- **GIVEN** the connector `a` with the tool `z.1` and the secret header `X-Key` equal to `k`
- **WHEN** `a_z_1` is called with the arguments `{"q":1}`
- **THEN** the server of `a` is called with the tool `z.1`, those arguments and the header `X-Key: k`

### Requirement: The owner sees, refreshes and removes what is connected

To `/connectors` the core SHALL answer `Connected:` with, per connected server, a button of its title that sends its
tools' message, `Refresh` and `Remove`; with none connected, `No MCP server is connected: /connect`. Refresh SHALL
read the tools again, keep the state of an unchanged tool, set a new or changed one to `asks`, and say how many are
new, changed and gone. Remove SHALL delete the server, its tools and its secret.

#### Scenario: A connected server is removed
- **GIVEN** `context7` connected on production
- **WHEN** the owner sends `/connectors` and presses `Remove` in the row of `Context7`
- **THEN** the owner receives `Context7 is removed.`, and the model is given no tool named `context7_…`

#### Scenario: Pipeline: A refresh keeps what did not change and asks for what did
- **GIVEN** a connector with the tools `a` (`free`), `b` (`free`) and `c` (`free`), whose server now has `a`
  unchanged, `b` with another description, and a new `d`
- **WHEN** the owner presses its `Refresh`
- **THEN** `a` is `free`, `b` and `d` are `asks`, `c` is gone, and the owner is sent
  `<title>: 1 new, 1 changed, 1 gone.`

#### Scenario: Pipeline: Nothing connected is said
- **WHEN** the owner sends `/connectors` with no connector
- **THEN** the owner is sent `No MCP server is connected: /connect`

### Requirement: The connector commands are the owner's and work without buttons

The core SHALL NOT append `/connect`, `/connectors`, `/key` or a press on their buttons to the journal. A stranger's
command SHALL get the stranger's reply and a stranger's press SHALL be ignored. In a channel without choice buttons
every button SHALL be a line with its command, and those commands SHALL work in every channel.

#### Scenario: Pipeline: The connector commands leave the journal as it was
- **WHEN** the owner sends `/connect`, `/connectors` and `/key a b`
- **THEN** the journal holds no `input.received` of them

#### Scenario: Pipeline: A stranger connects nothing
- **WHEN** a stranger sends `/connect https://example.org/mcp` and presses `featured:context7`
- **THEN** the stranger is sent the stranger's reply once, and no connector is kept

#### Scenario: Pipeline: A channel without buttons gets commands
- **GIVEN** a channel without choice buttons and a connector `a` with the tool `x`
- **WHEN** the owner sends `/connectors`, then `/connectors a x free`
- **THEN** the first answer names `/connectors tools a`, `/connectors refresh a` and `/connectors remove a`, and the
  tool `x` is `free`

### Requirement: Connections are kept in Postgres

The connected servers and the definitions and states of their tools SHALL be kept in the tables `connectors` and
`connector_tools`, and SHALL be the same after a restart of the core.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **WHEN** the contract suite of the connectors' store runs against the adapter of Postgres
- **THEN** every case passes

#### Scenario: A connection survives a restart
- **GIVEN** `context7` connected on production with a tool set to `free`
- **WHEN** the stack is started again
- **THEN** `/connectors` shows `Context7`, and its tools' message shows that tool marked `○`
