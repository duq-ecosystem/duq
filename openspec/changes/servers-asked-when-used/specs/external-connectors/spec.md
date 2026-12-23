## MODIFIED Requirements

### Requirement: The list of a server's tools is held in memory
Duq SHALL read a server's tools whole in its session when used, and hold them in memory while list changes can be
heard (`Changed() != nil`) until `notifications/tools/list_changed`, session end, removal, or stop. When `Changed()`
is `nil`, each read SHALL ask the server again, while the last read list stays in memory for name lookups. `connectors_list`
SHALL read connected servers side-by-side.

#### Scenario: A server's tools are read again after a restart
- **GIVEN** `context7` connected on production, one of its tools set to `free`
- **WHEN** the stack is started again, and the owner asks Duq for the documentation of a library
- **THEN** the model's reply in the journal holds a call of `tool_call` that names a tool `context7_…` and its
  result, and `/connectors` lists the tools of `context7`, that one `free`

#### Scenario: Pipeline: A held list is not read again
- **GIVEN** a connected connector whose server lists `x` and whose changes are heard
- **WHEN** its group is read twice and `x` is called
- **THEN** the server was asked for its list once

#### Scenario: Pipeline: A server that says its list changed is read again
- **GIVEN** a connected connector whose server lists `x` and whose changes are heard
- **WHEN** the server lists `x` and `y`, says its list changed, and its group is read again
- **THEN** the list holds `x` and `y`, and the server was asked for its list twice, in the one session

#### Scenario: Pipeline: A server whose changes cannot be heard is read each time
- **GIVEN** a connected connector whose session returns `nil` from `Changed()`
- **WHEN** its group is read twice after the server adds a tool `y`
- **THEN** the server was asked for its list twice, and the second read holds `y`

#### Scenario: Pipeline: A server that does not answer its listing has no tools until it answers
- **GIVEN** the connected connectors `a`, whose server fails with `boom`, and `b`, whose server lists `x`
- **WHEN** `a` and `b` are read, `a` then lists `y`, and `a` is read again
- **THEN** the first read of `a` returns a refusal and `b` returns `b_x`, and the second read of `a` returns `a_y`

#### Scenario: Pipeline: A connector that is not connected is not listed for the model
- **GIVEN** a kept connector that waits for a key, whose server lists `x` to anybody
- **WHEN** the groups are listed
- **THEN** no group is returned for it, and its server is asked nothing

### Requirement: A tool Duq cannot offer is named with why
Duq SHALL NOT offer a tool whose model name is longer than 64 characters or equals an earlier one's, whose name holds
a NUL character, or whose input schema does not pass `toolschema.Read` (a resolving JSON object). One function SHALL
choose, wherever the list is read. The text of a connection and `connectors_list` SHALL name every such tool with why.

#### Scenario: The owner is told which tools of a server Duq does not offer
- **GIVEN** the production installation and a server one of whose tools has a name for the model longer than 64
  characters
- **WHEN** the owner connects it, and sends `/connectors`
- **THEN** the answer of the connection has the line `Not offered: ` with the tool's name and
  `(its name for the model is longer than 64 characters)`, and the list has under the connector the line
  `  <tool>: not offered, its name for the model is longer than 64 characters`

#### Scenario: Pipeline: The tools Duq offers of a list are chosen once
- **GIVEN** a server that lists `a.b`, `a_b`, a tool `nul` followed by a NUL character, a tool `broken` whose input
  schema is `{"type":"object","properties":[]}`, and a tool `bool` whose input schema is `true`
- **WHEN** it is connected and `connectors_list` is called
- **THEN** only `a.b` is offered, and both `broken` and `bool` are left out with
  `its input schema is not one Duq reads`

### Requirement: A connected server is spoken to in one kept session
Duq SHALL open one MCP session per connected server at first use and keep it in memory until it ends (404, 401, or
SDK end), the connector is removed, or the core stops. `Session.Changed()` SHALL return `nil` when the server does
not declare `tools.listChanged` or speaks streamable HTTP older than `2026-07-28`.

#### Scenario: A server keeps what a call told it for the next call
- **GIVEN** a server connected on production that gives its sessions an identifier and keeps for a session what a
  call told it
- **WHEN** the owner asks Duq for something that calls a tool of it, and then for something whose call needs what
  the first left
- **THEN** the second call's result in the journal holds what the first call left

#### Scenario: Pipeline: A server keeps between two calls of a session what the first told it
- **GIVEN** a server of the streamable HTTP transport that counts the calls of a session, and a session the client
  of `internal/connectors/mcp` opened with it
- **WHEN** the tools are read and the tool is called twice in the session
- **THEN** the calls answer `1` and `2`, and every request after the opening carries the one identifier the server
  gave

#### Scenario: Pipeline: Every request to a server is of its one session
- **GIVEN** a connected connector whose server lists `x`
- **WHEN** its tools are read, `x` is called twice, and `connectors_list` is called
- **THEN** the server was opened one session, which is open

#### Scenario: Pipeline: A session the server ended is ended and its request is the server's failure
- **GIVEN** a session with a server that then answers every request with its identifier with 404, without a body
  and with a JSON-RPC error
- **WHEN** a tool is called in the session
- **THEN** the call is a failure that is no refusal, the session is ended, its close sends the server nothing, and
  a session opened then answers the call

#### Scenario: Pipeline: A session the server ended is opened anew at the next use
- **GIVEN** a connected connector whose tools were read, and whose server then ended the session
- **WHEN** a tool of it is called twice and its tools are read
- **THEN** both calls return the server's result, two sessions were opened of which the second is open, and the
  list was read in each

#### Scenario: Pipeline: A session the server refused Duq in is ended
- **GIVEN** a session with a server that then answers 401
- **WHEN** a tool is called in the session
- **THEN** the call is a refusal, and the session is ended

#### Scenario: Pipeline: A session renews its sign-in after the request that opened it ended
- **GIVEN** a session opened with a kept sign-in whose token is valid for a minute
- **WHEN** a tool is called in it an hour later, with a token endpoint that answers and with one that cannot be
  reached
- **THEN** the first call returns the server's result with the token renewed once, and the second is a failure that
  is no refusal

#### Scenario: Pipeline: The client hears a server say that its list changed
- **GIVEN** a server of the test that speaks the revision 2026-07-28 and declares `tools.listChanged`, and its
  tools read in a session of the client of `internal/connectors/mcp`
- **WHEN** a tool is added to the server
- **THEN** the session's `Changed` taken before the reading is closed, the list read again in the session holds
  both tools and stands, and after `Close` the server holds no stream of the client

#### Scenario: Pipeline: A server that cannot say its list changed is not listened to
- **GIVEN** a server of the revision 2026-07-28 that does not declare `tools.listChanged`, and a streamable HTTP
  server of an older revision
- **WHEN** the client of `internal/connectors/mcp` opens a session with each
- **THEN** `Changed()` is `nil` for both, the session is not ended, and after `Close` the server holds no stream
  of the client
