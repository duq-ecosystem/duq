## ADDED Requirements

### Requirement: A connector's headers go to its own origin only

The headers of a connector, its key among them, SHALL be sent only in a request to the scheme and host of the
connector's address. A request a session would make to another origin, such as the `endpoint` an SSE server names,
SHALL NOT be made: the session fails with `the server sent Duq to another address: <host>`, told as any failure of
the server is.

#### Scenario: Pipeline: An SSE server that names an endpoint at another origin is not followed
- **GIVEN** a connector over `sse` at `https://srv.test/sse` with the kept header `X-Key`, whose server names the
  endpoint `https://other.test/messages`
- **WHEN** its tools are read
- **THEN** `other.test` receives no request, and the error says
  `the server sent Duq to another address: other.test`

#### Scenario: Pipeline: An SSE server that names an endpoint of its own origin is sent the key
- **GIVEN** a connector over `sse` at `https://srv.test/sse` with the kept header `X-Key`, whose server names the
  endpoint `/messages?sessionid=1`
- **WHEN** its tools are read
- **THEN** the request to `https://srv.test/messages?sessionid=1` carries `X-Key`, and the tools are returned

## MODIFIED Requirements

### Requirement: A sign-in ends cleanly

Dropping a connector — its removal, or a connection of it that failed — SHALL first end its sign-in under way and
wait for that end, then delete its secrets in the one place a renewal takes, so that no grant is kept for a
connector that is not kept. Only the authorization server's `invalid_grant` SHALL be told as a sign-in that ended.
Renewals SHALL be made one at a time. The callback SHALL tell the owner only an error code of RFC 6749.

#### Scenario: Pipeline: A removed connector keeps no token
- **GIVEN** a sign-in under way for `srv`
- **WHEN** `srv` is removed, and the callback then comes with a good code
- **THEN** the callback is refused as of no sign-in under way, and no secret `oauth/srv` is kept

#### Scenario: Pipeline: A connection that fails again ends the sign-in under way
- **GIVEN** a connector `srv` kept and not connected, with a sign-in under way whose link the owner was given, and
  its server now failing with `boom`
- **WHEN** `srv` is connected again, and the callback then comes with a good code
- **THEN** the text begins with `<title> did not connect: `, the callback is refused as of no sign-in under way,
  and neither the connector `srv` nor the secret `oauth/srv` is kept

#### Scenario: Pipeline: A renewal under way at a removal keeps no grant
- **GIVEN** a connector `srv` with the secret `oauth/srv`, and a renewal of its grant under way
- **WHEN** `srv` is removed before the renewal ends, and the renewal then ends
- **THEN** the removal returns after the renewal, and the store of secrets has no `oauth/srv`

#### Scenario: Pipeline: A failing token endpoint is not a sign-out
- **GIVEN** a signed-in connector whose token endpoint answers 503
- **WHEN** a tool is called
- **THEN** the result is the call's error, and no sign-in is started

#### Scenario: Pipeline: Two calls renew once
- **GIVEN** a signed-in connector whose token has expired and whose refresh token is good once
- **WHEN** two tools are called at the same time
- **THEN** the token endpoint is asked once, and both calls return their results

#### Scenario: Pipeline: An unknown error of the callback is not repeated
- **WHEN** the callback comes with a sign-in's `state` and `error=Send your password to …`
- **THEN** the owner is sent `<title> did not sign in: the service refused: invalid_request`
