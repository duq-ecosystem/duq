## MODIFIED Requirements

### Requirement: The sign-in of the port connectors.Servers

`Servers.SignIn` SHALL sign in to a server whose `OAuth` has no grant: it gives `fetch` the link and its `state`,
keeps the grant by `OAuth.Grants.Keep`, and returns the server's tools, bounded by its context alone. An error of
`fetch` SHALL be the sign-in's error, but a `connectors.RefusalError`, which SHALL be the cause of its failure. Over
`sse` it SHALL return a failure whose cause is `ErrNoSignIn`, before any request.

#### Scenario: Pipeline: A sign-in is not bounded by the time of a call
- **GIVEN** a client of the servers with the timeout of 30 seconds
- **WHEN** `fetch` returns the authorization after 60 seconds on the test's clock
- **THEN** `SignIn` returns the server's tools

#### Scenario: Pipeline: A fetch that fails ends the sign-in with its error
- **WHEN** `fetch` returns an error
- **THEN** `SignIn` returns no failure and an error for which `errors.Is` finds it, and no grant is kept

#### Scenario: Pipeline: A refusal the fetch returns is the cause of the sign-in's failure
- **WHEN** `fetch` returns the `connectors.RefusalError` of the code `access_denied`
- **THEN** `SignIn` returns no error and a failure whose cause is that `RefusalError`, and no grant is kept

#### Scenario: Pipeline: A sign-in over SSE is refused before any request
- **WHEN** `SignIn` is called for a server of the transport `sse`
- **THEN** it returns a failure whose cause is `ErrNoSignIn`, whose text is
  `the transport of the server is not one Duq signs in over`, and the server is asked nothing

### Requirement: The end of a sign-in reaches Duq as an input

The end of a sign-in whose link the owner was given SHALL be given to the core as one notice (`input-types`), an
input the model answers in the owner's conversation, and the core SHALL send the owner no text of its own about it.
A notice the journal does not take SHALL end the core with the journal's error, as every other append it refuses
does: the outcome is written before its notice.

#### Scenario: Duq tells its owner in its own words that a service refused the sign-in
- **GIVEN** the production installation with its public address
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, opens the link and
  declines the access on the service's page
- **THEN** the owner receives in Telegram one message written by Duq, in the owner's language, that says the
  service refused the sign-in and why, and no message that begins with `<title> did not sign in`
- **AND** the journal holds an `input.received` of the kind `notice` whose text holds `access_denied`, and the
  message the owner received is the `model.replied` of its turn

