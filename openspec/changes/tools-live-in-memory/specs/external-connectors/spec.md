## ADDED Requirements

### Requirement: The model is given a server's tools as the server lists them

Every engine SHALL reach through `tool_call`, behind the approval gate, every tool the connected servers list that
is not `off`, named `<connector>_<tool>`, with the description and the schema the server lists. A tool in the state
`asks` SHALL run only after the owner's confirmation; a `free` one SHALL run at once. A call SHALL reach the server
under the tool's own name, with the values the owner gave and every required header declared with a constant
value.

#### Scenario: A free tool answers a question
- **GIVEN** `context7` connected on production and its tools `free`
- **WHEN** the owner asks Duq for the documentation of a library
- **THEN** the model's reply in the journal holds a call of `tool_call` that names a tool `context7_…` and its
  result, and the owner is shown no card

#### Scenario: A tool that asks waits for the owner
- **GIVEN** a tool of `context7` in the state `asks`
- **WHEN** the model calls it
- **THEN** the owner receives the approval card of that call, and the tool runs only after `Approve`

#### Scenario: Pipeline: The list holds what the server lists, without the tools that are off
- **GIVEN** the connectors `b`, whose server lists `x` and `y`, `x` set to `free` and `y` to `off`, and `a`, whose
  server lists `z.1`, with no decision
- **WHEN** the provider of the connectors lists its tools
- **THEN** after the five managing tools the list is `a_z_1` with consequences and `b_x` without, in that order,
  with the descriptions the servers list, each deferred, of the groups `a` and `b`

#### Scenario: Pipeline: An approved call finds its tool after a restart
- **GIVEN** a connected connector `a` whose server lists `x`, an approval of `a_x` that waits in the journal, and a
  manager built anew over the same store
- **WHEN** the approved call is run
- **THEN** the server of `a` is asked for its list and then called with the tool `x` and the frozen arguments

#### Scenario: Pipeline: A call goes to the server under the tool's own name
- **GIVEN** the connector `a` whose server lists the tool `z.1`, and the kept value `k` of its header `X-Key`
- **WHEN** `a_z_1` is called with the arguments `{"q":1}`
- **THEN** the server of `a` is called with the tool `z.1`, those arguments and the header `X-Key: k`

#### Scenario: Pipeline: A constant required header is sent as declared
- **GIVEN** a server whose required header `X-Version` declares the value `2` and that declares no other header
- **WHEN** it is connected, and one of its tools is called
- **THEN** the owner is asked for no key, and the server receives `X-Version: 2` when its tools are read and when
  the tool is called

### Requirement: Duq lists and removes what is connected

The model SHALL be given tools that list the connected servers with their tools and states, and remove a server.
There SHALL be no tool and no command that reads a server's tools again: the list follows the server by the rule
of `The model is given a server's tools as the server lists them`. Removing SHALL be a tool with consequences and
SHALL delete the server, the owner's decisions about its tools and its secret, and close the held list.

#### Scenario: Duq removes a server on the owner's word
- **GIVEN** `context7` connected on production
- **WHEN** the owner tells Duq to disconnect Context7 and approves the card of `connectors_remove`
- **THEN** Duq answers that it is removed, and `/connectors` answers `No MCP server is connected.`

#### Scenario: Pipeline: Removing deletes the server, its decisions and its secret
- **GIVEN** a connector `a` with a decision, a held list and the secret `connector/<identity>`
- **WHEN** `connectors_remove` is called for `a`
- **THEN** the store holds no connector `a`, the secret is gone, the held list is closed, and the text is
  `<title> is removed.`

### Requirement: A failure of the core is an error and a failure of a server is text

The manager SHALL return a failure of the core as an error and tell only a failure of the server as text. An
answered call SHALL be its result whatever the close of its session returns. A removal SHALL end the wait of the
connector's sign-in, delete its secrets, then its row with the decisions about its tools: two ports no transaction
spans, in the order that leaves no secret without its connector. A sign-in its removal ended SHALL tell nothing. A
cut result SHALL be valid UTF-8.

