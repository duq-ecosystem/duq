# tool-discovery Specification

## Purpose

The model reaches every tool of the connected MCP servers without being sent their definitions. This spec states
the three tools of the discovery: the search, the description and the call, and how a found tool is gated.

## Requirements

### Requirement: The model finds a server's tools by a search
While a server is connected, the model SHALL be given `tool_search` without asking any server at list time. It SHALL accept an optional `server` argument; without it, every group is read side-by-side. It SHALL score tools (3 in name, 1 in description or argument name) and return at most `DUQ_TOOLS_SEARCH_LIMIT` records, `more`, non-empty `instructions` by server name, and `failed` (omitted when empty). If no group can be read, it SHALL return an error result.

#### Scenario: Duq finds a tool of a connected server and uses it
- **GIVEN** the production installation with a server of many tools connected
- **WHEN** the owner asks Duq in Telegram for something only that server's tools can answer
- **THEN** the model's replies in the journal hold a call of a discovery tool (`tool_search`, `tool_describe` or
  `tool_call`) that names a tool of that server and is answered without an error result, a call of `tool_call` of
  that tool, and the owner receives the answer

#### Scenario: A model call no longer carries the servers' definitions
- **GIVEN** the production installation on the engine `native` with the server of 64 tools connected
- **WHEN** the owner asks the question that took 55 288 input tokens before this change
- **THEN** the usage of the turn's first model call in the journal has less than half as many input tokens

#### Scenario: Pipeline: The model is listed the tools of the core and the three tools of the discovery
- **GIVEN** a source with the tool `core` and the groups `a` and `b`
- **WHEN** the tools are listed
- **THEN** the list is `core`, `tool_search`, `tool_describe`, `tool_call`, and neither group was read

#### Scenario: Pipeline: Without a deferred tool nothing is added
- **GIVEN** a source with the tool `core` and no groups
- **WHEN** the tools are listed
- **THEN** the list is `core`

#### Scenario: Pipeline: A word in the name counts more than one in the description
- **GIVEN** the group tools `a_note` ("Writes a page"), `a_page` ("Reads it") and `b_time` ("Tells the time"),
  and the limit 5
- **WHEN** `tool_search` is called with the query `Page`
- **THEN** the result holds `a_page`, then `a_note`, each with its description and its required arguments, and
  `"more":0`

#### Scenario: Pipeline: A word matches the name of an argument
- **GIVEN** the group tool `a_x` ("Does it") whose schema has the property `title`, and the tool `a_y`
- **WHEN** `tool_search` is called with the query `title`
- **THEN** the result holds `a_x` only

#### Scenario: Pipeline: A search returns no more than the limit
- **GIVEN** three group tools whose names hold `page`, and the limit 2
- **WHEN** `tool_search` is called with the query `page`
- **THEN** the result holds the first two in the order of the list and `"more":1`

#### Scenario: Pipeline: A search that finds nothing and a query without a word say so
- **WHEN** `tool_search` is called with the query `zzz`, and with the query `?!`
- **THEN** the first result is `{"tools":[],"more":0}`, and the second is the error result
  `tool_search takes query: words of what the tool does.`

#### Scenario: Pipeline: A search cuts a long description
- **GIVEN** the group tool `a_x` whose description is 600 characters
- **WHEN** `tool_search` finds it
- **THEN** its record holds the first 500 characters of the description

#### Scenario: Pipeline: A search targeting one server reads only that server
- **GIVEN** groups `a` and `b`, neither held yet
- **WHEN** `tool_search` is called with `server` set to `a`
- **THEN** only `a` is read, and `b` is not asked

#### Scenario: Pipeline: A search reports servers that failed to answer
- **GIVEN** group `a` returning a refusal and group `b` returning `b_x`
- **WHEN** `tool_search` searches all groups
- **THEN** the result includes `"failed":[{"server":"a","error":"..."}]` alongside `b_x`