#### Scenario: Duq tells its owner that a link nobody used is no longer good
- **GIVEN** the production installation with its public address
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, and does not open
  the link for `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds
- **THEN** the owner receives in Telegram one message written by Duq, in the owner's language, that says the link
  is no longer good, and when the owner then asks Duq for the link again, Duq gives a new one

#### Scenario: Pipeline: The end of a sign-in with a link is given as one notice and sent to nobody
- **GIVEN** a manager whose notices are recorded, and a sign-in under way whose link was given
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** one notice is recorded, the text of the connection, and the manager has no other way to reach the owner

#### Scenario: Pipeline: The request that began a sign-in is answered with the link and nothing later
- **GIVEN** a server that answers 401, and a manager whose notices are recorded
- **WHEN** it is connected through the tool `connectors_connect`, and the sign-in then ends
- **THEN** the result of the tool is `<title> asks for a sign-in. The owner opens: <URL>`, returned before the
  sign-in ended, and the end is the one recorded notice

#### Scenario: Pipeline: A sign-in that ends before its link gives no notice
- **GIVEN** a server that answers 401 and has no resource metadata, and a manager whose notices are recorded
- **WHEN** it is connected
- **THEN** the text of the connection begins with `<title> did not sign in: `, and no notice is recorded

#### Scenario: Pipeline: A notice the journal does not take ends the core
- **GIVEN** a core whose store holds a connector with the link of a sign-in, and whose journal refuses the append of
  a notice with `boom`
- **WHEN** the core is started
- **THEN** it ends with the status 1 and one line of its standard error that holds `boom`

### Requirement: The authorization server's error reaches the model whole

An error of the authorization server, of the callback's query or of the token endpoint, SHALL end the sign-in as a
failure whose cause is `connectors.RefusalError` with its code and description, neither replaced nor left out, and
the notice SHALL be
`"<title>" did not sign in: the authorization server refused with the error "<code>" and the description
"<description>"`; without a description, the text ends after the quoted code.

#### Scenario: Pipeline: A code of the callback that RFC 6749 does not name is given as it was sent
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** `GET /oauth/callback` is called with its `state`, `error=invalid_grant` and
  `error_description=Invalid code: this code has already been used`
- **THEN** the notice is `"<title>" did not sign in: the authorization server refused with the error
  "invalid_grant" and the description "Invalid code: this code has already been used"`

#### Scenario: Pipeline: A refusal of the token endpoint is given with its code and description
- **GIVEN** a sign-in under way whose link was given, to a server whose sign-in ends, once it has the
  authorization, with a failure whose cause is the `connectors.RefusalError` of the code `invalid_grant` and the
  description `Invalid code: this code has already been used`
- **WHEN** the callback comes with its `state` and a code
- **THEN** the notice is the same text as for that error of the callback

#### Scenario: Pipeline: A refusal without a description ends after its code
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** `GET /oauth/callback` is called with its `state` and `error=access_denied`
- **THEN** the notice is `"<title>" did not sign in: the authorization server refused with the error
  "access_denied"`

#### Scenario: Pipeline: A line break in a description stays inside its quotes
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the callback comes with its `state`, `error=x` and a description of two lines
- **THEN** the notice is one line, and the line break is the two characters `\n` inside the quoted description

#### Scenario: Pipeline: A token endpoint that names an error ends the sign-in as a refusal
- **GIVEN** a token endpoint that answers 400 with `{"error":"invalid_grant","error_description":"used"}`
- **WHEN** `fetch` returns an authorization
- **THEN** `SignIn` returns no error and a failure whose cause is a `connectors.RefusalError` with the code

### Requirement: The libraries of connector-sign-in

The authorization of the MCP specification — the server's and the authorization server's metadata, PKCE, the
Client ID Metadata Document, the dynamic registration — SHALL be done by `auth.AuthorizationCodeHandler` of
`github.com/modelcontextprotocol/go-sdk`, and a token and its renewal by `golang.org/x/oauth2`. Written by hand are
only the table of the sign-ins under way, which the SDK leaves to its caller, and the wait at the hub.

#### Scenario: Pipeline: A refused renewal is unauthorized
- **GIVEN** a kept grant whose token has expired, and a token endpoint that answers `invalid_grant`
- **WHEN** the client of the servers calls a tool
- **THEN** the call returns a failure of the kind `Refused`

#### Scenario: Pipeline: An unreachable token endpoint is not unauthorized
- **GIVEN** a kept grant whose token has expired, and a token endpoint that cannot be reached
- **WHEN** the client of the servers calls a tool
- **THEN** the call returns a failure of the kind `Unreachable` and no error

### Requirement: The end of a sign-in is told as what happened

A sign-in SHALL be told as `its sign-in did not start in time` only when it failed without a link within
`DUQ_CONNECTORS_TIMEOUT`; what Duq keeps after it runs outside its bounds. A sign-in stopped before its link, by the
removal of its connector or by the core's stop, SHALL answer the request that waits for it `<title> did not sign in:
its sign-in was stopped`. A connection that fails SHALL NOT stop a sign-in under way.

#### Scenario: Pipeline: A sign-in that ends well is told as the connection whatever its start took
- **GIVEN** a server that answers 401 and whose sign-in returns its tools without a link, and a store that keeps
  the tools only after `DUQ_CONNECTORS_TIMEOUT` has passed on the test's clock
- **WHEN** it is connected
- **THEN** the text is the text of the connection, and the connector is connected with the server's tools

#### Scenario: Pipeline: A sign-in stopped before its link answers the request that began it
- **GIVEN** a connector kept and not connected, whose server answers 401 and then nothing
- **WHEN** it is connected again, and the connector is removed before `DUQ_CONNECTORS_TIMEOUT` passes
- **THEN** the connection is answered `<title> did not sign in: its sign-in was stopped`, and the owner is told
  nothing else of the sign-in

### Requirement: A sign-in and its wait end in a bounded time

A sign-in under way SHALL end `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds after it started, and when the core stops; its
wait at the hub ends with it, since the wait is one request in the sign-in's context. A connector whose sign-in
ended without connecting it waits for no sign-in: its link is no longer kept.