#### Scenario: Pipeline: A listing fails as the core when the core fails

- **WHEN** the store of secrets fails while the tools of a connected connector are listed for the model
- **THEN** the listing returns the error, and no tool

#### Scenario: Pipeline: A name is not free when the store fails

- **WHEN** the store of connectors fails while a name is checked
- **THEN** the connection returns the error

#### Scenario: Pipeline: A removal that fails keeps no secret without its connector

- **WHEN** the store of secrets fails at a removal
- **THEN** the connector is still kept

#### Scenario: Pipeline: A removal that fails after the secrets is finished by the next
- **GIVEN** a connector `srv` with its two secrets, and a store of connectors whose first deletion fails
- **WHEN** `srv` is removed twice
- **THEN** the first removal returns the store's error and leaves `srv` kept with neither secret, and the second
  answers `<title> is removed.` and leaves no connector `srv`

#### Scenario: Pipeline: A removed connector ends its sign-in silently

- **WHEN** a connector with a sign-in under way is removed
- **THEN** the owner is told only that it is removed, and the connector is dropped once

#### Scenario: Pipeline: A result is cut between characters

- **WHEN** the bound of a result falls inside a character of several bytes
- **THEN** the kept text ends before that character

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
- **GIVEN** a server with the tools `a.b`, `a_b` and one whose model name is longer than 64 characters
- **WHEN** it is connected
- **THEN** the store holds the connector, connected, with no decision
- **AND** the text is `<title> is connected as <name> with 1 tool: a.b.` and the line
  `Every tool asks the owner before it runs.`, and the provider lists of it `<name>_a_b` alone, with consequences

#### Scenario: Pipeline: A connected server is not connected again
- **GIVEN** a connector `context7`, connected, whose list is held
- **WHEN** `connectors_connect` is called with `context7`
- **THEN** its text is `Context7 is already connected.`, and the server is asked nothing

#### Scenario: Pipeline: Connecting a connected server that fails says so
- **GIVEN** a connector `a` titled `A`, connected, whose list is not held and whose server fails with `boom`
- **WHEN** `a` is connected
- **THEN** the text begins with `A did not answer: `

### Requirement: An action on a server that is not kept or does not answer is told

Setting the tools and a removal of a name that is not kept SHALL answer `No MCP server is connected as <name>.`.
Setting the tools of a server that fails its listing SHALL answer `<title> did not answer: <cause>` and keep no
state, and so SHALL its card refuse. A call of a server's tool that fails SHALL be the error result
`<title> did not answer: <cause>`, and a name that is no tool the error result `unknown tool "<name>"`.

#### Scenario: Pipeline: Setting the tools of an unknown connector or of a failing server is told
- **GIVEN** a connected connector `a` titled `A` whose server fails with `boom`
- **WHEN** `connectors_set_tools` is called for `b`, then for `a`, each with the state `free`
- **THEN** the texts are `No MCP server is connected as b.` and one that begins with `A did not answer: `, and no
  state is kept

#### Scenario: Pipeline: A call of a server that fails is an error result
- **GIVEN** a connector titled `A` whose server lists a tool and then fails a call with `boom`
- **WHEN** its tool is called, and a tool `a_none` it does not have
- **THEN** the results are errors: one that begins with `A did not answer: `, and `unknown tool "a_none"`

### Requirement: external-connectors is built of its packages

The capability SHALL be built of `internal/connectors` (the ports and their values), with below it `manager` (the
actions, the catalogue, the vault, the held lists, the provider of the tools, the commands), `postgres` (the
store), `mcp` (the client of the servers), `registry` (the registry's client) and `connectorstest` (the contracts
and the ports in memory). A rule of the capability SHALL be written in the manager alone, and the manager SHALL ask
the registry through its catalogue alone.

#### Scenario: Pipeline: A tool without a decision asks by the manager's rule
- **GIVEN** the store in memory, and a connected connector whose server lists `a`, set to `free`, and `b`
- **WHEN** the provider lists its tools
- **THEN** `a` is without consequences and `b` with, and the store holds the one decision, of `a`

