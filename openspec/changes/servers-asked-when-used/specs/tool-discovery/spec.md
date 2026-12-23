## MODIFIED Requirements

### Requirement: The model finds a server's tools by a search
While a server is connected, the model SHALL be given `tool_search` without asking any server at list time. It SHALL
accept an optional `server` argument; without it, every group is read side-by-side. It SHALL score tools (3 in name,
1 in description or argument name), return at most `DUQ_TOOLS_SEARCH_LIMIT` records, `more`, and `failed` (omitted
when empty). If no group can be read, it SHALL return an error result.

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

### Requirement: The model is told what there is to search
The description of `tool_search` SHALL list every connected server: `<group>: <names>` when its tools are held, and
`<group>: not read yet, a search reads it` when not. When those lines exceed `DUQ_TOOLS_LISTING_LIMIT` bytes, held
groups SHALL show `<n> tools` (`1 tool` for one) instead.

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
