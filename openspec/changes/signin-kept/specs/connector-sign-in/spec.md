## ADDED Requirements

### Requirement: A sign-in that began is kept by the store of connectors

Before it gives a link, the core SHALL keep in the store of connectors that a sign-in to the connector began, and
SHALL keep a connector that was not kept, not connected, by the same write. The link SHALL be given only after the
write. A write that fails SHALL end the sign-in as the error of the request that began it: no link, no notice,
nothing kept.

#### Scenario: Pipeline: A sign-in that began is kept when its link is given
- **GIVEN** a server that answers 401 and is not kept, and a hub whose answer to the wait is held back by the test
- **WHEN** the server is connected
- **THEN** no connector is kept while the answer is held, and once the link is given the store holds the connector,
  not connected, with its sign-in begun

#### Scenario: Pipeline: A store that cannot keep that a sign-in began gives no link
- **GIVEN** a server that answers 401 and is not kept, and a store of connectors whose writes fail
- **WHEN** the server is connected
- **THEN** the connection returns the store's error and no link, no notice is given, no connector is kept, and the
  wait at the return has ended

### Requirement: The outcome of a sign-in is written once

The outcome of a sign-in whose link was given SHALL be written once: the server's tools, the connection and the end
of the sign-in as one change when it connected the server, and the end of the sign-in alone when it signed in to a
connected server again, failed, or was not finished in time. Nothing in the memory of the core SHALL say that a
sign-in began or how it ended: the core holds only the open exchange with the server and the hub.

#### Scenario: Pipeline: A sign-in that connected the server is ended with its tools
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the return hands its `state` a code the authorization server accepts
- **THEN** the store holds the connector connected, with the server's tools, and its sign-in is not begun

#### Scenario: Pipeline: A sign-in that failed after its link is ended alone
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the return hands its `state` the error `access_denied`
- **THEN** the store holds the connector, not connected, without tools, and its sign-in is not begun

#### Scenario: Pipeline: A sign-in again is kept on the connected connector
- **GIVEN** a connected server that answers 401 to a call
- **WHEN** one of its tools is called, and the return then hands the `state` of the link a code
- **THEN** after the call the store holds the connector connected, with its tools and their states, and its sign-in
  begun; after the code its sign-in is not begun

### Requirement: A sign-in the core's end cut short is ended when the core starts

A sign-in whose link was given and which the core's end cut short, a stop or a kill, SHALL be ended when the core
next starts: for every connector whose sign-in the store holds as begun, the core SHALL keep that it ended and give
the notice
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
  language, that says the link is no longer good, and `/connectors` shows the server with `waits for a sign-in`

#### Scenario: Pipeline: A sign-in left begun is ended and told when the core starts
- **GIVEN** a store that holds the connector `srv`, titled `Srv`, not connected, with its sign-in begun, the
  connected connector `old` with its sign-in begun, and the connector `key` whose sign-in is not begun
- **WHEN** the manager is started
- **THEN** the notices are
  `"Title of old" was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good.`
  and the same for `"Srv"`, and no other
- **AND** the store holds `srv` not connected and `old` connected with its tools, the sign-in of neither begun, and
  a second start gives no notice

#### Scenario: Pipeline: The core's stop leaves a sign-in begun and tells nothing
- **GIVEN** a sign-in under way at a connection, whose link was given
- **WHEN** the context of the core's run ends
- **THEN** no notice is given, the wait at the return has ended, and the store holds the connector, not connected,
  with its sign-in begun

#### Scenario: Pipeline: A sign-in the core's stop ends before its link gives no notice
- **GIVEN** a server that answers 401 and then nothing
- **WHEN** it is connected, and the context of the core's run ends before `DUQ_CONNECTORS_TIMEOUT` passes
- **THEN** the connection is answered `<title> did not sign in: its sign-in was stopped`, no notice is given, and no
  connector is kept

## MODIFIED Requirements

### Requirement: What connector-sign-in stores

The capability SHALL keep one secret per signed-in connector, `oauth/<name>`: the JSON object with `client_id`,
`client_secret`, `token_url`, `auth_style` and `token`, the token of `golang.org/x/oauth2` with its
`access_token`, `token_type`, `refresh_token` and `expiry`. It has no table: that a sign-in began is the column
`connectors.signing_in`. The link is not stored: a restart ends the sign-in.

#### Scenario: Pipeline: A finished sign-in is one secret under the connector's name
- **GIVEN** a sign-in under way for the connector `srv`
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the store of secrets holds `oauth/srv`, the grant the client of the servers gave to be kept, in the form
  `A kept sign-in keeps its form` of `architecture` fixes, and no other secret is written

### Requirement: A store that fails in a sign-in is told as Duq's failure