### Requirement: The same actions are commands of the core, kept as inputs

`/connect`, `/connectors` and `/key` of the owner SHALL be answered by the core itself with the text of the action,
without a card, and SHALL be appended to the journal as inputs of the kind `command`. `/connect` with one word that
holds a slash or names a shipped server connects it, and searches any other words; `/connectors` lists, removes or
sets states. An unknown form SHALL be answered with its usage, a stranger with the stranger's reply.

#### Scenario: The commands show and change the connections
- **GIVEN** the production installation with `context7` connected
- **WHEN** the owner sends `/connectors`, then `/connectors context7 off`, then `/connectors`
- **THEN** the first answer lists the tools of `context7` with their states, and the last lists them all as `off`

#### Scenario: Pipeline: The commands map to the actions
- **WHEN** the owner sends `/connect`, `/connect some words`, `/connect https://example.org/mcp`,
  `/connectors remove a`, `/connectors a free` and `/connectors a x free`
- **THEN** the search with an empty query, the search of `some words`, the connection of the address, the removal,
  the setting of every tool of `a` to `free` and the setting of `x` to `free` are called, and the owner is sent the
  text of each

#### Scenario: Pipeline: An unknown form gets the usage
- **WHEN** the owner sends `/connectors a b c d`, `/key a` and `/key a b c`
- **THEN** the owner is sent the usage of `/connectors`, one line per form, none of which reads a server again,
  and twice the usage of `/key`, and the journal is given no word of the two calls of `/key`

#### Scenario: Pipeline: A stranger connects nothing
- **WHEN** a stranger sends `/connect https://example.org/mcp`
- **THEN** the stranger is sent the stranger's reply, and no action is called

#### Scenario: Pipeline: The connector commands are inputs of their kind
- **WHEN** the owner sends `/connect`, `/connectors` and `/key a b`
- **THEN** the journal holds three `input.received` of the kind `command` and none of the kind `message` of them,
  and no event holds `b`

### Requirement: The list of a server's tools is held in memory

Duq SHALL read the list of a server's tools from the server whole, every page, and hold it in memory. A list SHALL
be held until the server says that it changed (`notifications/tools/list_changed`), its connector is removed or the
core stops; a list that is not held SHALL be read when the tools of its connector are next asked for. The tools of
a server that fails its listing SHALL be absent until it answers, and the tools of the other servers SHALL be
given.

#### Scenario: A server's tools are read again after a restart
- **GIVEN** `context7` connected on production, one of its tools set to `free`
- **WHEN** the stack is started again, and the owner asks Duq for the documentation of a library
- **THEN** the model's reply in the journal holds a call of `tool_call` that names a tool `context7_…` and its
  result, and `/connectors` lists the tools of `context7`, that one `free`

#### Scenario: Pipeline: A held list is not read again
- **GIVEN** a connected connector whose server lists `x`
- **WHEN** the provider lists its tools twice, and one of them is called
- **THEN** the server was asked for its list once

#### Scenario: Pipeline: A server that says its list changed is read again
- **GIVEN** a connected connector whose server lists `x`, and a provider that listed its tools
- **WHEN** the server lists `x` and `y` and says that its list changed, and the provider lists its tools
- **THEN** the list holds `x` and `y`, the server was asked for its list twice, and the first listing was closed

#### Scenario: Pipeline: A server that does not answer its listing has no tools until it answers
- **GIVEN** the connected connectors `a`, whose server fails with `boom`, and `b`, whose server lists `x`
- **WHEN** the provider lists its tools, the server of `a` then lists `y`, and the provider lists its tools again
- **THEN** the first list holds `b_x` and no tool of `a` and returns no error, and the second holds `a_y` and `b_x`

#### Scenario: Pipeline: A connector that is not connected is not listed for the model
- **GIVEN** a kept connector that waits for a key, whose server lists `x` to anybody
- **WHEN** the provider lists its tools
- **THEN** the list holds no tool of it, and its server is asked nothing

### Requirement: A tool Duq cannot offer is dropped and not named

