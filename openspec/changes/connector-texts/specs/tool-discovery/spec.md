## MODIFIED Requirements

### Requirement: A connection is told without the tools' descriptions

The text of a connection SHALL be `<title> is connected as <name> with <n> tools: `, with `1 tool` for one, followed
by the tools' names separated by `, ` and a full stop, then the line of the tools left out when there is one, then
`Every tool asks the owner before it runs.`.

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

### Requirement: The model is told what there is to search

The description of `tool_search` SHALL list every connected server with the names of its tools that are not `off`.
When that list is longer than `DUQ_TOOLS_LISTING_LIMIT` bytes it SHALL give the number of tools of each server
instead, as `<n> tools`, and `1 tool` for one.

#### Scenario: Pipeline: The description lists the servers with their tools
- **GIVEN** the deferred tools `a_x`, `a_y` and `b_z` of the groups `a` and `b`, and a listing limit of 4096
- **WHEN** the tools are listed
- **THEN** the description of `tool_search` ends with the lines `a: a_x, a_y` and `b: b_z`

#### Scenario: Pipeline: A long list becomes the numbers of tools
- **GIVEN** the same tools and a listing limit of 10
- **WHEN** the tools are listed
- **THEN** the description of `tool_search` ends with the lines `a: 2 tools` and `b: 1 tool`
