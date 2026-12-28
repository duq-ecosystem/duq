## MODIFIED Requirements

### Requirement: The model finds a server's tools by a search
While a server is connected, the model SHALL be given `tool_search` without asking any server at list time. It SHALL accept an optional `server` argument; without it, every group is read side-by-side. It SHALL score tools (3 in name, 1 in description or argument name) and return at most `DUQ_TOOLS_SEARCH_LIMIT` records, `more`, non-empty `instructions` by server name, and `failed` (omitted when empty). If no group can be read, it SHALL return an error result.

#### Scenario: Duq finds a tool of a connected server and uses it
- **GIVEN** the production installation with a server of many tools connected
- **WHEN** the owner asks Duq in Telegram for something only that server's tools can answer
- **THEN** the model's replies in the journal hold a call of a discovery tool (`tool_search`, `tool_describe` or `tool_call`) that names a tool of that server and is answered without an error result, a call of `tool_call` of that tool, and the owner receives the answer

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
- **GIVEN** the group tools `a_note` ("Writes a page"), `a_page` ("Reads it") and `b_time` ("Tells the time"), and the limit 5
- **WHEN** `tool_search` is called with the query `Page`
- **THEN** the result holds `a_page`, then `a_note`, each with its description and its required arguments, and `"more":0`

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
- **THEN** the first result is `{"tools":[],"more":0}`, and the second is the error result `tool_search takes query: words of what the tool does.`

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

### Requirement: The model reads a found tool's definition

The model SHALL be given `tool_describe`, which takes the name of a tool `tool_search` finds and returns its whole description, its input schema, and its group's `instructions` when non-empty.

#### Scenario: Pipeline: A description is the kept definition
- **GIVEN** the deferred tool `a_x` with a description of 600 characters and a schema
- **WHEN** `tool_describe` is called with the name `a_x`
- **THEN** the result holds the whole description and the schema as they are kept