Of a server's list Duq SHALL NOT offer a tool whose name for the model, `<connector>_<tool>` with every character
outside `a-zA-Z0-9_-` turned into `_`, is longer than 64 characters or equals an earlier one's, whose name holds a
NUL character, or whose input schema is not a JSON Schema Duq resolves. Such a tool SHALL be dropped wherever the
list is read, by one function, and SHALL NOT be named to the owner. The other tools SHALL be offered.

#### Scenario: Pipeline: The tools Duq offers of a list are chosen once
- **GIVEN** a server that lists `a.b`, `a_b`, a tool whose name holds a NUL character and a tool whose input schema
  is `{"type":"object","properties":[]}`
- **WHEN** it is connected, the provider lists its tools, and `connectors_list` and `connectors_set_tools` with no
  tools are called
- **THEN** the text of the connection, the provider, the list and the count of the tools set all hold `a.b` alone

### Requirement: A decision is of the tool's name alone

A decision of the owner SHALL be kept by the tool's name alone. Duq SHALL NOT compare a tool's description or
schema with an earlier one, SHALL keep no copy, hash or fingerprint of either, and SHALL tell nothing as new,
changed or gone; no tool returns to `asks` by itself. A decision about a tool the server lists no more SHALL stay
with its connector and apply when the server lists that name again.

#### Scenario: Pipeline: A decision is by the tool's name whatever the server says of the tool
- **GIVEN** a connector whose server lists `a` and `b`, `a` set to `free`
- **WHEN** the server says that its list changed, and then lists `a` with another description and schema, and a
  new `c`, and no `b`
- **THEN** the provider lists `a` without consequences, with the new description, and `c` with consequences
- **AND** when the server lists `b` again after `b` was set to `off` before it went, `b` is not listed

### Requirement: A listing hears the server

The result of `Servers.Tools` SHALL be a `connectors.Listing`: the tools the server lists, every page; `Changed`,
a channel closed once the server said that the list changed; and `Close`, which ends the hearing and is never nil.
The client of `internal/connectors/mcp` SHALL hear a server that speaks the revision 2026-07-28 and declares
`tools.listChanged`, in the session that read the list, and SHALL close the session of any other server when
`Tools` returns: its `Changed` is never closed.

#### Scenario: Pipeline: The client hears a server say that its list changed
- **GIVEN** a server of the test that speaks the revision 2026-07-28 and declares `tools.listChanged`, and its
  listing read by the client of `internal/connectors/mcp`
- **WHEN** a tool is added to the server
- **THEN** the listing's `Changed` is closed, and after `Close` the server holds no stream of the client

#### Scenario: Pipeline: A server that cannot say its list changed is not listened to
- **GIVEN** a server of the revision 2026-07-28 that does not declare `tools.listChanged`, and a server of the SSE
  transport
- **WHEN** the client of `internal/connectors/mcp` reads the tools of each
- **THEN** each listing's `Changed` is never closed, and its session is closed when `Tools` returns

### Requirement: The connections made before are not kept

The connections of an installation made before this change SHALL NOT be kept: one migration drops `connectors`
and `connector_tools`, creates them anew and deletes the secrets `connector/*` and `oauth/*`, and touches no other
table and no other secret. The core SHALL start whatever the journal holds of them: an approval that waits for a
tool of a dropped connector is answered `unknown tool "<name>"` when the owner approves it.

#### Scenario: Pipeline: The migration keeps no connection and no secret of one
- **GIVEN** a database as it was before the migration 7, with a connector `srv`, a tool of it, the secrets
  `connector/<identity>` and `oauth/<identity>`, a secret of a channel and a user
- **WHEN** the migrations are applied
- **THEN** `connectors` and `connector_tools` are empty and of the new form, neither secret of the connector is
  kept, and the secret of the channel and the user are as they were

#### Scenario: The owner connects the servers again after the new version
- **GIVEN** the production installation with two servers connected before the new version
- **WHEN** the new version is deployed, and the owner sends `/connectors`, then connects one of the servers again
- **THEN** the first answer is `No MCP server is connected.`, the core started without an error, and the
  connection names the server's tools

