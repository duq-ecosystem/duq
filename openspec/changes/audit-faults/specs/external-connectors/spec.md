## ADDED Requirements

### Requirement: A connector removed while it is used is told as not connected

When a connector is removed while an action on it is under way, the action SHALL answer
`No MCP server is connected as <name>.` and keep nothing. A list of the connectors and the tools given to the model
SHALL leave out a connector removed while they are read. A removal of a connector removed meanwhile SHALL answer as a
removal. A call of a tool whose sign-in is removed while the call renews it SHALL be the call's failure. None of these
SHALL be an error of the core.

#### Scenario: Pipeline: A connector removed during its refresh is told as not connected
- **GIVEN** a connected connector `srv` whose server has not yet answered a refresh
- **WHEN** `srv` is removed, and the server then answers
- **THEN** the refresh answers `No MCP server is connected as srv.` without an error, and `srv` is not kept

#### Scenario: Pipeline: A connector removed during its connection is told as not connected
- **GIVEN** a connector `srv` kept and not connected, whose server has not yet answered the connection
- **WHEN** `srv` is removed, and the server then answers
- **THEN** the connection answers `No MCP server is connected as srv.` without an error, and `srv` is not kept

#### Scenario: Pipeline: A connector removed while the lists are read is left out
- **GIVEN** the connected connectors `one` and `two`, and a store that removes `one` once the connectors were listed
- **WHEN** `/connectors` is answered, or the tools are given to the model
- **THEN** there is no error, and `two` alone is named
- **AND** when `one` was the only connector, `/connectors` is answered `No MCP server is connected.`

#### Scenario: Pipeline: A connector removed before its tools are set is told as not connected
- **GIVEN** a connected connector `srv`, and a store that removes it once it was read
- **WHEN** its tools are set to `free`, or the card of `connectors_set_tools` is made for it
- **THEN** the answer is `No MCP server is connected as srv.` without an error

#### Scenario: Pipeline: A connector removed twice at once is removed
- **GIVEN** a connected connector `srv` titled `Srv`, and a store that removes it once it was read
- **WHEN** `srv` is removed
- **THEN** the answer is `Srv is removed.` without an error

#### Scenario: Pipeline: A sign-in removed before a call renews it is the call's failure
- **GIVEN** a connected connector `srv` with a kept sign-in, and a server whose call renews the grant after the
  sign-in was removed
- **WHEN** its tool is called
- **THEN** the call returns an error result that begins with `<title> did not answer: `, and no error