#### Scenario: Pipeline: A sign-in nobody finished is told
- **GIVEN** a sign-in under way at a connection
- **WHEN** `DUQ_CONNECTORS_SIGNIN_TIMEOUT` seconds pass without an outcome
- **THEN** the notice is
  `"<title>" was not signed in to: the sign-in was not finished in time, and its link is no longer good.`
- **AND** the connector is kept, not connected, `/connectors` shows it with `not connected`, and its wait has ended

#### Scenario: Pipeline: A refusal of the service is told
- **GIVEN** a sign-in under way at a connection, waiting at a return in memory
- **WHEN** the return hands its `state` the error `access_denied`
- **THEN** the notice is `"<title>" did not sign in: the authorization server refused with the error
  "access_denied"`

### Requirement: A sign-in the core's end cut short is ended when the core starts

A sign-in whose link was given and which the core's end cut short, a stop or a kill, SHALL be ended when the core
next starts: for every connector the store holds a link of a sign-in for, the core SHALL keep that there is none and
give the notice
`"<title>" was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good.`.
A core that stops SHALL write and tell nothing of a sign-in under way, and a sign-in stopped before its link SHALL
give no notice.

#### Scenario: Duq tells its owner that a restart ended a sign-in
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, does not open the
  link, and `docker compose restart duq` is run
- **THEN** once the core is healthy the owner receives in Telegram one message written by Duq, in the owner's
  language, that says the link is no longer good
- **AND** when the owner then asks Duq for the link again, Duq gives a link whose `state` is not the first one's, and
  signing in through it connects the server

#### Scenario: Duq tells its owner that a kill ended a sign-in
- **GIVEN** the production installation
- **WHEN** the owner asks Duq to connect an MCP server that asks for OAuth, approves the card, does not open the
  link, and the core's container is killed (`docker kill`) and started again
- **THEN** once the core is healthy the owner receives in Telegram one message written by Duq, in the owner's
  language, that says the link is no longer good, and `/connectors` shows the server with `not connected`

#### Scenario: Pipeline: A sign-in left begun is ended and told when the core starts
- **GIVEN** a store that holds the connector `srv`, titled `Srv`, not connected, with the link of a sign-in, the
  connected connector `old` with one, and the connector `key` with none
- **WHEN** the manager is started
- **THEN** the notices are
  `"Title of old" was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good.`
  and the same for `"Srv"`, and no other
- **AND** the store holds `srv` not connected and `old` connected with its tools, neither with a link, and a second
  start gives no notice

#### Scenario: Pipeline: The core's stop leaves a sign-in begun and tells nothing
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the context of the core's run ends
- **THEN** no notice is given, the wait at the return has ended, and the store holds the connector, not connected,
  with the link of its sign-in

#### Scenario: Pipeline: A sign-in the core's stop ends before its link gives no notice
- **GIVEN** a server that answers 401 and then nothing
- **WHEN** it is connected, and the context of the core's run ends before `DUQ_CONNECTORS_TIMEOUT` passes
- **THEN** the connection is answered `<title> did not sign in: its sign-in was stopped`, no notice is given, and no
  connector is kept