### Requirement: The port connectors.Decisions

`connectors.Decisions` SHALL keep what was decided of a kept connector, as a port of its own beside
`connectors.Store`, which has the five methods a port may have (`A-4`); one adapter is both. `SetConnected` marks
the connector given connected and empties its link; `SetState` keeps the state for every name given, written or
replaced. Both are of the identity given, and `ErrNotFound` for one that is not kept.

#### Scenario: Pipeline: A decision is of the connector it was made for
- **GIVEN** the connectors `a` and `b` in a store of the contract suite, and the tools `x` and `y` of `b` set to
  `free`
- **WHEN** the tools `y` and `z` of `b` are set to `off`
- **THEN** `List` gives `b` the decisions `x` `free`, `y` `off` and `z` `off`, and `a` none

## MODIFIED Requirements

### Requirement: The owner tells Duq how each tool runs

Every tool a connected server lists SHALL run as `asks` until the owner decides otherwise. The model SHALL be given
`connectors_set_tools`, a tool with consequences that sets the tools it names, or every tool the server lists when
it names none, to `asks`, `free` (runs at once) or `off` (not given to the model), and answers
`<title>: <n> tools set to <state>.`, with `1 tool` when it set one. A decision SHALL survive a restart.

#### Scenario: Duq frees a server's tools on the owner's word
- **GIVEN** `context7` connected on production
- **WHEN** the owner tells Duq that the tools of Context7 may run without asking, and approves the card of
  `connectors_set_tools`
- **THEN** `/connectors` shows the tools of `context7` as `free`

#### Scenario: The owner sets one tool by a command
- **GIVEN** `context7` connected on production, and `<tool>` the name of one of its tools as `/connectors` shows it
- **WHEN** the owner sends `/connectors context7 <tool> asks`
- **THEN** Duq replies `Context7: 1 tool set to asks.`

#### Scenario: Pipeline: Tools are set by name, and all at once
- **GIVEN** a connector `a` whose server lists the tools `x`, `y` and `z`, with no decision
- **WHEN** `connectors_set_tools` is called for `a` with the tools `x` and the state `off`, then with no tools and
  the state `free`
- **THEN** `x` is `off` and the others `asks` after the first call, and all three are `free` after the second

#### Scenario: Pipeline: The number of the tools set is told with its noun
- **GIVEN** a connector `a` titled `A` whose server lists `x`, `y` and `z`, and a connector `b` titled `B` whose
  server lists no tool
- **WHEN** `connectors_set_tools` is called for `a` with the tool `x` and the state `off`, for `a` with no tools
  and the state `free`, and for `b` with no tools and the state `free`
- **THEN** the texts are `A: 1 tool set to off.`, `A: 3 tools set to free.` and `B: 0 tools set to free.`

#### Scenario: Pipeline: An unknown connector, tool or state is named
- **GIVEN** a connector `a` titled `A` whose server lists the tool `x`
- **WHEN** `connectors_set_tools` is called for the connector `b`, for the tool `y` of `a`, and for `a` with the
  state `loud`, in turn
- **THEN** the texts are `No MCP server is connected as b.`, `A has no tool y.` and
  `There is no state loud: a state is asks, free or off.`, and no state is kept

### Requirement: A connector's name is made from the server's

A connector's name SHALL be the host of an address, or the part of a registry name after its last slash: in lower
case, every run of characters outside `a-z0-9` turned into one dash, no dash at its ends, at most 24 characters;
`connectors` and `remove` get `-mcp` after them. When that name is empty, or a shipped server or a connector kept
at another address has it, the name SHALL be made of it, a dash and the path of the address or the part of the
registry name before the slash.

#### Scenario: Pipeline: A name is made of a registry name or of a host
- **WHEN** the names of `com.example/My_Docs.Server`, `io.example/a-very-long-server-name-of-docs`, the host
  `mcp.deepwiki.com` and the hosts `connectors`, `refresh` and `remove` are made
- **THEN** they are `my-docs-server`, `a-very-long-server-name`, `mcp-deepwiki-com`, `connectors-mcp`, `refresh`
  and `remove-mcp`

