## ADDED Requirements

### Requirement: The model finds a server's tools by a search

While a server is connected with a tool that is not `off`, the model SHALL be given `tools_search`. It SHALL match a
case-insensitive regular expression against each such tool's name, description, and the names and descriptions of
its arguments, and return the full definitions of at most `DUQ_TOOLS_SEARCH_LIMIT` matches and the number left out.
Its description SHALL name the connected servers and the number of tools of each.

#### Scenario: Duq finds a tool of a connected server and uses it
- **GIVEN** the production installation with a server of many tools connected
- **WHEN** the owner asks Duq in Telegram for something only that server's tools can answer
- **THEN** the model's replies in the journal hold a call of `tools_search`, then a call of `tools_call` that names
  a tool of that server, and the owner receives the answer

#### Scenario: A model call no longer carries the servers' definitions
- **GIVEN** the production installation on the engine `native` with the server of 64 tools connected
- **WHEN** the owner asks the question that took 55 288 input tokens before this change
- **THEN** the usage of the turn's first model call in the journal has less than half as many input tokens

#### Scenario: Pipeline: The model is listed the tools of the core and the two tools of the discovery
- **GIVEN** a provider with the tool `core` and the deferred tools `a_x` and `b_y` of the groups `a` and `b`
- **WHEN** the tools are listed
- **THEN** the list is `core`, `tools_search`, `tools_call`, and the description of `tools_search` ends with
  `Servers: a (1 tools), b (1 tools)`

#### Scenario: Pipeline: Without a deferred tool nothing is added
- **GIVEN** a provider with the tool `core` only
- **WHEN** the tools are listed
- **THEN** the list is `core`

#### Scenario: Pipeline: A search returns the definitions of what matches
- **GIVEN** the deferred tools `a_read` ("Reads a page"), `a_write` ("Writes a page", with the argument `title`) and
  `b_time` ("Tells the time"), and the limit 5
- **WHEN** `tools_search` is called with `PAGE`, and with `^title$`
- **THEN** the first result holds `a_read` and `a_write` with their descriptions and schemas and `"more":0`, and the
  second holds `a_write` only

#### Scenario: Pipeline: A search returns no more than the limit
- **GIVEN** three deferred tools whose names begin with `a_`, and the limit 2
- **WHEN** `tools_search` is called with `^a_`
- **THEN** the result holds the first two in the order of the list and `"more":1`

#### Scenario: Pipeline: A search that finds nothing and a pattern that is not one say so
- **WHEN** `tools_search` is called with `zzz`, and with `(`
- **THEN** the first result is `{"tools":[],"more":0}`, and the second is an error result that begins with
  `( is not a regular expression:`

### Requirement: The model calls a found tool by its name

The model SHALL be given `tools_call`, which takes the name of a tool `tools_search` finds and its arguments. The
call SHALL pass the approval gate as that tool: a tool in the state `asks` runs only after the owner's
confirmation of a card that names it, and a `free` one runs at once. A name `tools_search` does not find SHALL be
answered `No tool <name>. Find tools with tools_search.` and call nothing.

#### Scenario: A found tool that asks waits for the owner
- **GIVEN** the production installation with a connected server whose tools are in the state `asks`
- **WHEN** the model calls one of them through `tools_call`
- **THEN** the owner receives the approval card that names the server's tool and its arguments, and the tool runs
  only after `Approve`

#### Scenario: A found tool that is free runs at once
- **GIVEN** `context7` connected on production and its tools `free`
- **WHEN** the owner asks Duq for the documentation of a library
- **THEN** the journal holds a call of `tools_call` that names a tool `context7_…` and its result, and the owner is
  shown no card

#### Scenario: Pipeline: A call reaches the tool with its arguments
- **GIVEN** the deferred tool `a_x`
- **WHEN** `tools_call` is called with `{"name":"a_x","arguments":{"q":1}}`, and with `{"name":"a_x"}`
- **THEN** `a_x` is called with `{"q":1}`, then with `{}`, and each result is the tool's own

#### Scenario: Pipeline: A call of a tool with consequences becomes its pending approval
- **GIVEN** the gate over a provider whose deferred tool `a_x` has consequences
- **WHEN** `tools_call` is called with `{"name":"a_x","arguments":{"q":1}}` in a turn
- **THEN** one pending approval is recorded, of the tool `a_x` with the arguments `{"q":1}`, and `a_x` has not run

#### Scenario: Pipeline: A name that is not found calls nothing
- **GIVEN** the tool `core` and the deferred tool `a_x`
- **WHEN** `tools_call` is called with the name `core`, and with `zzz`
- **THEN** the results are the errors `No tool core. Find tools with tools_search.` and
  `No tool zzz. Find tools with tools_search.`, and no tool has run

### Requirement: A connection is told without the tools' descriptions

The text of a connection SHALL be `<title> is connected as <name> with <n> tools: ` followed by the tools' names
separated by `, ` and a full stop, then the line of the tools left out when there is one, then
`Every tool asks the owner before it runs.`.

#### Scenario: Pipeline: The text of a connection names the tools on one line
- **GIVEN** a server titled `Srv` with the tools `a` and `b`, each with a description
- **WHEN** it is connected as `srv`
- **THEN** the text is `Srv is connected as srv with 2 tools: a, b.` and the line
  `Every tool asks the owner before it runs.`, and holds neither description