#### Scenario: Pipeline: Search and describe surface non-empty group instructions without mutating groups without them
- **GIVEN** group `hub` exposing `Instructions()` `"Coordinator protocol"` with tool `hub_card` and group `plain` without `Instructions()` with tool `plain_note`
- **WHEN** `tool_search` and `tool_describe` are called on `hub_card` and `plain_note`
- **THEN** `tool_search` includes `"instructions":{"hub":"Coordinator protocol"}` omitting `plain`, `tool_describe` on `hub_card` includes `"instructions":"Coordinator protocol"`, and `tool_describe` on `plain_note` omits `"instructions"`

### Requirement: The model is told what there is to search
The description of `tool_search` SHALL list every connected server: `<group>: <names>` when its tools are held, and `<group>: not read yet, a search reads it` when not; when those lines exceed `DUQ_TOOLS_LISTING_LIMIT` bytes, held groups SHALL show `<n> tools` (`1 tool` for one) instead. When a `tools.Group` carries a non-empty `Note`, its line SHALL end with ` [<note>]` in both full and count forms.

#### Scenario: Pipeline: The description lists the servers with their tools
- **GIVEN** held groups `a` (`a_x`, `a_y`) and `b` (`b_z`), and a listing limit of 4096
- **WHEN** the tools are listed
- **THEN** the description of `tool_search` ends with the lines `a: a_x, a_y` and `b: b_z`

#### Scenario: Pipeline: An unread server is named without asking it
- **GIVEN** an unread group `a` and a held group `b` (`b_z`)
- **WHEN** the tools are listed
- **THEN** the description of `tool_search` has `a: not read yet, a search reads it` and `b: b_z`, and `a` is not read

#### Scenario: Pipeline: A long list becomes the numbers of tools
- **GIVEN** the same held groups and a listing limit of 10
- **WHEN** the tools are listed
- **THEN** the description of `tool_search` ends with the lines `a: 2 tools` and `b: 1 tool`

#### Scenario: Pipeline: Group notes appear on unread, full, and collapsed server lines
- **GIVEN** an unread group `gmail` with `Note` `"accounts: a@example.com (default), b@example.com"`, a held group `cal` with two tools and the same `Note`, and a held group `plain` without `Note`
- **WHEN** the tools are listed with listing limits `4096` and `10`
- **THEN** `gmail` ends with ` [accounts: a@example.com (default), b@example.com]` without being read, `cal` shows tool names followed by ` [accounts: ...]` at `4096` and `2 tools [accounts: ...]` at `10`, and `plain` shows no brackets

### Requirement: The model reads a found tool's definition

The model SHALL be given `tool_describe`, which takes the name of a tool `tool_search` finds and returns its whole description, its input schema, and its group's `instructions` when non-empty.

#### Scenario: Pipeline: A description is the kept definition
- **GIVEN** the deferred tool `a_x` with a description of 600 characters and a schema
- **WHEN** `tool_describe` is called with the name `a_x`
- **THEN** the result holds the whole description and the schema as they are kept

### Requirement: The model calls a found tool by its name

The model SHALL be given `tool_call`, which takes the name of a tool `tool_search` finds and its arguments. The
arguments SHALL be checked against the tool's schema before anything runs. The call SHALL pass the approval gate
as that tool: a tool in the state `asks` runs only after the owner's confirmation of a card that names it, and a
`free` one runs at once. A name `tool_search` does not find SHALL be answered
`No tool <name>. Find tools with tool_search.` and call nothing.

#### Scenario: A found tool that asks waits for the owner
- **GIVEN** the production installation with a connected server whose tools are in the state `asks`
- **WHEN** the model calls one of them through `tool_call`
- **THEN** the owner receives the approval card that names the server's tool and its arguments, and the tool runs
  only after `Approve`

#### Scenario: A found tool that is free runs at once
- **GIVEN** `context7` connected on production and its tools `free`
- **WHEN** the owner asks Duq for the documentation of a library
- **THEN** the journal holds a call of `tool_call` that names a tool `context7_…` and its result, and the owner is
  shown no card