#### Scenario: Pipeline: A taken name gets the second part after a dash
- **WHEN** the second name of the registry entry `io.github.someone/github` is made, and a connector `srv-test`
  is kept at another address when `https://srv.test/mcp` is connected
- **THEN** the names are `github-io-github-someone` and `srv-test-mcp`

#### Scenario: Pipeline: A server without a name of its own takes the second or is refused
- **WHEN** the registry entries `io.example/_` and `_/-` are connected
- **THEN** the first is kept as `io-example`, and the text of the second is
  `_/- did not connect: _/- has no name Duq can give it`, and it is not kept

### Requirement: The managing tools take only their own arguments

The provider SHALL list `connectors_search`, `connectors_list`, `connectors_connect`, `connectors_set_tools` and
`connectors_remove`, in this order, with consequences on `connectors_connect`, `connectors_set_tools` and
`connectors_remove` only. A call whose arguments are not an object, hold a key the tool does not take, or lack or
leave empty a required one SHALL do nothing and answer with a text that begins with `<tool>: ` and names what is
wrong.

#### Scenario: Pipeline: The managing tools carry their marks
- **WHEN** the tools are listed with no connector
- **THEN** the list is `connectors_search`, `connectors_list`, `connectors_connect`, `connectors_set_tools`,
  `connectors_remove`, with consequences on `connectors_connect`, `connectors_set_tools` and `connectors_remove`
  only

#### Scenario: Pipeline: A call with wrong arguments does nothing and names them
- **WHEN** `connectors_connect` is called with `{"name":"context7"}`, with `{"server":""}` and with `["context7"]`
- **THEN** each text begins with `connectors_connect: `, the first names `name`, and neither the registry nor a
  server is asked

### Requirement: The list tells what every connector waits for

`connectors_list` SHALL answer `No MCP server is connected.` when none is kept, and otherwise, by the connectors'
names, a line `<name> — <title>, <address>`, then a line `  <tool>: <state>` for every tool its server lists that
Duq offers, `asks` without a decision. The line of a connector that is not connected SHALL end with
`, waits for a key`, else `, waits for a sign-in` when a link is kept, else `, not connected`; that of a connected
one whose server fails, with `, did not answer: <cause>`.

#### Scenario: Pipeline: The list names every connector with its tools and states
- **GIVEN** the connector `a` whose server lists `x`, `y` and `z`, `x` set to `free` and `y` to `off`, and the
  connector `b` that waits for a key
- **WHEN** `connectors_list` is called
- **THEN** its text is `a — <title>, <address>`, `  x: free`, `  y: off`, `  z: asks` and
  `b — <title>, <address>, waits for a key`, one per line

#### Scenario: Pipeline: The list claims a sign-in only while its link is kept
- **GIVEN** the kept connector `srv`, titled `Srv`, that asks no key, whose connection ended with
  `Srv did not connect: ` and a cause because its server cannot be reached
- **WHEN** the connectors are listed, and again once the store holds the link of a sign-in for `srv`
- **THEN** the lists are `srv — Srv, https://srv.test/mcp, not connected` and
  `srv — Srv, https://srv.test/mcp, waits for a sign-in`

#### Scenario: Pipeline: The list tells a server that does not answer
- **GIVEN** the connected connector `a` titled `A` at `https://a.test/mcp`, whose server fails with `boom`
- **WHEN** `connectors_list` is called
- **THEN** its text is one line that begins with `a — A, https://a.test/mcp, did not answer: `

### Requirement: The port connectors.Store

`connectors.Store` SHALL keep the connectors, and nothing a server says of a tool. `Add`, `Get`, `Remove` and
`SetSignIn` are as `connector-identified` left them. `List` returns all by name, each with the owner's decisions
about its tools by the tool's name, as one read.

