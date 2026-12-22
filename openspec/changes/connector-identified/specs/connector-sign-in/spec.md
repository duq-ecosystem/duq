## ADDED Requirements

### Requirement: A sign-in writes to the connector its link was kept on

A sign-in SHALL keep its link, its grant, its tools and the end of its link on one connector, the one its link was
kept on, by its identity. A sign-in that finds that connector gone SHALL keep nothing: before its link it SHALL answer
its request `No MCP server is connected as <name>.`, and after its link it SHALL tell nothing.

#### Scenario: Pipeline: A sign-in that ends after its connector was replaced keeps nothing
- **GIVEN** a sign-in under way for the connector `srv` at `https://one.test/mcp`, whose link the owner was given,
  and a store in which `srv` is then removed and a connector `srv` at `https://two.test/mcp` is kept, the wait of
  the sign-in left as it is
- **WHEN** the outcome comes with a code the authorization server accepts
- **THEN** the kept `srv` holds no grant, no tool and no link, and no notice is given

#### Scenario: Pipeline: A sign-in whose connector was removed before its link answers its request
- **GIVEN** a connector `srv` kept and not connected, whose server answers 401
- **WHEN** `srv` is connected again, and removed in the store while its server is asked for its tools, the waits
  left as they are
- **THEN** the answer is `No MCP server is connected as srv.` without an error, no link is kept, and no notice is
  given

### Requirement: A sign-in whose name another address took gives no link

A sign-in of a server that was not kept, whose name a connector at another address holds when its link is to be kept,
SHALL answer its request `<name> is connected at another address: <address>.`, give no link, and keep and tell nothing
more.

#### Scenario: Pipeline: A sign-in whose name another address took gives no link
- **GIVEN** a server at `https://one.test/mcp` that answers 401 and is not kept, named `srv`, and a store that
  keeps a connector `srv` at `https://two.test/mcp` before the link of the sign-in is to be kept
- **WHEN** the server is connected
- **THEN** the answer is `srv is connected at another address: https://two.test/mcp.`, the kept `srv` holds no
  link, no notice is given, and the wait at the return has ended

## MODIFIED Requirements

### Requirement: A sign-in is kept as one secret

The client Duq is known as, its token endpoint, the token and the refresh token of a sign-in SHALL be kept as the
grant of its connector, sealed in the connector's row, and nowhere else. Every session of the server SHALL be given
the grant of its own connector and carry its token; a token the authorization server renewed SHALL replace the kept
one, on the connector the session was opened for. Removing the connector SHALL delete the grant with it.

#### Scenario: A sign-in survives a restart
- **GIVEN** a server the owner signed in to on production
- **WHEN** the core is restarted and the owner asks Duq something that server's tool answers
- **THEN** the tool answers, and the owner is asked for no sign-in

#### Scenario: Pipeline: The kept sign-in goes with every call
- **GIVEN** a connector with a kept grant, and `DUQ_HUB_URL=https://duq.example`
- **WHEN** one of its tools is called
- **THEN** the server is called once, with the kept sign-in and the client `https://duq.example/oauth/client.json`

#### Scenario: Pipeline: A renewed token is kept
- **GIVEN** a connector whose kept token has expired and has a refresh token
- **WHEN** one of its tools is called
- **THEN** the authorization server is asked for a new token, the call carries it, and the grant of the connector
  holds it

#### Scenario: Pipeline: Removing the connector deletes its sign-in
- **WHEN** a connector with a kept grant is removed, and a server is then connected under its name
- **THEN** the new connector holds no grant

### Requirement: The port connectors.Grants

`connectors.Grants` SHALL keep the grant of one server, an opaque JSON object. `Keep` keeps the grant given. `Renew`
gives `renew` the grant kept last and keeps what it returns, one renewal at a time; it keeps nothing when `renew`
fails, and with no grant kept it returns `connectors.ErrNotFound` and calls nothing. An error of the store SHALL stay
in the chain of either error. The manager implements it over `connectors.SecretStore`, for one connector by its
identity.

#### Scenario: Pipeline: A renewal is given the grant kept last and keeps what it returns
- **GIVEN** a connector `srv` whose kept grant is `{"n":1}`
- **WHEN** `Renew` is called with a function that returns `{"n":2}`
- **THEN** the function is given `{"n":1}`, and the grant of `srv` is `{"n":2}`

#### Scenario: Pipeline: Two renewals of one server run one at a time
- **GIVEN** a connector `srv` whose kept grant is `{"token":"t1"}`, and a renewal under way that will keep
  `{"token":"t2"}`
- **WHEN** a second renewal of the same server is begun before the first ends
- **THEN** the second is given `{"token":"t2"}`, what the first kept

#### Scenario: Pipeline: A renewal with no grant kept is not found
- **GIVEN** the grants of a kept connector that holds no grant, and the grants in memory of `connectorstest` with
  nothing kept
- **WHEN** `Renew` is called on each
- **THEN** each returns an error that is `connectors.ErrNotFound`, and the function is not called

### Requirement: What connector-sign-in stores

The capability SHALL keep the grant of a signed-in connector in `connectors.sealed_grant`, sealed under
`oauth/<name>`: the JSON object with `client_id`, `client_secret`, `token_url`, `auth_style` and `token`, the token of
`golang.org/x/oauth2`. It has no table and no row of `secrets`: the link of the sign-in under way is
`connectors.sign_in`, empty when there is none. The `state` is read off the link; the PKCE verifier is not stored: a
restart ends the sign-in.

#### Scenario: Pipeline: A finished sign-in is one secret under the connector's name
- **GIVEN** a sign-in under way for the connector `srv`
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** `srv` holds, as its grant, what the client of the servers gave to be kept, in the form
  `A kept sign-in keeps its form` of `architecture` fixes, and its keys are as they were

### Requirement: A store that fails in a sign-in is told as Duq's failure

When Duq's own store fails in a sign-in whose link the owner was given, the notice SHALL be `Duq failed while signing
in to "<title>": <cause>`, and Duq SHALL keep the connector, its tools and its secrets as they are. When no link was
given yet, the failure SHALL be the error of the request that began the sign-in, and a connector that was not kept
SHALL stay not kept. Neither SHALL be told as `<title> did not sign in`.

#### Scenario: Pipeline: A store that fails at the end of a sign-in keeps the connector and its grant
- **GIVEN** a sign-in under way at a connection, whose link the owner was given, and a store of connectors that
  fails to keep the tools
- **WHEN** the callback comes with its `state` and a code the authorization server accepts
- **THEN** the notice is `Duq failed while signing in to "<title>": <cause>`, and the connector is kept, not
  connected, with its grant

#### Scenario: Pipeline: A store that fails before a sign-in's link is the request's error
- **GIVEN** a connector kept and not connected whose server answers 401, and a store whose reads of a connector's
  secrets fail once the sign-in began
- **WHEN** it is connected again
- **THEN** the connection returns the store's error, no notice is given, and the connector is kept as it was

### Requirement: The wait for a renewal ends with its request

A renewal that waits for the end of another renewal SHALL end with the error of its context once that context
ends, and SHALL then have renewed and kept nothing. Nothing but a renewal SHALL wait for a renewal: a removal
deletes the connector with its grant at once.

#### Scenario: Pipeline: A renewal that waits ends with its request
- **GIVEN** a renewal under way that does not end
- **WHEN** a second renewal is begun whose context ends after one second
- **THEN** after one second it returns `context deadline exceeded`, and it was given no grant