When Duq's own store fails in a sign-in whose link the owner was given, the notice SHALL be
`Duq failed while signing in to "<title>": <cause>`, and Duq SHALL keep the connector, its tools and its secrets as
they are. When no link was given yet, the failure SHALL be the error of the request that began the sign-in, and a
connector that was not kept SHALL stay not kept. Neither SHALL be told as `<title> did not sign in`.

#### Scenario: Pipeline: A store that fails at the end of a sign-in keeps the connector and its grant
- **GIVEN** a sign-in under way at a connection, whose link the owner was given, and a store of connectors that
  fails to keep the tools
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the notice is `Duq failed while signing in to "<title>": <cause>`, and the connector is kept, not
  connected, with the secret `oauth/<name>`

#### Scenario: Pipeline: A store that fails before a sign-in's link is the request's error
- **GIVEN** a server that answers 401 and is not kept, and a store of secrets whose reads fail once the sign-in began
- **WHEN** it is connected
- **THEN** the connection returns the store's error, no notice is given, and no connector is kept

### Requirement: The end of a sign-in is told as what happened

A sign-in SHALL be told as `its sign-in did not start in time` only when it failed without a link within
`DUQ_CONNECTORS_TIMEOUT`; the two bounds of a sign-in cover what is asked of the server, and what Duq keeps after
it runs outside them. A sign-in stopped before its link — by the removal of its connector, by a connection of it
that failed, or by the core's stop — SHALL answer the request that waits for it
`<title> did not sign in: its sign-in was stopped`, never an empty text.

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

### Requirement: A notice is given past the core's stop

What follows an exchange of a sign-in that succeeded — the write of its outcome and its notice — and the notice of
every other end of a sign-in SHALL run in a context the core's stop does not end, so that a sign-in whose grant was
kept is connected and told even when the core stops meanwhile. A removal of the connector SHALL wait for it.

#### Scenario: Pipeline: A sign-in that ends as the core stops is still notified
- **GIVEN** a sign-in under way whose link was given, and a function of notices that stops the core when it is called
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the context the notice is given in has not ended

#### Scenario: Pipeline: A sign-in that succeeded as the core stopped is kept and told
- **GIVEN** a sign-in under way whose link was given, to a server whose sign-in, once it has the authorization,
  returns its tools only after the context of the core's run has ended
- **WHEN** the return hands its `state` a code, the core's run ends, and the server's sign-in returns
- **THEN** the notice is the text of the connection, and the store holds the connector connected, with the server's
  tools, its sign-in not begun

### Requirement: The sign-ins under way are held by the manager alone

`manager.SignIns` SHALL hold the exchanges of the sign-ins under way in this process, by connector, and nothing that
outlives it: it is built with the context of the core's run alone. The manager SHALL hold the hub's address, the
time before a link, the time of a sign-in, the return of a sign-in (`connectors.Return`) and the function that gives
the core a notice, given to `manager.New`, and SHALL offer `Start`, called once before the core serves. No table of
states SHALL be kept in the core.

#### Scenario: Pipeline: A removed connector ends its wait
- **GIVEN** a sign-in under way for the connector `srv`, waiting at a return in memory for the `state` `s1`
- **WHEN** `srv` is removed
- **THEN** the wait for `s1` has ended, and handing `s1` an authorization reports it unknown

### Requirement: The port connectors.Return

`connectors.Return` SHALL have one method, `Await(ctx, state, ready)`: it holds a wait for `state` where the browser
returns, calls `ready` once the wait is held, and returns what the authorization server sent, as an `Authorization`
or a `RefusalError`. When `ready` returns an error, `Await` SHALL end the wait and return that error as it is. Its
own failures SHALL carry `connectors.ErrReturn`; the end of `ctx` SHALL return the context's error.

#### Scenario: Pipeline: A wait ended by its context returns the context's error
- **GIVEN** a client of the hub whose wait was answered 200
- **WHEN** the context of `Await` ends before the body
- **THEN** `Await` returns the context's error, for which `errors.Is` does not find `connectors.ErrReturn`

#### Scenario: Pipeline: An outcome longer than the bound is a failure of the return
- **GIVEN** `DUQ_CONNECTORS_BODY_LIMIT=64` and a wait whose body is an object of 100 bytes
- **WHEN** `Await` reads it
- **THEN** it returns an error that carries `connectors.ErrReturn`, and `ready` was called once

#### Scenario: Pipeline: A wait whose ready fails ends with its error
- **GIVEN** a client of the hub whose wait is answered 200, and a `ready` that returns the error `boom`
- **WHEN** `Await` is called
- **THEN** it returns an error for which `errors.Is` finds `boom` and does not find `connectors.ErrReturn`, without
  reading an outcome

## REMOVED Requirements

### Requirement: A sign-in the core's stop ends is told

**Reason**: The notice was given while the core stopped, from the memory of the process, and a core that was killed
told nothing. That a sign-in began is now kept by the store, and the core that starts next ends it.
**Migration**: `A sign-in the core's end cut short is ended when the core starts`.