#### Scenario: Pipeline: The store of connectors keeps its contract in memory
- **WHEN** the contract suite of `connectorstest` runs against the store in memory
- **THEN** every case passes: a connector added is returned with an identity and read back with it, not connected,
  a taken name returns the first connector as it was, the list is by name with the decisions of each connector, a
  removed connector is `ErrNotFound` by its name and its removal again is no error, a connector added under the
  name of a removed one has another identity and no decision and is not removed by the removal of the first, a
  connector added with a link is kept without it, a link set is returned and listed until it is set to none, a
  second link set while one is held returns the first and leaves it held, a link set for a removed connector is
  `ErrNotFound` and leaves the connector kept under its name without one, a connector marked connected is listed
  connected with no link, a state set for names is listed for each, a state set again replaces the first, and a
  mark and a state set for a removed connector are `ErrNotFound` and leave the connector kept under its name as it
  was

### Requirement: The port connectors.Servers

`Tools`, `Call` and `SignIn` (`connector-sign-in`) of `connectors.Servers` SHALL each return one of three: the
result; a `connectors.Failure` with its cause, `Refused` for a 401 and not `Refused` for any other answer Duq cannot
go on with and for none; or an error, Duq's own failure, a session without any exchange included. The
cause of a response past the bound SHALL be a `TooLargeError`. An error another requirement names for what a server
did is that cause.

#### Scenario: Pipeline: The client of the servers names what a server answered
- **WHEN** the client of `internal/connectors/mcp` reads the tools of a server of two pages, of one that answers
  401, and of one whose response is past the bound
- **THEN** it returns the tools of both pages, sent the server's headers; a failure that is `Refused`; and a
  failure that is not `Refused` whose cause is the `TooLargeError` of the bound

#### Scenario: Pipeline: The servers in memory and the client of the servers keep one contract
- **WHEN** the suite of the port `Servers` of `connectorstest` runs against the servers in memory and against the
  client of `internal/connectors/mcp` over a server of the test
- **THEN** every case passes for both: the tools a server lists are returned, in a listing whose `Changed` is open;
  `Changed` is closed after the server said that its list changed, and not after `Close`; a call returns the
  server's result for the tool and the arguments it was sent; a server that answers 401 is a failure that is
  `Refused`; a server that answers with an error of its own, and a server that cannot be reached, are each a
  failure that is not `Refused`; a sign-in over `sse` is a failure whose cause is `ErrNoSignIn`; a sign-in gives
  `fetch` a link with its state, keeps the grant by `Keep` and returns the tools; a `RefusalError` of `fetch` is
  the cause of the sign-in's failure; and the error of a `Keep` that fails, and of a `fetch` that fails otherwise,
  is in the error of the sign-in, which returns no failure

#### Scenario: Pipeline: A renewal the store fails is the call's error
- **GIVEN** a kept grant whose token has expired, and `Grants` whose `Renew` returns an error of its own
- **WHEN** the client of `internal/connectors/mcp` calls a tool
- **THEN** `errors.Is` finds that error in the error of the call, and the call returns no failure

#### Scenario: Pipeline: A sign-in names a response past the bound as every method does
- **GIVEN** the client of `internal/connectors/mcp` with a bound of 10 bytes, and a server that asks for no sign-in
- **WHEN** `SignIn` is called for it
- **THEN** no code is fetched, and the cause of the failure is the `TooLargeError` of 10

#### Scenario: Pipeline: An answer that is not one of MCP is the server's failure
- **GIVEN** a server that answers every request with the status 200 and a page of HTML
- **WHEN** the client of `internal/connectors/mcp` reads its tools
- **THEN** it returns a failure that is not `Refused` and no error

### Requirement: What external-connectors stores

The capability SHALL store the connectors in `connectors`, which exists because a connection survives a restart,
and the owner's decisions in `connector_tools`, which exists because a decision survives a restart;
`connectors.id` is the identity a decision and a secret are of. It SHALL keep one secret per connector,
`connector/<identity>`. Nothing a server says of its tools SHALL be stored: the list is not state of Duq, it is
held in memory and read from the server again after a restart.

