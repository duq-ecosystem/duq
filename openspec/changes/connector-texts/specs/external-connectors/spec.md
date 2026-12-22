## MODIFIED Requirements

### Requirement: The owner tells Duq how each tool runs

Every tool of a connected server SHALL start as `asks`: its call waits for the owner's confirmation. The model SHALL
be given `connectors_set_tools`, a tool with consequences that sets the tools it names, or every tool of the server
when it names none, to `asks`, `free` (runs at once) or `off` (not given to the model), and answers
`<title>: <n> tools set to <state>.`, with `1 tool` when it set one. The states SHALL survive a restart.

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
- **GIVEN** a connector `a` with the tools `x`, `y` and `z` in the state `asks`
- **WHEN** `connectors_set_tools` is called for `a` with the tools `x` and the state `off`, then with no tools and
  the state `free`
- **THEN** `x` is `off` after the first call, and all three are `free` after the second

#### Scenario: Pipeline: The number of the tools set is told with its noun
- **GIVEN** a connector `a` titled `A` with the tools `x`, `y` and `z`, and a connector `b` titled `B` with no tool
- **WHEN** `connectors_set_tools` is called for `a` with the tool `x` and the state `off`, for `a` with no tools
  and the state `free`, and for `b` with no tools and the state `free`
- **THEN** the texts are `A: 1 tool set to off.`, `A: 3 tools set to free.` and `B: 0 tools set to free.`

#### Scenario: Pipeline: An unknown connector, tool or state is named
- **GIVEN** a connector `a` titled `A` with the tool `x`
- **WHEN** `connectors_set_tools` is called for the connector `b`, for the tool `y` of `a`, and for `a` with the
  state `loud`, in turn
- **THEN** the texts are `No MCP server is connected as b.`, `A has no tool y.` and
  `There is no state loud: a state is asks, free or off.`, and no state is changed
