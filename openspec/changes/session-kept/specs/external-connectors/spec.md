## ADDED Requirements

### Requirement: A connected server is spoken to in one kept session

Duq SHALL open one MCP session with a connected server at the first need of it and keep it in memory: the list of
its tools SHALL be read and every call made in it, with the identifier the server gave. A session SHALL be opened
anew only after it ended: the server answered 404 for its identifier or 401, or the SDK ended it. The request that
met the end SHALL be the server's failure and SHALL NOT be sent again. A removed connector's session and, when the
core stops, every session SHALL be closed.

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
- **WHEN** the provider lists its tools, `x` is called twice, and `connectors_list` is called
- **THEN** the server was opened one session, which is open

#### Scenario: Pipeline: A session the server ended is ended and its request is the server's failure
- **GIVEN** a session with a server that then answers every request with its identifier with 404, without a body
  and with a JSON-RPC error
- **WHEN** a tool is called in the session
- **THEN** the call is a failure that is no refusal, the session is ended, its close sends the server nothing, and
  a session opened then answers the call

#### Scenario: Pipeline: A session the server ended is opened anew at the next use
- **GIVEN** a connected connector whose tools the provider listed, and whose server then ended the session
- **WHEN** a tool of it is called twice and the provider lists its tools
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
- **GIVEN** a server of the revision 2026-07-28 that does not declare `tools.listChanged`, and a server of the SSE
  transport
- **WHEN** the client of `internal/connectors/mcp` reads the tools of each in a session, and a tool is added
- **THEN** the session's `Changed` is not closed, the session is not ended, and after `Close` the server holds no
  stream of the client

## MODIFIED Requirements

### Requirement: The list of a server's tools is held in memory

Duq SHALL read the list of a server's tools from the server whole, every page, in the server's session, and hold it
in memory. A list SHALL be held until the server says that it changed (`notifications/tools/list_changed`), its
session ends, its connector is removed or the core stops; a list that is not held SHALL be read when the tools of
its connector are next asked for. The tools of a server that fails its listing SHALL be absent until it answers,
and the tools of the other servers SHALL be given.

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
- **THEN** the list holds `x` and `y`, and the server was asked for its list twice, in the one session

#### Scenario: Pipeline: A server that does not answer its listing has no tools until it answers
- **GIVEN** the connected connectors `a`, whose server fails with `boom`, and `b`, whose server lists `x`
- **WHEN** the provider lists its tools, the server of `a` then lists `y`, and the provider lists its tools again
- **THEN** the first list holds `b_x` and no tool of `a` and returns no error, and the second holds `a_y` and `b_x`

#### Scenario: Pipeline: A connector that is not connected is not listed for the model
- **GIVEN** a kept connector that waits for a key, whose server lists `x` to anybody
- **WHEN** the provider lists its tools
- **THEN** the list holds no tool of it, and its server is asked nothing

## REMOVED Requirements

### Requirement: A listing hears the server

**Reason**: The server is heard in its one kept session, not in a session of each listing: `connectors.Listing` is
replaced by `connectors.Session`, and a session is no longer closed when its list was read.
**Migration**: `A connected server is spoken to in one kept session`.