#### Scenario: Pipeline: The store of connectors keeps its contract on Postgres
- **GIVEN** the tables as the migrations leave them, the last being `0007_connectors_anew.sql`
  ```sql
  CREATE TABLE connectors (
      name         text        PRIMARY KEY,
      id           text        NOT NULL UNIQUE DEFAULT gen_random_uuid()::text,
      title        text        NOT NULL,
      url          text        NOT NULL,
      transport    text        NOT NULL,
      headers      json        NOT NULL,
      connected_at timestamptz,
      sign_in      text        NOT NULL DEFAULT ''
  );

  CREATE TABLE connector_tools (
      connector text NOT NULL REFERENCES connectors (id) ON DELETE CASCADE,
      name      text NOT NULL,
      state     text NOT NULL,
      PRIMARY KEY (connector, name)
  );
  ```
- **WHEN** the contract suite of the connectors' store runs against the adapter of Postgres
- **THEN** every case passes

#### Scenario: A connection survives a restart
- **GIVEN** `context7` connected on production with its tools set to `free`
- **WHEN** the stack is started again
- **THEN** `/connectors` lists `context7` with its tools `free`

### Requirement: The manager is built of its ports and the shipped list

`internal/connectors/manager` SHALL offer `New`, given its ports, the shipped servers, the sign-ins and its
configuration; `NewProvider`, the `tools.Provider` of the managing tools and of the tools the connected servers
list; `Commands`, the values of the port `command` for `connect`, `connectors` and `key`; and `Close`, which closes
every held list. The shipped servers SHALL be a Go literal of `cmd/duq`: no file is read for them and nothing
checks them at the start.

#### Scenario: Pipeline: The provider of the connectors keeps the contract of a tools provider
- **WHEN** the contract suite of `toolstest` runs against the provider over the ports in memory
- **THEN** every case passes

#### Scenario: Pipeline: Closing the manager closes every held list
- **GIVEN** two connected connectors whose lists are held
- **WHEN** the manager is closed
- **THEN** both listings are closed

#### Scenario: The shipped servers are offered after the list became code
- **GIVEN** the production installation with the new version deployed
- **WHEN** the owner sends `/connect`, then `/connect deepwiki`
- **THEN** the first answer has the line of every shipped server that is not connected, of `context7`, `deepwiki`,
  `microsoft-learn`, `huggingface`, `cloudflare-docs` and `gitmcp`, and the second says that DeepWiki is connected
  and names its tools

## REMOVED Requirements

### Requirement: The port connectors.ToolStore

**Reason**: It kept the copy of a server's tools. What is left of it, the owner's decision about a tool, is one
method of the port of the decisions.
**Migration**: `The port connectors.Decisions`: `SetState` keeps a decision, `SetConnected` marks a connection
finished; `List` of `connectors.Store` returns the decisions.

### Requirement: The model is given a server's tools as they were kept

**Reason**: The tools are no longer kept: the list is the server's, read from it and held in memory.
**Migration**: `The model is given a server's tools as the server lists them`.

### Requirement: Duq lists, refreshes and removes what is connected

**Reason**: There is no refresh: no tool and no command reads a server's tools again, nothing is compared with an earlier definition, and nothing is told as new, changed or gone.
**Migration**: `Duq lists and removes what is connected`.

### Requirement: A failure is told as what it is

**Reason**: Its scenario of a refresh has no refresh to speak of.
**Migration**: `A failure of the core is an error and a failure of a server is text`.

### Requirement: Duq connects a server by a name or an address

**Reason**: A connection keeps nothing of the tools, and names no tool it left out.
**Migration**: `Duq connects a server by its name or its address`.

### Requirement: An action on a server that is not kept or does not answer says so

**Reason**: Its scenario of a refresh has no refresh to speak of.
**Migration**: `An action on a server that is not kept or does not answer is told`.

### Requirement: external-connectors is built of these packages

**Reason**: Its scenario of a refresh has no refresh to speak of, and the store is one.
**Migration**: `external-connectors is built of its packages`.

### Requirement: The same actions are commands of the core for debugging

**Reason**: `/connectors` has no refresh; and `commands-are-inputs` replaced the requirement by one of another name.
**Migration**: `The same actions are commands of the core, kept as inputs`.