#### Scenario: Pipeline: A call reaches the tool with its arguments
- **GIVEN** the deferred tool `a_x`
- **WHEN** `tool_call` is called with `{"name":"a_x","arguments":{"q":1}}`, and with `{"name":"a_x"}`
- **THEN** `a_x` is called with `{"q":1}`, then with `{}`, and each result is the tool's own

#### Scenario: Pipeline: Arguments that do not fit the schema call nothing
- **GIVEN** the deferred tool `a_x` whose schema requires the string `q`
- **WHEN** `tool_call` is called with `{"name":"a_x","arguments":{"q":1}}`
- **THEN** the result is an error that begins with `a_x: `, and `a_x` has not run

#### Scenario: Pipeline: A call of a tool with consequences becomes its pending approval
- **GIVEN** the gate over a provider whose deferred tool `a_x` has consequences
- **WHEN** `tool_call` is called with `{"name":"a_x","arguments":{"q":1}}` in a turn
- **THEN** one pending approval is recorded, of the tool `a_x` with the arguments `{"q":1}`, and `a_x` has not run

#### Scenario: Pipeline: A name that is not found calls nothing
- **GIVEN** the tool `core` and the deferred tool `a_x`
- **WHEN** `tool_call` is called with the name `core`, and `tool_describe` with the name `zzz`
- **THEN** the results are the errors `No tool core. Find tools with tool_search.` and
  `No tool zzz. Find tools with tool_search.`, and no tool has run

### Requirement: A connection is told without the tools' descriptions

The text of a connection SHALL be `<title> is connected as <name> with <n> tools: `, with `1 tool` for one, followed
by the names of the tools Duq offers of the server's list, separated by `, `, and a full stop, then
`Every tool asks the owner before it runs.`. It SHALL name no tool Duq does not offer.

#### Scenario: Pipeline: The text of a connection names the tools on one line
- **GIVEN** a server titled `Srv` with the tools `a` and `b`, each with a description
- **WHEN** it is connected as `srv`
- **THEN** the text is `Srv is connected as srv with 2 tools: a, b.` and the line
  `Every tool asks the owner before it runs.`, and holds neither description

#### Scenario: Pipeline: The text of a connection of one tool counts it as one
- **GIVEN** a server titled `Srv` with the tool `find`
- **WHEN** it is connected as `srv`
- **THEN** the text is `Srv is connected as srv with 1 tool: find.` and the line
  `Every tool asks the owner before it runs.`

### Requirement: Arguments that are not JSON run nothing

`tool_call` and `tool_describe` whose arguments are not JSON SHALL be answered with the error result
`The arguments of <tool> are not JSON: <cause>`, and SHALL neither call a tool nor return an error of the core. A
tool whose schema cannot be read is the error `the schema of <name> cannot be read: <cause>`, as
`A schema Duq cannot read is an error of the core` requires.

#### Scenario: Pipeline: Arguments that are not JSON are named and call nothing
- **GIVEN** the deferred tool `a_x`
- **WHEN** `tool_call` is called with the arguments `{"name":`
- **THEN** the result is an error that begins with `The arguments of tool_call are not JSON: `, and `a_x` has not
  run

### Requirement: tool-discovery is built of these packages

The capability SHALL be built of `internal/discovery`, one wrapper of a `tools.Provider` that lists what is not
deferred and gives the three tools over what is. Besides the standard library it SHALL import `internal/tools` and
`internal/toolschema` only, and SHALL be imported only by `cmd/duq`, which wraps with it the gate's view of every
step. The check of a call's arguments is `internal/toolschema`'s, written once for the discovery and the
connectors' manager.

