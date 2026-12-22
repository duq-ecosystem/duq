## ADDED Requirements

### Requirement: A store that fails in a sign-in is told as Duq's failure

When Duq's own store fails in a sign-in whose link the owner was given, Duq SHALL tell the owner
`Duq failed while signing in to <title>: <cause>` in the default channel and SHALL keep the connector, its tools
and its secrets as they are. When no link was given yet, the failure SHALL be the error of the request that began
the sign-in. Neither SHALL be told as `<title> did not sign in`.

#### Scenario: Pipeline: A store that fails at the end of a sign-in keeps the connector and its grant
- **GIVEN** a sign-in under way at a connection, whose link the owner was given, and a store of connectors that
  fails to keep the tools
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the owner is sent `Duq failed while signing in to <title>: <cause>`, and the connector is kept, not
  connected, with the secret `oauth/<name>`

#### Scenario: Pipeline: A store that fails before a sign-in's link is the request's error
- **GIVEN** a server that answers 401, and a store of secrets whose reads fail once the sign-in began
- **WHEN** it is connected
- **THEN** the connection returns the store's error, the owner is sent nothing, and the connector is still kept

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
- **GIVEN** a server that answers 401 and then nothing
- **WHEN** it is connected, and its connector is removed before `DUQ_CONNECTORS_TIMEOUT` passes
- **THEN** the connection is answered `<title> did not sign in: its sign-in was stopped`, and the owner is told
  nothing else of the sign-in

## MODIFIED Requirements

### Requirement: The port connectors.Grants

`connectors.Grants` SHALL keep the grant of one server, an opaque JSON object, by two methods. `Keep` keeps the
grant the authorization server gave. `Renew` gives `renew` the grant kept last and keeps what it returns, one
renewal at a time; it returns the error of `renew` and keeps nothing then. An error of the store SHALL stay in the
chain of the error either method returns. The manager implements it over the store of secrets; the client of the
servers alone reads the object.

#### Scenario: Pipeline: A renewal is given the grant kept last and keeps what it returns
- **GIVEN** the secret `oauth/srv` holding the grant `{"n":1}`
- **WHEN** `Renew` is called with a function that returns `{"n":2}`
- **THEN** the function is given `{"n":1}`, and the secret holds `{"n":2}`

#### Scenario: Pipeline: Two renewals of one server run one at a time
- **GIVEN** the secret `oauth/srv` holding `{"token":"t1"}`, and a renewal under way that will keep `{"token":"t2"}`
- **WHEN** a second renewal of the same server is begun before the first ends
- **THEN** the second is given `{"token":"t2"}`, what the first kept
