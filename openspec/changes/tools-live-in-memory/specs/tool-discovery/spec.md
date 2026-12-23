## MODIFIED Requirements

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