#### Scenario: Pipeline: The import rules of the discovery hold
- **WHEN** `golangci-lint run` checks the repository
- **THEN** `depguard` reports nothing: the strict list of `internal/discovery` allows `internal/tools` and
  `internal/toolschema`, and the strict list of no package but `cmd/duq` allows `internal/discovery`

### Requirement: The port tools.Provider as the discovery wraps it
`internal/discovery` SHALL declare no port: `New` takes its `Limits`, and `Of` wraps a `tools.Source` and returns a
`tools.Provider`, whose `List` returns the error of the wrapped `List` or `Groups` without calling any group's `Read`.
`tool_describe` and `tool_call` SHALL resolve a tool by its group name using `Held` first and `Read` of that group
alone otherwise.

#### Scenario: Pipeline: The discovery keeps the contract of a tools provider
- **WHEN** the contract suite of `toolstest` runs against the discovery over the source in memory
- **THEN** every case passes

#### Scenario: Pipeline: A deferred tool called by its own name is not offered
- **GIVEN** the group tool `a_x` whose schema requires the string `q`
- **WHEN** `a_x` is called with `{"q":"w"}`
- **THEN** the result is `tools.UnknownTool` of `a_x`, and `a_x` has not run

### Requirement: What tool-discovery stores

The capability SHALL store nothing: no table, no secret and nothing in memory between two calls. Every list and
every search is made from what the wrapped provider lists at that call.

#### Scenario: The discovery after a restart answers for the same tools
- **GIVEN** the production installation with a connected server whose tools are not `off`, and an answered question
  of the owner whose turn holds a call of a discovery tool that names a tool of that server
- **WHEN** the core is restarted, and the owner asks Duq the same question
- **THEN** the model's replies in the journal hold a call of a discovery tool (`tool_search`, `tool_describe` or
  `tool_call`) that names the same tool of that server, answered without an error result

### Requirement: The configuration of tool-discovery

The core SHALL read `DUQ_TOOLS_SEARCH_LIMIT`, the most tools one search returns, and `DUQ_TOOLS_LISTING_LIMIT`,
the most bytes of the servers' lines in the description of `tool_search`: each an integer, refused when it is not
above zero. Neither has a default in code: the core SHALL NOT start without one of them, and its error SHALL name
the variable.

#### Scenario: Pipeline: A limit of the discovery that is absent or not above zero stops the core
- **WHEN** the core is started without each of the two variables in turn, and with each equal to `0`
- **THEN** each start fails, and its error names the variable

### Requirement: The libraries of tool-discovery

The arguments of a call SHALL be checked against the tool's schema by `github.com/google/jsonschema-go`, through
`toolschema.Check`, which gives the reason a call is refused or an error for a schema it cannot read. The score of a search is written
by hand: it is the rule of this capability, three for the name and one for the rest, and no library holds it.

#### Scenario: Pipeline: Arguments are checked through the whole schema
- **GIVEN** the deferred tool `a_x` whose schema requires, in the object `page`, the integer `size` of at least 1
- **WHEN** `tool_call` is called with `{"name":"a_x","arguments":{"page":{"size":0}}}`
- **THEN** the result is an error that begins with `a_x: `, and `a_x` has not run

### Requirement: A schema Duq cannot read is an error of the core

`tool_call` of a deferred tool whose input schema is not a JSON Schema Duq resolves SHALL NOT call the tool, and
`tool_search` over a deferred tool whose schema it cannot read SHALL NOT score it as a tool without properties: each
SHALL return an error of the core that names the tool and the cause. Such a tool is left out where its definition is
read (`connector-hardening`).

#### Scenario: Pipeline: A call of a tool with an unreadable schema is refused

- **WHEN** the model calls through `tool_call` a deferred tool whose schema does not resolve
- **THEN** the call returns an error naming the tool and no result, and the provider is not called

#### Scenario: Pipeline: A search over a tool with an unreadable schema fails with its name

- **WHEN** a deferred tool's schema has properties that are not an object, and the model searches
- **THEN** the search returns an error naming that tool and no result
